#!/usr/bin/env sh
# 检查器、函数复杂度与代码文件行数上限。verify.sh 调用，也可单独运行：sh scripts/lint.sh
#
# Python 过 ruff check（默认规则集）与函数圈复杂度上限；Shell 过 shellcheck；Go 守护过 staticcheck 与
# 函数认知复杂度上限（测试文件里的函数也算）；Node 测试脚本过 eslint（推荐规则集）与函数圈复杂度上限；
# 代码文件不超过行数上限。
# data/、references/、experiments/ 是留档材料，不查。
# 工具版本钉在下方常量：ruff 与 shellcheck 经 uvx 取，staticcheck 与 gocognit 经 go run 包@版本 取，不进 go.mod；
# eslint 的版本钉在 scripts/eslint/package-lock.json，每次由 npm ci 装进 scripts/eslint/node_modules（已忽略）。
# 每一步直接调用工具并原样透出它的输出，任一步非零即退出。须保持 POSIX sh 可解析（check.sh 第 2 项）。
set -eu
cd "$(dirname "$0")/.."

RUFF_VERSION=0.17.3
# PyPI 包 shellcheck-py 分发 shellcheck，该版本内置 shellcheck 0.11.0。
SHELLCHECK_PY_VERSION=0.11.0.1
STATICCHECK=honnef.co/go/tools/cmd/staticcheck@v0.8.2
GOCOGNIT=github.com/uudashr/gocognit/cmd/gocognit@v1.3.0
# Python 与 JS 函数圈复杂度、Go 函数认知复杂度、单个代码文件行数的上限。
MAX_COMPLEXITY=15
MAX_COGNITIVE=30
MAX_LINES=2000

LIST=$(mktemp)
trap 'rm -f "$LIST"' EXIT
# tracked <pathspec...>：把匹配的文件名（NUL 分隔）写进 $LIST；git 失败时随 set -e 退出。
tracked() {
  git ls-files -z --cached --others --exclude-standard -- "$@" \
    ':(exclude)data/**' ':(exclude)references/**' ':(exclude)experiments/**' >"$LIST"
}

echo "== ruff check"
tracked '*.py'
xargs -0 -r uvx -q "ruff==$RUFF_VERSION" check --isolated --output-format concise -- <"$LIST"
# 复杂度不认行内的 noqa，要放宽只能改这里。
echo "== Python 函数圈复杂度不超过 $MAX_COMPLEXITY"
xargs -0 -r uvx -q "ruff==$RUFF_VERSION" check --isolated --select C901 --ignore-noqa \
  --config "lint.mccabe.max-complexity=$MAX_COMPLEXITY" --output-format concise -- <"$LIST"

# 本机运行或有离线测试的脚本。设备端的采集、标定、观察与实验脚本只在手机上能验证，不在此列。
echo "== shellcheck"
tracked scripts/check.sh scripts/verify.sh scripts/lint.sh scripts/release.sh scripts/build_daemon.sh \
  scripts/deploy_inplace.sh 'module/v3/*.sh'
xargs -0 -r uvx -q --from "shellcheck-py==$SHELLCHECK_PY_VERSION" shellcheck -- <"$LIST"

echo "== Go 守护：staticcheck 与函数认知复杂度不超过 $MAX_COGNITIVE"
(
  cd module/v3/daemon
  # 先查本机模块缓存，缓存里没有再走原来的代理。go run 包@版本 不接受 -mod，所以清掉 GOFLAGS。
  proxy="file://$(go env GOMODCACHE)/cache/download,$(go env GOPROXY)"
  GOFLAGS='' GOPROXY="$proxy" go run "$STATICCHECK" ./...
  GOFLAGS='' GOPROXY="$proxy" go run "$GOCOGNIT" -over "$MAX_COGNITIVE" .
)
# 复杂度不认代码里的豁免标记：gocognit 自己会跳过带标记的函数，所以另查一遍。
if git grep -n 'gocognit:ignore' -- 'module/v3/daemon/*.go'; then
  echo "lint: 不接受 gocognit:ignore 标记" >&2
  exit 1
fi

# 页面脚本 module/v3/webroot/*.js 不在此列。复杂度不认行内的 eslint-disable（配置里 noInlineConfig）。
echo "== eslint 与 JS 函数圈复杂度不超过 $MAX_COMPLEXITY"
npm ci --prefix scripts/eslint --silent --no-audit --no-fund --ignore-scripts
tracked 'scripts/*.js'
xargs -0 -r scripts/eslint/node_modules/.bin/eslint --no-config-lookup -c scripts/eslint/eslint.config.mjs \
  --rule "complexity: [error, $MAX_COMPLEXITY]" --max-warnings 0 -- <"$LIST"

echo "== 代码文件不超过 $MAX_LINES 行"
tracked '*.py' '*.sh' '*.go' '*.js'
xargs -0 -r wc -l -- <"$LIST" | awk -v max="$MAX_LINES" '$2 != "total" && $1 > max { print; bad = 1 } END { exit bad }'
echo "lint: ok"
