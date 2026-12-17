#!/usr/bin/env bash
# 仓库代码规范检查 —— 机械拦住会导致静默失效的那几类违规。
#
# 用法:  scripts/guard.sh          # 在仓库根运行，各节全跑
#
# 每条检查都保护一条**会静默失效的不变量**，由来见 docs/repo-checks.md；节号为 1、2、9（文档按「第 N 项」引用）。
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
# sources <模式>：在模块脚本、设备实验脚本与守护的非测试 Go 源码里找模式，输出 文件:行号:内容
sources() {
  grep -HnE --exclude=guard.sh "$1" module/v3/*.sh scripts/*.sh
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
  fail "脚本或守护含字面量设备路径（应改为按 type / glob 动态解析）"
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
# 公开仓防回流：禁止出现私有仓名、私有技能挂载路径或本机家目录路径。
section "10. 公开仓无私有路径或私有仓名"
PRIV=$(git grep -nE 'home-repo|fleet-state|dotfiles|/files/skills/apk-reverse|/home/ubuntu/' -- ':!scripts/guard.sh' 2>/dev/null || true)
if [ -n "$PRIV" ]; then
  fail "公开仓包含私有仓名或本机私有路径"
  printf '%s\n' "$PRIV" | sed 's/^/       /'
else
  pass "无私有仓名或本机私有路径"
fi

# ---------------------------------------------------------------- 汇总
printf '\n'
if [ "$FAIL" -gt 0 ]; then
  printf '检查未通过：%d 项失败\n' "$FAIL"
  exit 1
fi
printf '检查通过\n'
exit 0
