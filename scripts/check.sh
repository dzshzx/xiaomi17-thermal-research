#!/usr/bin/env bash
# 检查：交付前离线检查（均不触碰真实 sysfs）的唯一清单：仓库代码规范检查（guard.sh）、Python 允许清单、检查器与复杂度上限（lint.sh）、WebUI、Go 守护（module/v3/daemon）
# 与研究工具（tools/：原地部署、温控策略工程原型、LMH 负载分析、WebUI 工具）的版本断言、格式、静态检查与测试；合入前检查（wt check）、发版工作流（release.yml）与手动或定时的 CI（ci.yml）都调用它。
#
# 用法:  bash scripts/check.sh   # 在仓库根运行，每次全跑，输出各项完整日志
#
# 任一项失败即停止并以非零退出。须保持 POSIX sh 可解析（guard.sh 第 2 项对 scripts/*.sh 跑 sh -n）。
set -u

cd "$(dirname "$0")/.." || exit 1
[ $# -eq 0 ] || { echo "用法: bash scripts/check.sh" >&2; exit 2; }

# run <名称> <命令...>
run() {
  name="$1"
  shift
  printf '\n== %s\n' "$name"
  "$@" && return 0
  echo "ERR: $name 未通过"
  exit 1
}

# 共用的检查函数、工具版本与上限在 scripts/gatelib.sh。
# shellcheck source=scripts/gatelib.sh
. scripts/gatelib.sh

run guard bash scripts/guard.sh
# 仓里留下的 Python 只能是 scripts/python-allowlist.txt 列出的文件或目录前缀（以 / 结尾）下的文件；
# 清单的每一行都要还对得上至少一个文件，删掉的脚本同时从清单里去掉。新工具用 Go 写进 tools/。
run python_allowlist gate_python_allowlist
run lint sh scripts/lint.sh
run test_webui_units node scripts/test_webui_units.js
# Go 模块：module/v3/daemon（守护 xtcd 与打包工具，随模块发布）与 tools（研究与 WebUI 工具 xtctool，不随模块发布）。
# 两个模块的 go 行相同；用 PATH 上的 go，不设 GOTOOLCHAIN，所以先断言选出的版本就是 go 行、且没有 toolchain 行（gate_go_version）。
# 用 go 命令按 go.mod 选出的那份工具链自带的 gofmt；PATH 里的 gofmt 属于本机那份 Go，不一定是同一版。
go_fmt() (
  cd "$1" || exit 1
  shift
  root=$(go env GOROOT) || exit 1
  out=$("$root/bin/gofmt" -l "$@") || exit 1
  test -z "$out" || { echo "$out"; exit 1; }
)
# 检查里的 go test 一律带 -count=1，不用测试缓存。
# 守护：本机架构的单元测试，含安装与卸载脚本的约定用例；真机行为另按验收台账。
run go_version gate_go_version module/v3/daemon
run go_fmt go_fmt module/v3/daemon ./cmd ./internal
run go_vet sh -c 'cd module/v3/daemon && go vet ./...'
run go_test sh -c 'cd module/v3/daemon && go test -count=1 ./...'
# 研究工具：原地部署脚本、温控策略工程原型、LMH 负载分析与 WebUI 工具的测试；不碰设备。
run tools_version gate_go_version tools
run tools_fmt go_fmt tools ./cmd ./internal
run tools_vet sh -c 'cd tools && go vet ./...'
run tools_test sh -c 'cd tools && go test -count=1 ./...'
echo "OK: 离线检查全部通过"
