#!/usr/bin/env bash
# 仓库守卫检查 —— 机械拦住会导致静默失效的那几类违规。
#
# 用法:  scripts/check.sh          # 在仓库根运行，按改动集选节（改动集见 scripts/changeset.sh）
#        scripts/check.sh --all    # 九节全跑
#        scripts/check.sh --quiet  # 只输出结论
#
# 每条检查都保护一条**会静默失效的不变量**，由来见 docs/repo-checks.md。
# 设计原则：只加机械可判的检查——依赖措辞的判断会时灵时不灵，最终被忽略。
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1
QUIET=0
ALL=''
for arg in "$@"; do
  case "$arg" in
    --quiet) QUIET=1 ;;
    --all) ALL=--all ;;
    *) echo "用法: scripts/check.sh [--all] [--quiet]" >&2; exit 2 ;;
  esac
done

# 每节只在改到它检查的文件时跑；节号不变（文档按「第 N 项」引用），未选中的节不输出。
. scripts/changeset.sh
cs_init "$ALL" scripts/verify.sh scripts/check.sh scripts/changeset.sh
cs_step 1-device-path 'module/*.sh' 'module/v3/daemon/*.go'
cs_step 2-sh-syntax '*.sh'
cs_step 3-state-keys module/v2/run.sh module/v3/daemon/internal/engine/state.go
cs_step 4-md-links '*'
cs_step 5-doc-index 'docs/*'
cs_step 6-emoji '*.md' '*.sh' '*.py' '*.yml' '*.yaml' '*.conf' '*.prop' '*.html' '*.js' '*.css' '*.txt' '*.json' '*.awk' '*.go'
cs_step 7-artifacts '*.zip' '*.apk'
cs_step 8-ci-sync ci/release.yml .github/workflows/release.yml
cs_step 9-webui-version 'module/*/webroot/*'
cs_report 'check.sh'

FAIL=0
WARN=0
pass() { [ "$QUIET" = 1 ] || printf '  ok   %s\n' "$1"; }
fail() { printf '  FAIL %s\n' "$1"; FAIL=$((FAIL+1)); }
warn() { printf '  warn %s\n' "$1"; WARN=$((WARN+1)); }
section() { [ "$QUIET" = 1 ] || printf '\n== %s ==\n' "$1"; }

# ---------------------------------------------------------------- 1
if cs_on 1-device-path; then
# 设备节点路径必须动态解析：编号与路径每次重启都可能变化，写死会**静默失效**
# （日志照常写成功，功能已经不在了）。经历见 docs/repo-checks.md。
# 模式须覆盖下划线：实际混淆目录名形如 ksm_wnuw / ngn_fsjb / xcdqacew。
section "1. 禁止写死设备节点路径"
HITS=$(grep -nE 'cooling_device[0-9]+|thermal_zone[0-9]+|/dev/[A-Za-z0-9_]+/[A-Za-z0-9_]+/' \
        module/v2/*.sh module/v3/*.sh $(find module/v3/daemon -name '*.go' -not -name '*_test.go') 2>/dev/null \
        | grep -vE ':[0-9]+:[[:space:]]*(#|//)' || true)
# Go 里常把 /dev 与后半段拆开拼（e.Sys("/dev") + "/x/y/business-votable"），上面的模式抓不到：
# 凡出现 business-votable 的非注释行，它前面必须紧跟 glob 的 /*/*/
HITS2=$(grep -nE 'business-votable' module/v2/*.sh module/v3/*.sh $(find module/v3/daemon -name '*.go' -not -name '*_test.go') 2>/dev/null \
        | grep -vE ':[0-9]+:[[:space:]]*(#|//)' | grep -vE '/\*/\*/business-votable' || true)
HITS="$HITS${HITS2:+
$HITS2}"
if [ -n "$HITS" ]; then
  fail "模块脚本含字面量设备路径（应改为按 type / glob 动态解析）"
  printf '%s\n' "$HITS" | sed 's/^/       /'
else
  pass "无字面量设备路径"
fi
fi

# ---------------------------------------------------------------- 2
if cs_on 2-sh-syntax; then
section "2. shell 语法"
SHELL_BAD=0
for f in module/v2/*.sh module/v3/*.sh scripts/*.sh; do
  [ -f "$f" ] || continue
  if ! sh -n "$f" 2>/dev/null; then
    fail "语法错误: $f"
    sh -n "$f" 2>&1 | sed 's/^/       /'
    SHELL_BAD=1
  fi
done
[ "$SHELL_BAD" = 0 ] && pass "全部 .sh 通过 sh -n"
fi

# ---------------------------------------------------------------- 3
if cs_on 3-state-keys; then
# state.txt 每行只放一个 key=value：WebUI 按行解析，一行多键会让字段恒空。
# v2（shell）：主循环里生成语句每行一个 echo "key=..."；v3（Go）：键名清单 stateKeys 每项只能是一个键名。
section "3. state.txt 生成语句单键"
MULTI=$(awk '/} > "\$STATEF"/{exit} /STATEF/{f=1} f&&/^ *echo "/{print}' module/v2/run.sh \
        | grep -E '"[a-z_]+=[^"]*" *"[a-z_]+=' || true)
STATE_GO=module/v3/daemon/internal/engine/state.go
# 清单块里除空行与纯注释行外，每一行都必须是 "键名", 的单键形态（声明头那一行不得带键）
BADKEY=$(awk '/^var stateKeys = \[\]string\{$/{f=1; next} f&&/^}/{exit} f{print}' "$STATE_GO" 2>/dev/null \
        | grep -vE '^[[:space:]]*(//.*)?$' | grep -vE '^[[:space:]]*"[a-z0-9_]+",([[:space:]]*//.*)?$' || true)
if [ ! -f "$STATE_GO" ] || ! grep -q '^var stateKeys = \[\]string{$' "$STATE_GO"; then
  fail "$STATE_GO 缺少 stateKeys 清单"
elif [ -n "$MULTI" ] || [ -n "$BADKEY" ]; then
  fail "state.txt 生成语句疑似一行含多个键值"
  printf '%s\n' "$MULTI" "$BADKEY" | sed '/^$/d; s/^/       /'
else
  pass "生成语句均为单键（v2 echo 行与 v3 stateKeys 清单）"
fi
fi

# ---------------------------------------------------------------- 4
if cs_on 4-md-links; then
section "4. Markdown 本地链接与表格分行"
LINK_OUT=$(uv run --locked --script scripts/check_docs.py --self-test)
if [ $? -ne 0 ]; then
  fail "文档结构检查失败"
  printf '%s\n' "$LINK_OUT" | sed 's/^/       /'
else
  pass "全仓 Markdown 本地链接与表格分行通过（含检查器正反例）"
fi
fi

# ---------------------------------------------------------------- 5
if cs_on 5-doc-index; then
# docs/ 下的每篇都要在索引里登记：无人引用的文档等于不存在（接手者找不到）。
# 判据是文件清单比对，机械可判。
section "5. 文档索引无孤儿"
ORPHAN_OUT=$(python3 -c '
import os, re, sys
idx = "docs/README.md"
if not os.path.exists(idx):
    sys.exit(0)
listed = set(re.findall(r"\[([a-zA-Z0-9_.-]+\.md)\]", open(idx, encoding="utf-8").read()))
actual = {f for f in os.listdir("docs") if f.endswith(".md")} - {"README.md"}
missing = sorted(actual - listed)
if missing:
    for m in missing:
        print("      docs/%s 未在 docs/README.md 登记" % m)
    sys.exit(1)
sys.exit(0)
')
if [ $? -ne 0 ]; then
  fail "有文档未登记进索引"
  printf '%s\n' "$ORPHAN_OUT"
else
  pass "docs/ 全部登记"
fi
fi

# ---------------------------------------------------------------- 6
if cs_on 6-emoji; then
# 项目内不使用 emoji：文档与脚本统一用文字表达（表意更稳，且不依赖字体支持）。
section "6. 无 emoji"
EMOJI_OUT=$(python3 -c '
import os, sys, unicodedata
def is_emoji(ch):
    cp = ord(ch)
    if cp in (0xFE0E, 0xFE0F): return True
    if 0x1F000 <= cp <= 0x1FAFF: return True
    if 0x2600 <= cp <= 0x27BF: return True
    if 0x2B00 <= cp <= 0x2BFF: return True
    if cp in (0x2705, 0x274C, 0x2757, 0x2B50, 0x203C, 0x2049): return True
    return False
exts = (".md", ".sh", ".py", ".yml", ".yaml", ".conf", ".prop", ".html", ".js", ".css", ".txt", ".json", ".awk", ".go")
skip = {".git"}
bad = []
for root, dirs, files in os.walk("."):
    dirs[:] = [d for d in dirs if d not in skip]
    for fn in files:
        if not fn.endswith(exts): continue
        p = os.path.join(root, fn)
        try:
            s = open(p, encoding="utf-8").read()
        except UnicodeDecodeError:
            continue
        for i, ch in enumerate(s):
            if is_emoji(ch):
                bad.append("%s:%d U+%04X %s" % (p.lstrip("./"), s[:i].count(chr(10)) + 1, ord(ch), unicodedata.name(ch, "?")))
                break
if bad:
    for b in bad:
        print("      " + b)
    sys.exit(1)
sys.exit(0)
')
if [ $? -ne 0 ]; then
  fail "存在 emoji（项目内用文字表达）"
  printf '%s\n' "$EMOJI_OUT"
else
  pass "无 emoji"
fi
fi

# ---------------------------------------------------------------- 7
if cs_on 7-artifacts; then
section "7. 构建产物未入库"
TRACKED=$(git ls-files 2>/dev/null | grep -E '\.(zip|apk)$' || true)
if [ -n "$TRACKED" ]; then
  fail "仓库跟踪了构建产物（应 gitignore，以 Releases 分发）"
  printf '%s\n' "$TRACKED" | sed 's/^/       /'
else
  pass "无构建产物入库"
fi
fi

# ---------------------------------------------------------------- 8
if cs_on 8-ci-sync; then
section "8. CI 模板同步"
if [ -f ci/release.yml ] && [ -f .github/workflows/release.yml ]; then
  if cmp -s ci/release.yml .github/workflows/release.yml; then
    pass "ci/release.yml 与 .github/workflows/ 一致"
  else
    fail "ci/release.yml 与 .github/workflows/release.yml 不一致（需同步）"
  fi
else
  fail "ci/release.yml 或 .github/workflows/release.yml 缺失（两份须同时存在且一致）"
fi
fi

# ---------------------------------------------------------------- 9
if cs_on 9-webui-version; then
# WebUI 不得写死版本号：页面里的版本只能运行时从 module.prop 取。
section "9. WebUI 无写死版本号"
HW=$(grep -nE 'v[0-9]+\.[0-9]+\.[0-9]+' module/v2/webroot/*.html module/v2/webroot/*.js module/v2/webroot/*.css module/v3/webroot/*.html module/v3/webroot/*.js module/v3/webroot/*.css 2>/dev/null || true)
if [ -n "$HW" ]; then
  fail "WebUI 写死了版本号（应运行时从 module.prop 取）"
  printf '%s\n' "$HW" | sed 's/^/       /'
else
  pass "WebUI 未写死版本号"
fi
fi

# ---------------------------------------------------------------- 汇总
printf '\n'
if [ "$FAIL" -gt 0 ]; then
  printf '检查未通过：%d 项失败，%d 项警告\n' "$FAIL" "$WARN"
  exit 1
fi
printf '选中的检查通过（%d 项警告）\n' "$WARN"
exit 0
