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

import http.client
import json
import os
import re
import secrets
import sys
import time
import urllib.error
import urllib.request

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
            {"text": "✅ استلمت", "callback_data": "ack"},
            {"text": "📊 الحالة", "callback_data": "status"},
        ]
    ]
}

NAMES = {
    "saas-mongo": "قاعدة البيانات",
    "saas-redis": "Redis",
    "saas-api-gateway": "بوابة الـAPI",
    "saas-auth-service": "خدمة الدخول",
    "saas-user-service": "خدمة المستخدمين والطلبات",
    "saas-chat-service": "الشات",
    "saas-notification-service": "الإشعارات",
    "saas-kyc-reviewer-console": "لوحة الإدارة",
    "saas-caddy": "بوابة الموقع (Caddy)",
}

# hostcheck.sh's wording -> Arabic. Anything unknown is shown as it is.
PHRASES = [
    (r"container (\S+) is (\S+)", lambda m: f"{name(m[1])} واقفة ({m[2]})"),
    (r"container (\S+) health=(\S+)", lambda m: f"{name(m[1])} مش سليمة ({m[2]})"),
    (r"container (\S+) RestartCount (\d+) -> (\d+).*", lambda m: f"{name(m[1])} عادت التشغيل"),
    (r"no containers found .*", lambda m: "مفيش أي خدمة شغالة"),
    (r"disk / usage (\d+)% .*", lambda m: f"الديسك مليان {m[1]}%"),
    (r"MemAvailable (\d+)MB .*", lambda m: f"الرام الفاضية {m[1]} ميجا بس"),
    (r"backup FAILED marker present.*", lambda m: "آخر باك أب فشل"),
    (r"updater FAILED marker present.*", lambda m: "النشر الاحتياطي من GitLab فشل"),
    (r"OTP emails: (\d+) failed, none sent.*", lambda m: f"إيميلات كود الدخول مش بتتبعت ({m[1]} فشلوا)"),
    (r"OTP emails: (\d+) failed, (\d+) sent.*", lambda m: f"إيميلات كود الدخول: {m[1]} فشلوا و{m[2]} اتبعتوا"),
    (r"gateway answered (\d+) requests with 5xx.*", lambda m: f"{m[1]} طلب رجعوا بخطأ من السيرفر"),
    (r"certificate of (\S+) expires.*", lambda m: f"شهادة {m[1]} قربت تنتهي"),
    (r"certificate of (\S+) could not.*", lambda m: f"مش قادر أقرا شهادة {m[1]}"),
]


def name(container):
    return NAMES.get(container, container)


def say(reason):
    for pattern, arabic in PHRASES:
        match = re.fullmatch(pattern, reason)
        if match:
            return arabic(match)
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
    """The last host check: {time, disk, mem, crit[], warn[], containers[], backup}."""
    status = {"time": 0, "disk": "?", "mem": "?", "backup": "", "crit": [], "warn": [], "containers": []}
    try:
        with open(STATUS_FILE, encoding="utf-8", errors="replace") as f:
            for line in f:
                key, _, value = line.rstrip("\n").partition("=")
                if key == "time":
                    status["time"] = int(value)
                elif key in ("crit", "warn"):
                    status[key] = [r for r in value.split("; ") if r]
                elif key == "container":
                    status["containers"].append(value.split(" "))
                elif key in status:
                    status[key] = value
    except (OSError, ValueError):
        return None
    return status


def is_stale(status):
    return time.time() - status["time"] > STALE_SECONDS


def minutes_ago(then):
    minutes = max(0, int(time.time() - then) // 60)
    if minutes < 1:
        return "دلوقتي"
    if minutes < 120:
        return f"من {minutes} دقيقة"
    if minutes < 48 * 60:
        return f"من {minutes // 60} ساعة"
    return f"من {minutes // 1440} يوم"


def status_text(status):
    if status is None or not status["time"]:
        return "⚪ لسه مفيش نتيجة فحص على السيرفر."
    lines = []
    if is_stale(status):
        lines.append(f"⚠️ فحص السيرفر نفسه واقف. آخر نتيجة {minutes_ago(status['time'])}:")
    if status["crit"]:
        lines += ["🔴 في مشكلة خطيرة:"] + [f"• {say(r)}" for r in status["crit"]]
    if status["warn"]:
        lines += ["🟡 محتاج متابعة:"] + [f"• {say(r)}" for r in status["warn"]]
    if not status["crit"] and not status["warn"]:
        lines.append("🟢 كله شغال تمام")
    up = [c for c in status["containers"] if len(c) == 3 and c[1] == "running" and c[2] in ("healthy", "none")]
    lines += ["", f"الخدمات: {len(up)} من {len(status['containers'])} شغالين"]
    lines += [f"الديسك: {status['disk']}% مستخدم", f"الرام الفاضية: {status['mem']} ميجا"]
    lines.append(f"آخر باك أب ناجح: {backup_age(status['backup'])}")
    if not is_stale(status):
        lines.append(f"آخر فحص: {minutes_ago(status['time'])}")
    return "\n".join(lines)


def backup_age(stamp):
    try:
        import calendar

        return minutes_ago(calendar.timegm(time.strptime(stamp, "%Y-%m-%dT%H:%M:%SZ")))
    except ValueError:
        return "مش معروف"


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
        return "\n".join(["🔴 لسه في مشكلة خطيرة:"] + [f"• {say(r)}" for r in open_problems])

    def ack(self, status):
        if status is None or not status["crit"]:
            return "مفيش مشكلة خطيرة في آخر فحص."
        self.state["acked"] = sorted({problem_key(r) for r in status["crit"]})
        self.save()
        return "تمام، مش هفكرك بالمشكلة دي تاني. لو ظهرت مشكلة خطيرة جديدة هبعتلك."


# --- main loop ----------------------------------------------------------------------


class Bot:
    def __init__(self, token, owner):
        self.token = token
        self.owner = owner
        self.offset = 0
        self.reminders = Reminders()

    def send(self, text, buttons=None):
        payload = {"chat_id": self.owner, "text": text}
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
            self.send("اكتب /status وأنا أقولك حالة السيرفر.\nولو في مشكلة خطيرة، هفضل أفكرك لحد ما تدوس «استلمت».")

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

    down = "🔴 مشكلة خطيرة على السيرفر. دوس «الحالة» للتفاصيل. لو البوت ما ردش، يبقى السيرفر نفسه واقع."
    for title, on_down, on_up in (
        ("'Critical' (switch on for qd-critical only)", body(down, False, True), body("🟢 المشكلة الخطيرة اتحلت.", False, False)),
        (
            "'Normal' (switch on for qd-warning and qd-backup)",
            body("🟡 $NAME محتاج متابعة. اكتب /status للتفاصيل.", True, False),
            body("🟢 $NAME رجع تمام.", True, False),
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
