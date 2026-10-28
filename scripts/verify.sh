#!/usr/bin/env bash
# 交付前六项离线检查（均不触碰真实 sysfs）的唯一清单：release.sh、两份 release.yml 与合入前门禁（.merge-gate.toml）都调用它。
#
# 用法:  bash scripts/verify.sh          # 在仓库根运行，输出各项完整日志
#        bash scripts/verify.sh --quiet  # check.sh 只出结论，其余各项通过时不输出、失败时打印日志末尾
#
# 任一项失败即停止并以非零退出。须保持 POSIX sh 可解析（check.sh 第 2 项对 scripts/*.sh 跑 sh -n）。
set -u

cd "$(dirname "$0")/.." || exit 1
QUIET=0
[ "${1:-}" = "--quiet" ] && QUIET=1
LOGDIR="$(mktemp -d)" || exit 1
trap 'rm -rf "$LOGDIR"' EXIT

# run <名称> <命令...>
run() {
  name="$1"
  shift
  if [ "$QUIET" = 1 ]; then
    "$@" >"$LOGDIR/$name.log" 2>&1 && return 0
    tail -n 40 "$LOGDIR/$name.log"
  else
    printf '\n== %s\n' "$name"
    "$@" && return 0
  fi
  echo "ERR: $name 未通过"
  exit 1
}

if [ "$QUIET" = 1 ]; then
  bash scripts/check.sh --quiet || { echo "ERR: check.sh 未通过"; exit 1; }
else
  run check.sh bash scripts/check.sh
fi
run test_safety uv run --locked --script scripts/test_safety.py
run test_tj_layer uv run --locked --script scripts/test_tj_layer.py
run test_webui_units node scripts/test_webui_units.js
run test_deploy_inplace uv run --locked --script scripts/test_deploy_inplace.py
run test_daemon_overhead uv run --locked --script scripts/test_daemon_overhead.py
echo "OK: 离线检查全部通过"
