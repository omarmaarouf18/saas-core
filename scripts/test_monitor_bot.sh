#!/usr/bin/env bash
# scripts/test_monitor_bot.sh — runs the tests of the monitoring bot in CI.
set -euo pipefail
exec python3 -I "$(git rev-parse --show-toplevel)/infrastructure/deploy/monitor/test/bot_test.py"
