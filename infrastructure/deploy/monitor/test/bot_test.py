"""Tests of bot.py against a fake Telegram API on 127.0.0.1 (MONITOR-BOT).

    python3 -I infrastructure/deploy/monitor/test/bot_test.py

Runs the real process, not its functions: what matters is who gets an answer
and what is sent when. No network, no docker.
"""

import json
import os
import re
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

BOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "bot.py")
TOKEN = "123456:" + "test-token-" * 4
OWNER, STRANGER = 1001, 2002


STATUS = """🔴 CRITICAL
- user is down (exited)
- Disk is 88% full (limit 85%)
Checked

<pre>SERVICES  2/3 up
  mongo          up
  user           DOWN (exited)
  caddy          up

USER CHECK
  Sign-in        ok       89 ms
  Live chat      FAIL

SERVER
  Disk           41%      alert at 85%
  Free memory    310 MB   alert at 80 MB

LAST 15 MIN
  5xx errors     2
  OTP emails     12 sent, 1 failed
  Push           7 sent, 3 failed

BACKUP
  Last success   01 Jan

CERTIFICATES
  api            61 days left
  kyc            unreadable</pre>"""


class FakeTelegram:
    def __init__(self):
        self.sent, self.updates, self.next_id, self.fail, self.garbage = [], [], 1, 0, 0
        fake = self

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self):
                payload = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                prefix, _, method = self.path.rpartition("/")
                result, code = True, 200
                if fake.garbage:
                    fake.garbage -= 1
                    self.wfile.write(b"not http\r\n\r\n")
                    self.close_connection = True
                    return
                if prefix != f"/bot{TOKEN}":
                    code = 401
                elif fake.fail:
                    fake.fail -= 1
                    code = 500
                elif method == "getMe":
                    result = {"username": "qd_test_bot"}
                elif method == "getUpdates":
                    fake.updates = [u for u in fake.updates if u["update_id"] >= payload["offset"]]
                    result = list(fake.updates)
                    if not result:
                        time.sleep(0.05)
                elif method == "sendMessage":
                    fake.sent.append(payload)
                try:
                    self.send_response(code)
                    self.end_headers()
                    self.wfile.write(json.dumps({"ok": code == 200, "result": result}).encode())
                except BrokenPipeError:
                    pass  # the test killed the bot during its poll

            def log_message(self, *args):
                pass

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.url = f"http://127.0.0.1:{self.server.server_address[1]}"

    def push(self, update):
        self.updates.append({"update_id": self.next_id, **update})
        self.next_id += 1

    def message(self, text, sender=OWNER, chat=None, kind="private"):
        self.push({"message": {"text": text, "from": {"id": sender}, "chat": {"id": chat or sender, "type": kind}}})

    def press(self, data, sender=OWNER):
        self.push({"callback_query": {"id": "q", "data": data, "from": {"id": sender}, "message": {"chat": {"id": sender}}}})

    def wait_sent(self, count):
        deadline = time.time() + 5
        while len(self.sent) < count and time.time() < deadline:
            time.sleep(0.02)
        time.sleep(0.2)  # would show one message too many
        return self.sent


class BotTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.telegram = FakeTelegram()
        self.process = None
        self.clock = int(time.time()) - 100
        with open(self.path("bot"), "w") as f:
            f.write(f"{TOKEN}\n{OWNER}\n")
        self.env = {
            **os.environ,
            "TG_API": self.telegram.url,
            "POLL_SECONDS": "0",
            "CREDENTIALS_DIRECTORY": self.dir.name,
            "STATE_DIRECTORY": self.dir.name,
            "STATUS_FILE": self.path("status"),
        }

    def tearDown(self):
        self.stop()
        self.telegram.server.shutdown()
        self.telegram.server.server_close()
        with open(self.path("log"), "a+") as f:
            f.seek(0)
            log = f.read()
        self.dir.cleanup()
        self.assertNotIn(TOKEN, log)
        self.assertNotIn("Traceback", log)

    def path(self, name):
        return os.path.join(self.dir.name, name)

    def start(self):
        with open(self.path("log"), "a") as log:
            self.process = subprocess.Popen([sys.executable, "-I", BOT], env=self.env, stdout=log, stderr=log)

    def stop(self):
        if self.process:
            self.process.kill()
            self.process.wait()
            self.process = None

    def check(self, crit="", warn="", at=None):
        """One host check, as hostcheck.sh writes it."""
        self.clock += 1
        with open(self.path("status.new"), "w") as f:
            f.write(f"time={at or self.clock}\ndisk=41\nmem=310\ncrit={crit}\nwarn={warn}\nbackup=2026-01-01T01:30:00Z\n")
            f.write("disk_max=85\nmem_min=80\nrecent=15 2 12 1 7 3\nprobe=ok 89 200 sign-in\nprobe=fail 0 502 live chat\ncert=api.example 61\ncert=kyc.example\n")
            f.write("container=saas-caddy running none\ncontainer=saas-mongo running healthy\n")
            f.write("container=saas-user-service exited unhealthy\n")
        os.replace(self.path("status.new"), self.path("status"))
        time.sleep(0.25)

    DOWN = "container saas-user-service is exited"

    def test_status_answer(self):
        self.check(crit=self.DOWN, warn="disk / usage 88% >= 85%")
        self.start()
        self.telegram.message("/status")
        text = self.telegram.wait_sent(1)[0]["text"]
        self.assertRegex(text, r"Checked \d\d:\d\d( UTC)? \(\d+ min ago\)")
        self.assertRegex(text, r"Last success   01 Jan (03:30|01:30 UTC)\n")
        text = re.sub(r"Checked .*", "Checked", re.sub(r"01 Jan .*", "01 Jan", text))
        self.assertEqual(text, STATUS)
        self.assertEqual(len(self.telegram.sent), 1)

    def test_status_without_the_details(self):
        """The file of an older hostcheck.sh must still give an answer."""
        with open(self.path("status"), "w") as f:
            f.write(f"time={self.clock}\ndisk=41\nmem=310\ncrit=\nwarn=\nbackup=\ncontainer=saas-mongo running healthy\n")
        self.start()
        self.telegram.message("/status")
        self.assertIn("SERVICES  1/1 up", self.telegram.wait_sent(1)[0]["text"])

    def test_user_check_reasons(self):
        self.start()
        crit = "user check: sign-in failed (HTTP 502); user check: live chat failed (HTTP 000); user check: sign-in failed (HTTP no-token)"
        self.check(crit=crit, warn="gateway answered 5 of 6 requests with 5xx in 10m; user check: orders took 4100ms")
        self.telegram.message("/status")
        text = self.telegram.wait_sent(1)[0]["text"]
        for line in (
            "- User check: sign-in failed (HTTP 502)",
            "- User check: live chat does not answer",
            "- User check: 2-step verification is on for the test account",
            "- 5 of 6 requests failed in 10m",
            "- User check: orders slow (4100 ms)",
        ):
            self.assertIn(line + "\n", text)

    def test_markup_in_a_reason_is_escaped(self):
        """A stray < would make Telegram refuse the message, and lose it."""
        self.start()
        self.check(crit="odd <b & reason")
        self.check(crit="odd <b & reason")
        self.assertIn("odd &lt;b &amp; reason", self.telegram.wait_sent(1)[0]["text"])

    def test_strangers_and_groups_get_nothing(self):
        self.check(crit=self.DOWN)
        self.start()
        self.telegram.message("/status", sender=STRANGER)
        self.telegram.press("ack", sender=STRANGER)
        self.telegram.message("/status", sender=OWNER, chat=-500, kind="group")
        self.telegram.message("/status")
        sent = self.telegram.wait_sent(1)
        self.assertEqual([m["chat_id"] for m in sent], [OWNER])

    def test_reminds_until_acknowledged(self):
        self.start()
        self.check(crit=self.DOWN)
        self.assertEqual(self.telegram.sent, [], "healthchecks.io announces the first red check")
        self.check(crit=self.DOWN)
        self.check(crit=self.DOWN)
        self.assertEqual(len(self.telegram.wait_sent(2)), 2)
        self.assertIn("reply_markup", self.telegram.sent[0])
        self.telegram.press("ack")
        self.telegram.wait_sent(3)
        self.stop()
        self.start()  # the acknowledgement survives a restart
        self.check(crit=self.DOWN)
        self.assertEqual(len(self.telegram.wait_sent(3)), 3)
        # A new problem next to the acknowledged one is told at once.
        self.check(crit=self.DOWN + "; OTP emails: 3 failed, none sent in 30m")
        text = self.telegram.wait_sent(4)[3]["text"]
        self.assertIn("Sign-in codes are not going out", text)
        self.assertNotIn("user is down", text)
        # Solved and back again: the old acknowledgement no longer counts.
        self.check()
        self.check(crit=self.DOWN)
        self.check(crit=self.DOWN)
        self.assertEqual(len(self.telegram.wait_sent(5)), 5)

    def test_warnings_are_not_repeated(self):
        self.start()
        for _ in range(3):
            self.check(warn="disk / usage 88% >= 85%")
        self.assertEqual(self.telegram.wait_sent(0), [])

    def test_changing_numbers_stay_acknowledged(self):
        self.start()
        self.check(crit="disk / usage 95% >= 95%")
        self.telegram.press("ack")
        self.telegram.wait_sent(1)
        self.check(crit="disk / usage 97% >= 95%")
        self.assertEqual(len(self.telegram.wait_sent(1)), 1)

    def test_old_result_is_called_old(self):
        self.check(at=int(time.time()) - 3600)
        self.start()
        self.telegram.message("/status")
        self.assertIn("HOST CHECK STOPPED", self.telegram.wait_sent(1)[0]["text"])

    def test_survives_telegram_errors(self):
        self.telegram.fail = 1
        self.start()
        self.telegram.message("/status")
        deadline = time.time() + 8
        while not self.telegram.sent and time.time() < deadline:
            time.sleep(0.1)
        self.assertEqual(len(self.telegram.sent), 1)

    def test_survives_an_answer_that_is_not_http(self):
        self.telegram.garbage = 1
        self.start()
        self.telegram.message("/status")
        deadline = time.time() + 8
        while not self.telegram.sent and time.time() < deadline:
            time.sleep(0.1)
        self.assertEqual(len(self.telegram.sent), 1)

    def pair(self):
        """Starts a pairing; returns the process and its code."""
        process = subprocess.Popen(
            [sys.executable, "-I", BOT, "--pair"], env=self.env, text=True,
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        )
        self.addCleanup(process.stdout.close)
        self.addCleanup(process.stderr.close)
        process.stdin.write(TOKEN + "\n")
        process.stdin.close()
        prompt = process.stderr.readline()
        self.assertNotIn(TOKEN, prompt)
        return process, re.search(r": (\d{6})$", prompt.strip()).group(1)

    def test_pairing_needs_the_code(self):
        self.telegram.message("/start", sender=STRANGER)
        process, code = self.pair()
        self.telegram.message("000000" if code != "000000" else "111111", sender=STRANGER)
        self.telegram.message(code)
        self.assertEqual(process.stdout.read().strip(), str(OWNER))
        self.assertEqual(process.wait(), 0)
        self.assertEqual(self.telegram.sent, [], "nobody gets an answer while pairing")

    def test_pairing_stops_after_wrong_codes(self):
        process, code = self.pair()
        for _ in range(5):
            self.telegram.message("000000" if code != "000000" else "111111", sender=STRANGER)
        self.telegram.message(code, sender=STRANGER)
        self.assertEqual(process.stdout.read(), "")
        self.assertNotEqual(process.wait(), 0)

    def test_webhook_bodies_are_json(self):
        out = subprocess.run([sys.executable, "-I", BOT, "--webhooks", str(OWNER)], capture_output=True, text=True, check=True).stdout
        bodies = [json.loads(line) for line in out.splitlines() if line.startswith("{")]
        self.assertEqual([b["disable_notification"] for b in bodies], [False, False, True, True])
        self.assertEqual({b["chat_id"] for b in bodies}, {OWNER})


if __name__ == "__main__":
    unittest.main()
