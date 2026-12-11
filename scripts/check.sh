#!/usr/bin/env bash
# 检查：交付前离线检查（均不触碰真实 sysfs）的唯一清单：仓库代码规范检查（guard.sh）、WebUI 测试与 ESLint、
# Go 守护（module/v3/daemon）与研究工具（tools/）的版本断言、gofmt、go vet、staticcheck 与 go test；
# 合入（wt land）与发版工作流（release.yml）调用它。
#
# 用法:  bash scripts/check.sh   # 在仓库根运行，每次全跑，输出各项完整日志
#
# 任一项失败即停止并以非零退出。须保持 POSIX sh 可解析（guard.sh 第 2 项对 scripts/*.sh 跑 sh -n）。
set -u

cd "$(dirname "$0")/.." || exit 1
[ $# -eq 0 ] || { echo "用法: bash scripts/check.sh" >&2; exit 2; }

STATICCHECK="honnef.co/go/tools/cmd/staticcheck@v0.8.2"

# run <名称> <命令...>
run() {
  name="$1"
  shift
  printf '\n== %s\n' "$name"
  "$@" && return 0
  echo "ERR: $name 未通过"
  exit 1
}

check_go_version() (
  cd "$1" || exit 1
  if grep -q '^toolchain' go.mod; then
    echo "check: $1/go.mod 不应有 toolchain 行，版本只由 go 行固定" >&2
    exit 1
  fi
  want="go$(sed -n 's/^go \([0-9][0-9.]*\)$/\1/p' go.mod)"
  have=$(go env GOVERSION 2>/dev/null || true)
  if [ "$have" != "$want" ]; then
    echo "check: $1 的 Go 工具链是 ${have:-（没有 go）}，与 $1/go.mod 的 $want 不符" >&2
    exit 1
  fi
)

go_fmt() (
  cd "$1" || exit 1
  shift
  root=$(go env GOROOT) || exit 1
  out=$("$root/bin/gofmt" -l "$@") || exit 1
  test -z "$out" || { echo "$out"; exit 1; }
)

check_eslint() (
  LIST=$(mktemp)
  PAGE=$(mktemp)
  trap 'rm -f "$LIST" "$PAGE"' EXIT
  [ scripts/eslint/node_modules/.package-lock.json -nt scripts/eslint/package-lock.json ] ||
    npm ci --prefix scripts/eslint --silent --no-audit --no-fund --ignore-scripts || exit 1
  git ls-files -z --cached --others --exclude-standard -- 'scripts/*.js' 'module/v3/webroot/*.js' >"$LIST" || exit 1
  xargs -0 -r scripts/eslint/node_modules/.bin/eslint --no-config-lookup -c scripts/eslint/eslint.config.mjs \
    --max-warnings 0 -- <"$LIST" || exit 1
  sed -n 's|.*<script src="\([A-Za-z0-9_.-]*\.js\)"></script>.*|module/v3/webroot/\1|p' module/v3/webroot/index.html >"$LIST" || exit 1
  test -s "$LIST" || { echo "check: index.html 里没找到页面脚本" >&2; exit 1; }
  xargs cat <"$LIST" >"$PAGE" || exit 1
  scripts/eslint/node_modules/.bin/eslint --no-config-lookup -c scripts/eslint/eslint.concat.config.mjs \
    --max-warnings 0 --stdin --stdin-filename module/v3/webroot/all.js <"$PAGE"
)

run guard bash scripts/guard.sh
run test_webui_units node scripts/test_webui_units.js
run eslint check_eslint

STATICCHECK_GOPROXY="file://$(go env GOMODCACHE)/cache/download,$(go env GOPROXY)"

run go_version check_go_version module/v3/daemon
run go_fmt go_fmt module/v3/daemon ./cmd ./internal
run go_vet sh -c 'cd module/v3/daemon && go vet ./...'
run go_staticcheck env GOPROXY="$STATICCHECK_GOPROXY" sh -c "cd module/v3/daemon && go run $STATICCHECK ./..."
run go_test sh -c 'cd module/v3/daemon && go test -count=1 ./...'

run tools_version check_go_version tools
run tools_fmt go_fmt tools ./cmd ./internal
run tools_vet sh -c 'cd tools && go vet ./...'
run tools_staticcheck env GOPROXY="$STATICCHECK_GOPROXY" sh -c "cd tools && go run $STATICCHECK ./..."
run tools_test sh -c 'cd tools && go test -count=1 ./...'
echo "OK: 离线检查全部通过"
