#!/usr/bin/env sh
# 检查器、函数复杂度与代码文件行数上限。门禁 check.sh 调用，也可单独运行：sh scripts/lint.sh
#
# Shell 过 shellcheck；两个 Go 模块（module/v3/daemon、tools）过 staticcheck 与函数认知复杂度上限（测试文件里的函数也算）；
# 页面脚本与 Node 测试脚本过 eslint（推荐规则集）与函数认知复杂度上限（Biome）；代码文件不超过行数上限。
# data/、references/、experiments/ 是留档材料，scripts/frozen/ 是冻结的一次性研究脚本，都不查；仓里留下的 Python 只在这两处
# （scripts/python-allowlist.txt），所以不查 Python。
# 工具版本与上限固定在 scripts/gatelib.sh：shellcheck 经 uvx 取，staticcheck 与 gocognit 经 go run 包@版本 取，不进 go.mod；
# eslint 与 Biome 的版本固定在 scripts/eslint/package-lock.json，每次由 npm ci 装进 scripts/eslint/node_modules（已忽略）。
# 每一步直接调用工具并原样透出它的输出，任一步非零即退出。须保持 POSIX sh 可解析（guard.sh 第 2 项）。
set -eu
cd "$(dirname "$0")/.."

# Go 函数认知复杂度（MAX_COGNITIVE）、单个代码文件行数（MAX_LINES）的上限在
# scripts/gatelib.sh；JS 的认知复杂度上限 15 写在 scripts/eslint/biome.json。
# shellcheck source=scripts/gatelib.sh
. scripts/gatelib.sh

LIST=$(mktemp)
PAGE=$(mktemp)
trap 'rm -f "$LIST" "$PAGE"' EXIT
# tracked <pathspec...>：把匹配的文件名（NUL 分隔）写进 $LIST；git 失败时随 set -e 退出。
tracked() {
  git ls-files -z --cached --others --exclude-standard -- "$@" \
    ':(exclude)data/**' ':(exclude)references/**' ':(exclude)experiments/**' ':(exclude)scripts/frozen/**' >"$LIST"
}

# 设备端脚本的 shebang 是 /system/bin/sh，shellcheck 按 POSIX sh 查。
echo "== shellcheck"
tracked '*.sh'
xargs -0 -r uvx -q --from "shellcheck-py==$SHELLCHECK_PY_VERSION" shellcheck -- <"$LIST"

for mod in module/v3/daemon tools; do
  echo "== Go（$mod）：staticcheck 与函数认知复杂度不超过 $MAX_COGNITIVE"
  (
    cd "$mod"
    # gate_go_run 先查本机模块缓存，缓存里没有再走原来的代理。
    gate_go_run "$STATICCHECK" ./...
    gate_go_run "$GOCOGNIT" -over "$MAX_COGNITIVE" .
  )
done
# 复杂度不认代码里的豁免标记：gocognit 自己会跳过带标记的函数，所以另查一遍。
gate_no_marker 'gocognit:ignore' 'module/v3/daemon/*.go' 'tools/*.go'

# eslint 不认行内的 eslint-disable（配置里 noInlineConfig）。
echo "== eslint"
npm ci --prefix scripts/eslint --silent --no-audit --no-fund --ignore-scripts
tracked 'scripts/*.js' 'module/v3/webroot/*.js'
xargs -0 -r scripts/eslint/node_modules/.bin/eslint --no-config-lookup -c scripts/eslint/eslint.config.mjs \
  --max-warnings 0 -- <"$LIST"
echo "== JS 函数认知复杂度不超过 15（Biome，上限在 scripts/eslint/biome.json）"
# 只认 scripts/eslint/biome.json 这一份 Biome 配置：子目录里的 biome.json（root: false）能关掉复杂度规则或排除文件，
# --config-path 也拦不住。
configs=$(git ls-files -co --exclude-standard -- '*biome.json' '*biome.jsonc')
if [ "$configs" != "scripts/eslint/biome.json" ]; then
  echo "lint: Biome 配置只能是 scripts/eslint/biome.json，现有：$configs" >&2
  exit 1
fi
xargs -0 -r scripts/eslint/node_modules/.bin/biome lint --config-path scripts/eslint/biome.json -- <"$LIST"
# 复杂度不认代码里的豁免标记：Biome 没有让 biome-ignore 失效的开关，所以另查一遍。
gate_no_marker 'biome-ignore' 'scripts/*.js' 'module/v3/webroot/*.js'
# 页面脚本的顶层声明共享全局作用域：按 index.html 里 <script src> 的顺序拼成一份，查未定义与未使用的名字。
echo "== eslint：页面脚本拼接后的未定义与未使用"
sed -n 's|.*<script src="\([A-Za-z0-9_.-]*\.js\)"></script>.*|module/v3/webroot/\1|p' module/v3/webroot/index.html >"$LIST"
test -s "$LIST" || { echo "lint: index.html 里没找到页面脚本" >&2; exit 1; }
xargs cat <"$LIST" >"$PAGE"
scripts/eslint/node_modules/.bin/eslint --no-config-lookup -c scripts/eslint/eslint.concat.config.mjs \
  --max-warnings 0 --stdin --stdin-filename module/v3/webroot/all.js <"$PAGE"

echo "== 代码文件不超过 $MAX_LINES 行"
tracked '*.sh' '*.go' '*.js'
xargs -0 -r wc -l -- <"$LIST" | awk -v max="$MAX_LINES" '$2 != "total" && $1 > max { print; bad = 1 } END { exit bad }'
echo "lint: ok"
