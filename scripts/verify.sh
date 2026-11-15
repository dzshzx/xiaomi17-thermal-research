#!/usr/bin/env bash
# 交付前离线检查（均不触碰真实 sysfs）的唯一清单：仓库守卫（guard.sh）、检查器与复杂度上限（lint.sh）、WebUI、原地部署与打包清单测试、Go 守护的格式/静态检查/单元测试、温控策略工程研究原型与 LMH 负载分析脚本回归；合入门禁入口 scripts/check.sh、release.sh、发布 CI（release.yml）与推送 CI（ci.yml）都调用它。
#
# 用法:  bash scripts/verify.sh          # 在仓库根运行，每次全跑，输出各项完整日志
#        bash scripts/verify.sh --quiet  # guard.sh 只出结论，其余各项通过时不输出、失败时打印日志末尾
#
# 任一项失败即停止并以非零退出。须保持 POSIX sh 可解析（guard.sh 第 2 项对 scripts/*.sh 跑 sh -n）。
set -u

cd "$(dirname "$0")/.." || exit 1
QUIET=0
for arg in "$@"; do
  case "$arg" in
    --quiet) QUIET=1 ;;
    *) echo "用法: bash scripts/verify.sh [--quiet]" >&2; exit 2 ;;
  esac
done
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
  bash scripts/guard.sh --quiet || { echo "ERR: guard.sh 未通过"; exit 1; }
else
  run guard bash scripts/guard.sh
fi
run lint sh scripts/lint.sh
run test_webui_units node scripts/test_webui_units.js
run test_deploy_inplace uv run --script scripts/test_deploy_inplace.py
run test_webui_vd uv run --script scripts/test_webui_vd.py
# Go 守护：格式、静态检查与单元测试（本机架构；含安装与卸载脚本的约定用例；真机行为另按验收台账）
go_fmt() (
  cd module/v3/daemon || exit 1
  # 用 go 命令按 go.mod 选出的那份工具链自带的 gofmt；PATH 里的 gofmt 属于本机那份 Go，不一定是同一版。
  root=$(go env GOROOT) || { echo "go 不存在：需要 PATH 上有 Go，版本由 go.mod 的 go 行固定"; exit 1; }
  out=$("$root/bin/gofmt" -l ./cmd ./internal) || exit 1
  test -z "$out" || { echo "$out"; exit 1; }
)
run go_fmt go_fmt
run go_vet sh -c 'cd module/v3/daemon && go vet ./...'
# -count=1：打包清单回归读的是模块目录之外的 module/v3 与 git 的文件清单，go 的测试缓存不跟踪它们，带缓存会漏报
run go_test sh -c 'cd module/v3/daemon && go test -count=1 ./...'
# 研究工具回归：温控策略工程原型、LMH 负载分析；不随模块发布，不碰设备。
run test_strategy_engineering uv run --script scripts/test_strategy_engineering.py
run test_load_thermal_analyze uv run --script scripts/test_load_thermal_analyze.py
echo "OK: 离线检查全部通过"
