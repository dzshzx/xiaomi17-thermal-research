#!/usr/bin/env bash
# 交付前离线检查（均不触碰真实 sysfs）的唯一清单：仓库守卫、五项模块测试、v3 Go 守护的格式/静态检查/单元测试与六项研究原型回归；release.sh、两份 release.yml 与合入前门禁（.merge-gate.toml）都调用它。
#
# 用法:  bash scripts/verify.sh          # 在仓库根运行，按改动集选步骤，输出各项完整日志
#        bash scripts/verify.sh --all    # 全跑（release.sh 用；CI 环境自动全跑）
#        bash scripts/verify.sh --quiet  # check.sh 只出结论，其余各项通过时不输出、失败时打印日志末尾
#
# 改动集与全跑条件见 scripts/changeset.sh；每步的触发路径在下方 cs_step 声明，开头打印选中与跳过的步骤。
# 任一项失败即停止并以非零退出。须保持 POSIX sh 可解析（check.sh 第 2 项对 scripts/*.sh 跑 sh -n）。
set -u

cd "$(dirname "$0")/.." || exit 1
QUIET=0
ALL=''
for arg in "$@"; do
  case "$arg" in
    --quiet) QUIET=1 ;;
    --all) ALL=--all ;;
    *) echo "用法: bash scripts/verify.sh [--all] [--quiet]" >&2; exit 2 ;;
  esac
done
LOGDIR="$(mktemp -d)" || exit 1
trap 'rm -rf "$LOGDIR"' EXIT

. scripts/changeset.sh
cs_init "$ALL" scripts/verify.sh scripts/check.sh scripts/changeset.sh mise.toml mise.lock
# 触发路径：各项读取或 import 的目录与文件（scripts/X.py* 含其脚本锁）；这些测试都不读 Markdown，按目录触发的步骤用 '!*.md' 排除文档。
cs_step check.sh '*'
cs_step test_safety 'module/v2/*' 'scripts/test_safety.py*' 'scripts/safety_cases/*' 'scripts/test_tj_layer.py' \
  'scripts/build_module_zip.py*' 'scripts/dyntj_strip_candidate.py' '!*.md'
cs_step test_tj_layer 'module/v2/*' 'scripts/test_tj_layer.py*' '!*.md'
cs_step test_webui_units 'module/v3/*' 'scripts/test_webui_units.js' .go-version '!*.md'
cs_step test_deploy_inplace 'scripts/deploy_inplace.sh' 'scripts/test_deploy_inplace.py*'
cs_step test_daemon_overhead 'module/v2/*' 'scripts/test_daemon_overhead.py*' 'scripts/test_tj_layer.py' '!*.md'
cs_step go_fmt '*.go'
cs_step go_vet '*.go' '*go.mod' '*go.sum' .go-version
cs_step go_test '*.go' '*go.mod' '*go.sum' .go-version
cs_step test_daemon_parity 'module/v2/*' 'module/v3/daemon/*' 'scripts/test_daemon_parity.py*' 'scripts/parity_scenarios.py' \
  'scripts/build_daemon.sh' .go-version '!*.md'
cs_step test_charge_integration_matrix 'scripts/test_charge_integration_matrix.py*' 'scripts/charge_integration_matrix.py' \
  'scripts/charge_shadow_lifetime.py' 'scripts/audit_charge_lifetime.py' 'data/charge-integration-matrix/*' '!*.md'
cs_step test_charge_permission_lease 'scripts/charge_permission_lease.py' 'scripts/test_charge_permission_lease.py*'
cs_step test_charge_lease_mutations 'scripts/charge_permission_lease.py' 'scripts/test_charge_permission_lease.py*' \
  'scripts/test_charge_lease_mutations.py*'
cs_step test_charge_shadow_lifetime 'scripts/charge_shadow_lifetime.py' 'scripts/audit_charge_lifetime.py' \
  'scripts/test_charge_shadow_lifetime.py*'
cs_step test_charge_lifetime_mutations 'scripts/charge_shadow_lifetime.py' 'scripts/audit_charge_lifetime.py' \
  'scripts/test_charge_shadow_lifetime.py*' 'scripts/test_charge_lifetime_mutations.py*'
cs_step test_strategy_engineering 'scripts/test_strategy_engineering.py*' 'scripts/gpu_profile_candidate.py' \
  'scripts/perf_config_audit.py' 'scripts/xiaomi_thermal_codec.py' 'scripts/perf_ui_cap_candidate.py' \
  'references/disassembly/*' 'references/scene-config/*' 'data/thermal-config/*' '!*.md'
cs_report 'verify.sh'

# run <名称> <命令...>：未选中的步骤直接跳过
run() {
  name="$1"
  shift
  cs_on "$name" || return 0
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

# check.sh 各节按同一改动集自选；全跑时把 --all 传下去
[ "$CS_ALL" = 1 ] && ALL=--all
if [ "$QUIET" = 1 ]; then
  bash scripts/check.sh --quiet $ALL || { echo "ERR: check.sh 未通过"; exit 1; }
else
  run check.sh bash scripts/check.sh $ALL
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
echo "OK: 选中的离线检查全部通过"
