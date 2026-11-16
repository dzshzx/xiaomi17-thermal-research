#!/usr/bin/env bash
# 合入门禁入口（wt land 跑它）：即 verify.sh（含 Python 允许清单断言，清单在 scripts/python-allowlist.txt）
exec bash "$(dirname "$0")/verify.sh" "$@"
