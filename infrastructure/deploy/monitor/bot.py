#!/usr/bin/env python3
"""The owner's private Telegram bot for server monitoring (MONITOR-BOT).

    bot.py                   run (quickdelivery-monitor-bot.service)
    bot.py --pair            read a bot token on stdin, wait until the owner
                             sends the shown code to the bot, print their id
    bot.py --webhooks <id>   print the healthchecks.io webhook settings

First alerts do NOT come from here: healthchecks.io sends them through the
same bot (a webhook to the Telegram API), so they also arrive when this VM is
dead. This process answers /status and repeats a critical alert on every host
check (5 min) until the owner presses the button.

It can only read: it runs as an unprivileged user without the Docker socket
and knows nothing but the status file that hostcheck.sh writes. It answers
one Telegram account in a private chat and ignores everyone else.

The token is a secret: it is part of every API URL, so no URL and no
exception text is ever logged.
"""

import calendar
import datetime
import html
import http.client
import json
import os
import re
import secrets
import sys
import time
import urllib.error
import urllib.request
import zoneinfo

API = os.environ.get("TG_API", "https://api.telegram.org")
STATUS_FILE = os.environ.get("STATUS_FILE", "/var/lib/quickdelivery-monitor-status/status")
STATE_FILE = os.path.join(os.environ.get("STATE_DIRECTORY", "."), "state.json")
POLL_SECONDS = int(os.environ.get("POLL_SECONDS", "25"))
STALE_SECONDS = 15 * 60  # three missed host checks
PAIR_SECONDS = 10 * 60
PAIR_WRONG_MAX = 5  # wrong codes, from anyone, before the code is void

BUTTONS = {
    "inline_keyboard": [
        [
            {"text": "Acknowledge", "callback_data": "ack"},
            {"text": "Status", "callback_data": "status"},
        ]
    ]
}

# The order of the services in /status; any other one comes after them.
SERVICES = ["mongo", "redis", "api-gateway", "auth", "user", "chat", "notification", "console", "caddy"]

# hostcheck.sh's wording -> a shorter one. Anything unknown is shown as it is.
PHRASES = [
    (r"container (\S+) is (\S+)", lambda m: f"{name(m[1])} is down ({m[2]})"),
    (r"container (\S+) health=(\S+)", lambda m: f"{name(m[1])} is {m[2]}"),
    (r"container (\S+) RestartCount (\d+) -> (\d+).*", lambda m: f"{name(m[1])} restarted"),
    (r"no containers found .*", lambda m: "No service is running"),
    (r"disk / usage (\d+)% >= (\d+)%", lambda m: f"Disk is {m[1]}% full (limit {m[2]}%)"),
    (r"MemAvailable (\d+)MB <= (\d+)MB", lambda m: f"Only {m[1]} MB of memory free (limit {m[2]} MB)"),
    (r"backup FAILED marker present.*", lambda m: "The last backup failed"),
    (r"updater FAILED marker present.*", lambda m: "The fallback deploy from GitLab failed"),
    (r"OTP emails: (\d+) failed, none sent in (\S+)", lambda m: f"Sign-in codes are not going out: {m[1]} failed, none sent in {m[2]}"),
    (r"OTP emails: (\d+) failed, (\d+) sent in (\S+)", lambda m: f"Sign-in codes: {m[1]} failed, {m[2]} sent in {m[3]}"),
    (r"gateway answered (\d+) requests with 5xx in (\S+)", lambda m: f"{m[1]} server errors in {m[2]}"),
    (r"gateway answered (\d+) of (\d+) requests with 5xx in (\S+)", lambda m: f"{m[1]} of {m[2]} requests failed in {m[3]}"),
    (r"gateway took (\S+) or more for (\d+) reads in (\S+)", lambda m: f"{m[2]} requests took {m[1]} or more in {m[3]}"),
    (r"user check: (.+) failed \(HTTP 000\)", lambda m: f"User check: {m[1]} does not answer"),
    (r"user check: (.+) failed \(HTTP no-token\)", lambda m: "User check: 2-step verification is on for the test account"),
    (r"user check: (.+) failed \((HTTP \d+)\)", lambda m: f"User check: {m[1]} failed ({m[2]})"),
    (r"user check: (.+) took (\d+)ms", lambda m: f"User check: {m[1]} slow ({m[2]} ms)"),
    (r"push notifications: (\d+) failed, (\d+) sent in (\S+)", lambda m: f"Push notifications: {m[1]} failed, {m[2]} sent in {m[3]}"),
    (r"notifications are not saved: .*", lambda m: "Notifications are not saved: restart notification"),
    (r"the Telegram bot is not running", lambda m: "The bot stopped: alerts are not repeated"),
    (r"certificate of (\S+) expires.*", lambda m: f"The certificate of {m[1]} is about to expire"),
    (r"certificate of (\S+) could not.*", lambda m: f"The certificate of {m[1]} could not be read"),
]


def name(container):
    """saas-auth-service -> auth, saas-kyc-reviewer-console -> console"""
    return container.removeprefix("saas-").removesuffix("-service").removeprefix("kyc-reviewer-")


def say(reason):
    for pattern, short in PHRASES:
        match = re.fullmatch(pattern, reason)
        if match:
            return short(match)
    return reason


class ApiError(Exception):
    """Carries only a status code or an error class name, never the URL."""


def api(token, method, payload, timeout=20):
    request = urllib.request.Request(
        f"{API}/bot{token}/{method}",
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return json.load(response)["result"]
    except urllib.error.HTTPError as err:
        raise ApiError(f"HTTP {err.code}") from None
    except (OSError, http.client.HTTPException, ValueError, KeyError) as err:
        raise ApiError(type(err).__name__) from None


def log(text):
    print(f"bot: {text}", flush=True)


# --- status file ----------------------------------------------------------------


def read_status():
    """The last host check, as hostcheck.sh wrote it, or None.

    Single values stay text; crit and warn are lists of reasons, containers,
    certs and probes lists of split lines.
    """
    status = {"time": 0, "crit": [], "warn": [], "containers": [], "certs": [], "probes": []}
    try:
        with open(STATUS_FILE, encoding="utf-8", errors="replace") as f:
            for line in f:
                key, _, value = line.rstrip("\n").partition("=")
                if key == "time":
                    status["time"] = int(value)
                elif key in ("crit", "warn"):
                    status[key] = [r for r in value.split("; ") if r]
                elif key in ("container", "cert", "probe"):
                    status[key + "s"].append(value.split())
                else:
                    status[key] = value
    except (OSError, ValueError):
        return None
    return status


def is_stale(status):
    return time.time() - status["time"] > STALE_SECONDS


def ago(then):
    minutes = max(0, int(time.time() - then) // 60)
    if minutes < 60:
        return f"{minutes} min ago"
    return f"{minutes // 60}h {minutes % 60}m ago"


def cairo(then, form):
    """Egypt has summer time, so the offset comes from the time zone data."""
    try:
        zone, suffix = zoneinfo.ZoneInfo("Africa/Cairo"), ""
    except (zoneinfo.ZoneInfoNotFoundError, OSError):
        zone, suffix = datetime.timezone.utc, " UTC"
    return f"{datetime.datetime.fromtimestamp(then, zone):{form}}{suffix}"


def parse_utc(stamp):
    """Seconds since 1970 of 2026-01-01T01:30:00[.123]Z, or None."""
    try:
        return calendar.timegm(time.strptime(stamp[:19], "%Y-%m-%dT%H:%M:%S"))
    except ValueError:
        return None


def row(label, value, limit=""):
    return f"  {label:<14} {value:<8} {limit}".rstrip()


def service_rows(containers):
    """The rows, and how many services are up."""
    found = {}
    for container, state, health in (c for c in containers if len(c) == 3):
        if state != "running":
            found[name(container)] = f"DOWN ({state})"
        else:
            found[name(container)] = "up" if health in ("healthy", "none") else health.upper()
    order = [s for s in SERVICES if s in found] + sorted(set(found) - set(SERVICES))
    return [row(s, found[s]) for s in order], list(found.values()).count("up")


def status_text(status):
    """Telegram HTML: the verdict as text, the numbers as a fixed-width table."""
    if status is None or not status["time"]:
        return "No host check result on the server yet."

    def get(key):
        return status.get(key) or "?"

    if is_stale(status):
        head = ["🔴 HOST CHECK STOPPED, THESE NUMBERS ARE OLD"]
    elif status["crit"]:
        head = ["🔴 CRITICAL"]
    elif status["warn"]:
        head = ["🟡 WARNING"]
    else:
        head = ["🟢 ALL SYSTEMS OK"]
    head += [html.escape(f"- {say(reason)}") for reason in status["crit"] + status["warn"]]
    head.append(f"Checked {cairo(status['time'], '%H:%M')} ({ago(status['time'])})")

    services, up = service_rows(status["containers"])
    table = [f"SERVICES  {up}/{len(services)} up"] + services
    if status["probes"]:
        table += ["", "USER CHECK"]
        for state, ms, _, *words in (p for p in status["probes"] if len(p) > 3):
            table.append(row(" ".join(words).capitalize(), state.upper() if state != "ok" else state, f"{ms} ms" if ms != "0" else ""))
    table += ["", "SERVER"]
    table.append(row("Disk", f"{get('disk')}%", f"alert at {get('disk_max')}%"))
    table.append(row("Free memory", f"{get('mem')} MB", f"alert at {get('mem_min')} MB"))

    recent = status.get("recent", "").split()
    if len(recent) == 6:
        minutes, errors, sent, failed, pushed, unpushed = recent
        table += ["", f"LAST {minutes} MIN", row("5xx errors", errors)]
        table.append(row("OTP emails", f"{sent} sent, {failed} failed"))
        table.append(row("Push", f"{pushed} sent, {unpushed} failed"))

    backup = parse_utc(status.get("backup", ""))
    table += ["", "BACKUP", row("Last success", cairo(backup, "%d %b %H:%M") if backup else "unknown")]

    if status["certs"]:
        table += ["", "CERTIFICATES"]
        for host, *days in status["certs"]:
            table.append(row(host.split(".")[0], f"{days[0]} days left" if days else "unreadable"))

    return "\n".join(head) + f"\n\n<pre>{html.escape(chr(10).join(table))}</pre>"


# --- reminders --------------------------------------------------------------------


def problem_key(reason):
    """The same problem keeps its key while its numbers change."""
    return re.sub(r"\d+", "#", reason)


class Reminders:
    """Repeats critical problems until acknowledged; survives a restart."""

    def __init__(self):
        self.state = {"checked": 0, "active": False, "acked": []}
        try:
            with open(STATE_FILE, encoding="utf-8") as f:
                self.state.update(json.load(f))
        except (OSError, ValueError):
            pass

    def save(self):
        with open(STATE_FILE + ".new", "w", encoding="utf-8") as f:
            json.dump(self.state, f)
        os.replace(STATE_FILE + ".new", STATE_FILE)

    def due(self, status):
        """The text to send for a host check not seen before, or None.

        healthchecks.io announces the first red check, so the first repeat is
        one check later. A problem that joins an already red check is not
        announced by it, and comes from here at once.
        """
        if status is None or status["time"] == self.state["checked"] or is_stale(status):
            return None
        keys = {problem_key(r) for r in status["crit"]}
        was_active = self.state["active"]
        # A problem that went away must alert again when it comes back.
        acked = [k for k in self.state["acked"] if k in keys]
        self.state = {"checked": status["time"], "active": bool(keys), "acked": acked}
        self.save()
        open_problems = [r for r in status["crit"] if problem_key(r) not in acked]
        if not was_active or not open_problems:
            return None
        return "\n".join(["🔴 CRITICAL, STILL OPEN"] + [html.escape(f"- {say(r)}") for r in open_problems])

    def ack(self, status):
        if status is None or not status["crit"]:
            return "There was no critical problem in the last check."
        self.state["acked"] = sorted({problem_key(r) for r in status["crit"]})
        self.save()
        return "Acknowledged. No more reminders for this problem. A new critical problem will still alert you."


# --- main loop ----------------------------------------------------------------------


class Bot:
    def __init__(self, token, owner):
        self.token = token
        self.owner = owner
        self.offset = 0
        self.reminders = Reminders()

    def send(self, text, buttons=None):
        payload = {"chat_id": self.owner, "text": text, "parse_mode": "HTML"}
        if buttons:
            payload["reply_markup"] = buttons
        api(self.token, "sendMessage", payload)

    def handle(self, update):
        query = update.get("callback_query")
        message = query.get("message") if query else update.get("message")
        sender = (query or message or {}).get("from", {}).get("id")
        chat = (message or {}).get("chat", {})
        if sender != self.owner or chat.get("id") != self.owner:
            return  # no answer at all: a stranger learns nothing
        if query:
            command = query.get("data", "")
            try:
                api(self.token, "answerCallbackQuery", {"callback_query_id": query["id"]})
            except ApiError:
                pass  # an old button press; the answer below still matters
        else:
            words = message.get("text", "").split()
            command = words[0].lstrip("/").split("@")[0].lower() if words else ""
        if command == "status":
            self.send(status_text(read_status()))
        elif command == "ack":
            self.send(self.reminders.ack(read_status()))
        else:
            self.send("Send /status for the state of the server.\nA critical problem is repeated every 5 minutes until you press Acknowledge.")

    def step(self):
        reminder = self.reminders.due(read_status())
        if reminder:
            self.send(reminder, BUTTONS)
        updates = api(
            self.token,
            "getUpdates",
            {"offset": self.offset, "timeout": POLL_SECONDS, "allowed_updates": ["message", "callback_query"]},
            timeout=POLL_SECONDS + 15,
        )
        for update in updates:
            # Counted before it is handled: a bad update is dropped, not retried forever.
            self.offset = update["update_id"] + 1
            self.handle(update)

    def run(self):
        delay = 5
        while True:
            try:
                self.step()
                delay = 5
            except ApiError as err:
                log(f"WARN: Telegram call failed ({err}), next try in {delay}s")
                time.sleep(delay)
                delay = min(delay * 2, 300)


def pair():
    token = sys.stdin.readline().strip()
    if not re.fullmatch(r"\d+:[A-Za-z0-9_-]{30,}", token):
        sys.exit("that does not look like a bot token from @BotFather; nothing written")
    code = f"{secrets.randbelow(10**6):06d}"
    try:
        me = api(token, "getMe", {})
        print(f"Send this code to @{me['username']} in Telegram, within 10 minutes: {code}", file=sys.stderr)
        offset, wrong, deadline = 0, 0, time.time() + PAIR_SECONDS
        while time.time() < deadline:
            for update in api(token, "getUpdates", {"offset": offset, "timeout": 20}, timeout=35):
                offset = update["update_id"] + 1
                message = update.get("message", {})
                text = message.get("text", "").strip()
                if text != code:
                    wrong += bool(re.fullmatch(r"\d{6}", text))
                    if wrong >= PAIR_WRONG_MAX:
                        sys.exit("too many wrong codes, this one is void; nothing written. Run the command again")
                elif message["chat"]["type"] == "private":
                    api(token, "getUpdates", {"offset": offset, "timeout": 0})  # marks it as read
                    print(message["from"]["id"])
                    return
    except ApiError as err:
        sys.exit(f"Telegram refused or could not be reached ({err}); nothing written")
    sys.exit("no code received; nothing written")


def webhooks(owner):
    """Fixed texts: a check's own ping body could hold quotes and break the JSON."""

    def body(text, silent, buttons):
        payload = {"chat_id": owner, "text": text, "disable_notification": silent}
        if buttons:
            payload["reply_markup"] = BUTTONS
        return json.dumps(payload, ensure_ascii=False)

    down = "🔴 Critical problem on the server. Press Status for details. No answer means that the server itself is down."
    for title, on_down, on_up in (
        ("'Critical' (switch on for qd-critical only)", body(down, False, True), body("🟢 The critical problem is solved.", False, False)),
        (
            "'Normal' (switch on for qd-warning and qd-backup)",
            body("🟡 $NAME needs attention. Send /status for details.", True, False),
            body("🟢 $NAME is back to normal.", True, False),
        ),
    ):
        print(f"\n=== Webhook integration {title} ===")
        print("URL, down and up (method POST):  https://api.telegram.org/bot<TOKEN>/sendMessage")
        print("Request header, down and up:     Content-Type: application/json")
        print(f"Body when a check goes down:\n{on_down}\nBody when a check goes up:\n{on_up}")


def main():
    if sys.argv[1:] == ["--pair"]:
        return pair()
    if len(sys.argv) == 3 and sys.argv[1] == "--webhooks":
        return webhooks(int(sys.argv[2]))
    if len(sys.argv) != 1:
        sys.exit("usage: bot.py [--pair | --webhooks <id>]")
    with open(os.path.join(os.environ["CREDENTIALS_DIRECTORY"], "bot"), encoding="ascii") as f:
        token, owner = f.read().split()
    log("started")
    Bot(token, int(owner)).run()


if __name__ == "__main__":
    main()
