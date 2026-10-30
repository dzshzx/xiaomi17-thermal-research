#!/usr/bin/env bash
# 交付前离线检查（均不触碰真实 sysfs）的唯一清单：仓库守卫、五项模块测试、v3 Go 守护的格式/静态检查/单元测试与六项研究原型回归；release.sh、两份 release.yml 与合入前门禁（.merge-gate.toml）都调用它。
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
# v3 Go 守护：格式、静态检查与单元测试（本机架构；真机行为另按验收台账）
run go_fmt sh -c 'cd module/v3/daemon && command -v gofmt >/dev/null || { echo "gofmt 不存在：需要 .go-version 钉住的 Go 工具链"; exit 1; }; out=$(gofmt -l ./cmd ./internal) || exit 1; test -z "$out" || { echo "$out"; exit 1; }'
run go_vet sh -c 'cd module/v3/daemon && go vet ./...'
run go_test sh -c 'cd module/v3/daemon && go test ./...'
# v2 shell 守护与 v3 Go 守护逐轮对拍（自动构建本机架构 xtcd，只用临时目录）
run test_daemon_parity uv run --locked --script scripts/test_daemon_parity.py
# 研究原型回归：充电许可与生命周期模型、集成矩阵、温控策略工程，以及两项测试强度变异；不随模块发布，不碰设备。
# 变异项要求证据输出路径事先不存在，写进本次的临时日志目录。
run test_charge_integration_matrix uv run --locked --script scripts/test_charge_integration_matrix.py
run test_charge_permission_lease uv run --locked --script scripts/test_charge_permission_lease.py
run test_charge_lease_mutations uv run --locked --script scripts/test_charge_lease_mutations.py "$LOGDIR/charge_lease_mutations.json"
run test_charge_shadow_lifetime uv run --locked --script scripts/test_charge_shadow_lifetime.py
run test_charge_lifetime_mutations uv run --locked --script scripts/test_charge_lifetime_mutations.py "$LOGDIR/charge_lifetime_mutations.json"
run test_strategy_engineering uv run --locked --script scripts/test_strategy_engineering.py
echo "OK: 离线检查全部通过"
