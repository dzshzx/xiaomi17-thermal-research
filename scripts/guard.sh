#!/usr/bin/env bash
# 仓库代码规范检查 —— 机械拦住会导致静默失效的那几类违规。
#
# 用法:  scripts/guard.sh          # 在仓库根运行，各节全跑
#
# 每条检查都保护一条**会静默失效的不变量**，由来见 docs/repo-checks.md；节号为 1、2、9、10、11（文档按「第 N 项」引用）。
# 设计原则：只加机械可判的检查——依赖措辞的判断会时灵时不灵，最终被忽略。
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1

FAIL=0
pass() { printf '  ok   %s\n' "$1"; }
fail() { printf '  FAIL %s\n' "$1"; FAIL=$((FAIL+1)); }
section() { printf '\n== %s ==\n' "$1"; }

# ---------------------------------------------------------------- 1
# 设备节点路径必须动态解析：编号与路径每次重启都可能变化，写死会**静默失效**
# （日志照常写成功，功能已经不在了）。经历见 docs/repo-checks.md。
# 模式须覆盖下划线：实际混淆目录名形如 ksm_wnuw / ngn_fsjb / xcdqacew。
section "1. 禁止写死设备节点路径"
# sources <模式>：在模块脚本与守护的非测试 Go 源码里找模式，输出 文件:行号:内容
sources() {
  grep -HnE "$1" module/v3/*.sh
  find module/v3/daemon -name '*.go' -not -name '*_test.go' -exec grep -HnE "$1" {} +
}
HITS=$(sources 'cooling_device[0-9]+|thermal_zone[0-9]+|/dev/[A-Za-z0-9_]+/[A-Za-z0-9_]+/' 2>/dev/null \
        | grep -vE ':[0-9]+:[[:space:]]*(#|//)' || true)
# Go 里常把 /dev 与后半段拆开拼（e.Sys("/dev") + "/x/y/business-votable"），上面的模式抓不到：
# 凡出现 business-votable 的非注释行，它前面必须紧跟 glob 的 /*/*/
HITS2=$(sources 'business-votable' 2>/dev/null \
        | grep -vE ':[0-9]+:[[:space:]]*(#|//)' | grep -vE '/\*/\*/business-votable' || true)
HITS="$HITS${HITS2:+
$HITS2}"
if [ -n "$HITS" ]; then
  fail "模块脚本含字面量设备路径（应改为按 type / glob 动态解析）"
  printf '%s\n' "$HITS" | sed 's/^/       /'
else
  pass "无字面量设备路径"
fi

# ---------------------------------------------------------------- 2
section "2. shell 语法"
SHELL_BAD=0
for f in module/v3/*.sh scripts/*.sh; do
  [ -f "$f" ] || continue
  if ! sh -n "$f" 2>/dev/null; then
    fail "语法错误: $f"
    sh -n "$f" 2>&1 | sed 's/^/       /'
    SHELL_BAD=1
  fi
done
[ "$SHELL_BAD" = 0 ] && pass "全部 .sh 通过 sh -n"

# ---------------------------------------------------------------- 9
# WebUI 不得写死版本号：页面里的版本只能运行时从 module.prop 取。
section "9. WebUI 无写死版本号"
HW=$(grep -nE 'v[0-9]+\.[0-9]+\.[0-9]+' module/v3/webroot/*.html module/v3/webroot/*.js module/v3/webroot/*.css 2>/dev/null || true)
if [ -n "$HW" ]; then
  fail "WebUI 写死了版本号（应运行时从 module.prop 取）"
  printf '%s\n' "$HW" | sed 's/^/       /'
else
  pass "WebUI 未写死版本号"
fi

# ---------------------------------------------------------------- 10
# 版本只来自 tag：仓里的 module.prop 保持占位，正式包的版本由发版工作流写入。
section "10. module.prop 保持占位版本"
if grep -qx 'version=v0.0.0-dev' module/v3/module.prop && grep -qx 'versionCode=0' module/v3/module.prop; then
  pass "module.prop 为占位 v0.0.0-dev / 0"
else
  fail "module/v3/module.prop 须保持 version=v0.0.0-dev、versionCode=0（版本以 tag 为准，发版时写入）"
fi

# ---------------------------------------------------------------- 11
# 索引登记：docs/*.md 登记在 docs/README.md，scripts/ 下的 .sh、.js 登记在 scripts/README.md。
# 索引里写成 `前缀*.sh` 的通配条目也算登记。
# registered <文件名> <索引>：索引里出现该文件名，或有反引号里的通配条目匹配它
registered() {
  grep -qE "(^|[^A-Za-z0-9_.-])$(printf '%s' "$1" | sed 's/[.]/\\./g')([^A-Za-z0-9_-]|$)" "$2" && return 0
  bt='`'
  while IFS= read -r pat; do
    # shellcheck disable=SC2254 # pat 是索引里的通配条目，要按模式匹配
    case "$1" in $pat) return 0 ;; esac
  done <<EOF2
$(grep -oE "${bt}[A-Za-z0-9_./-]*[*][A-Za-z0-9_.*/-]*${bt}" "$2" | tr -d "$bt")
EOF2
  return 1
}
section "11. 文档与脚本登记到索引"
UNREG=""
for f in docs/*.md; do
  [ "$f" = docs/README.md ] && continue
  registered "${f#docs/}" docs/README.md || UNREG="$UNREG $f"
done
for f in scripts/*.sh scripts/*.js; do
  [ -f "$f" ] || continue
  registered "${f#scripts/}" scripts/README.md || UNREG="$UNREG $f"
done
if [ -n "$UNREG" ]; then
  fail "未登记到所在目录的 README.md 索引:$UNREG"
else
  pass "docs/ 与 scripts/ 的文件都已登记"
fi

# ---------------------------------------------------------------- 汇总
printf '\n'
if [ "$FAIL" -gt 0 ]; then
  printf '检查未通过：%d 项失败\n' "$FAIL"
  exit 1
fi
printf '检查通过\n'
exit 0
