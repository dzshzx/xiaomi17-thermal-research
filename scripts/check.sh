#!/usr/bin/env bash
# 合入门禁入口（wt land 跑它）：即 verify.sh
exec bash "$(dirname "$0")/verify.sh" "$@"
