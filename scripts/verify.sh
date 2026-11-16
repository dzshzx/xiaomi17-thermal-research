#!/usr/bin/env bash
# 交付前离线检查（均不触碰真实 sysfs）的唯一清单：仓库守卫（guard.sh）、Python 允许清单、检查器与复杂度上限（lint.sh）、WebUI、Go 守护（module/v3/daemon）
# 与研究工具（tools/：原地部署、温控策略工程原型、LMH 负载分析、WebUI 工具）的版本断言、格式、静态检查与测试；合入门禁入口 scripts/check.sh、发版工作流（release.yml）与推送 CI（ci.yml）都调用它。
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
# 仓里留下的 Python 只能是 scripts/python-allowlist.txt 列出的文件或目录前缀（以 / 结尾）下的文件；
# 清单的每一行都要还对得上至少一个文件，删掉的脚本同时从清单里去掉。新工具用 Go 写进 tools/。
python_allowlist() {
  git ls-files -z -- '*.py' | tr '\0' '\n' | awk '
    NR == FNR { if ($0 != "" && $0 !~ /^#/) { allow[$0] = 1; used[$0] = 0 } next }
    {
      hit = 0
      for (a in allow) if ($0 == a || (a ~ /\/$/ && index($0, a) == 1)) { used[a] = 1; hit = 1 }
      if (!hit) { print "不在允许清单里的 Python 文件：" $0; bad = 1 }
    }
    END {
      for (a in used) if (!used[a]) { print "允许清单里这一行没有对应的文件：" a; bad = 1 }
      exit bad
    }' scripts/python-allowlist.txt -
}
run python_allowlist python_allowlist
run lint sh scripts/lint.sh
run test_webui_units node scripts/test_webui_units.js
# Go 模块：module/v3/daemon（守护 xtcd 与打包工具，随模块发布）与 tools（研究与 WebUI 工具 xtctool，不随模块发布）。
# 两个模块的 go 行相同；用 PATH 上的 go，不设 GOTOOLCHAIN，所以先断言选出的版本就是 go 行、且没有 toolchain 行。
go_version() (
  cd "$1" || exit 1
  want=$(sed -n 's/^go //p' go.mod)
  got=$(go env GOVERSION) || { echo "go 不存在：需要 PATH 上有 Go，版本由 go.mod 的 go 行固定"; exit 1; }
  if grep -q '^toolchain ' go.mod; then echo "$1/go.mod 不许有 toolchain 行"; exit 1; fi
  test "$got" = "go$want" || { echo "$1：go env GOVERSION 是 $got，go.mod 的 go 行是 $want"; exit 1; }
)
# 用 go 命令按 go.mod 选出的那份工具链自带的 gofmt；PATH 里的 gofmt 属于本机那份 Go，不一定是同一版。
go_fmt() (
  cd "$1" || exit 1
  shift
  root=$(go env GOROOT) || exit 1
  out=$("$root/bin/gofmt" -l "$@") || exit 1
  test -z "$out" || { echo "$out"; exit 1; }
)
# 守护：本机架构的单元测试，含安装与卸载脚本的约定用例；真机行为另按验收台账。
run go_version go_version module/v3/daemon
run go_fmt go_fmt module/v3/daemon ./cmd ./internal
run go_vet sh -c 'cd module/v3/daemon && go vet ./...'
# -count=1：打包清单回归读的是模块目录之外的 module/v3 与 git 的文件清单，go 的测试缓存不跟踪它们，带缓存会漏报
run go_test sh -c 'cd module/v3/daemon && go test -count=1 ./...'
# 研究工具：原地部署脚本、温控策略工程原型、LMH 负载分析与 WebUI 工具的测试；不碰设备。
run tools_version go_version tools
run tools_fmt go_fmt tools ./cmd ./internal
run tools_vet sh -c 'cd tools && go vet ./...'
# -count=1：测试经子进程跑 scripts/deploy_inplace.sh，并读 module/v3、references/、data/ 下模块目录之外的文件，测试缓存不跟踪它们
run tools_test sh -c 'cd tools && go test -count=1 ./...'
echo "OK: 离线检查全部通过"
