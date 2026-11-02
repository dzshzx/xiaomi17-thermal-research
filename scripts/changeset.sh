# shellcheck shell=sh
# 门禁按改动集选步骤，由门禁脚本 source；保持 POSIX sh 可解析。
#
# 改动集：默认分支（origin/HEAD，退而 origin/main、origin/master）与 HEAD 的分叉点起已提交的改动，
# 加暂存、未暂存与未跟踪（不含已忽略）的路径。环境变量 GATE_BASE 可换基准，如 GATE_BASE=HEAD 只看未提交改动。
# 全跑的情形：参数 --all；CI 变量非空；找不到基准；改动集为空（发布或已合入的提交）；改动集命中全跑模式。
# 模式是 case 通配：* 跨目录（*.go 即任意层的 .go 文件）；以 ! 开头的模式排除命中它的路径。

# _cs_fork <候选基准...>：找到第一个能与 HEAD 求出分叉点的基准，置 _cs_ref 与 _cs_base。
_cs_fork() {
  for _cs_ref in "$@"; do
    [ -n "$_cs_ref" ] && _cs_base=$(git merge-base "$_cs_ref" HEAD 2>/dev/null) && return 0
  done
  _cs_ref=$* _cs_base=''
  return 1
}

# cs_init <--all 或空串> <全跑模式...>
cs_init() {
  CS_ALL=0 CS_FILES='' CS_SEL='' CS_SKIP=''
  _cs_flag=$1
  shift
  if [ "$_cs_flag" = --all ]; then
    CS_ALL=1 CS_WHY='全跑：--all'
    return 0
  fi
  if [ -n "${CI:-}" ]; then
    CS_ALL=1 CS_WHY='全跑：CI 环境'
    return 0
  fi
  if [ -n "${GATE_BASE:-}" ]; then
    _cs_fork "$GATE_BASE"
  else
    _cs_fork "$(git symbolic-ref -q --short refs/remotes/origin/HEAD 2>/dev/null)" origin/main origin/master
  fi || {
    CS_ALL=1 CS_WHY="全跑：找不到 $_cs_ref 与 HEAD 的分叉点"
    return 0
  }
  CS_FILES=$({
    git -c core.quotePath=false diff --name-only --no-renames "$_cs_base"
    git -c core.quotePath=false ls-files --others --exclude-standard
  } | sort -u)
  _cs_n=$(printf '%s' "$CS_FILES" | grep -c . || true)
  _cs_from="自 $_cs_ref 分叉点 $(git rev-parse --short "$_cs_base") 起"
  if [ "$_cs_n" = 0 ]; then
    CS_ALL=1 CS_WHY="全跑：${_cs_from}改动集为空"
  elif cs_hit "$@"; then
    CS_ALL=1 CS_WHY="全跑：${_cs_from} $_cs_n 个路径，含门禁脚本或工具链配置"
  else
    CS_WHY="按改动选：${_cs_from} $_cs_n 个路径"
  fi
}

# cs_hit <模式...>：改动集中有路径命中任一正模式且不命中任何 ! 模式时返回 0。
# shellcheck disable=SC2254 # 模式按通配匹配，故意不加引号
cs_hit() {
  printf '%s\n' "$CS_FILES" | (
    while IFS= read -r _cs_f; do
      [ -n "$_cs_f" ] || continue
      _cs_pos=1 _cs_neg=1
      for _cs_p in "$@"; do
        case $_cs_p in
          '!'*) case $_cs_f in ${_cs_p#!}) _cs_neg=0 ;; esac ;;
          *) case $_cs_f in $_cs_p) _cs_pos=0 ;; esac ;;
        esac
      done
      [ "$_cs_pos" = 0 ] && [ "$_cs_neg" = 1 ] && exit 0
    done
    exit 1
  )
}

# cs_step <步骤名> <触发模式...>：全跑或改动集命中时选中该步骤。
cs_step() {
  _cs_name=$1
  shift
  if [ "$CS_ALL" = 1 ] || cs_hit "$@"; then
    CS_SEL="$CS_SEL $_cs_name"
  else
    CS_SKIP="$CS_SKIP $_cs_name"
  fi
}

# cs_on <步骤名>：该步骤已选中时返回 0。
cs_on() {
  case "$CS_SEL " in *" $1 "*) return 0 ;; esac
  return 1
}

# cs_report <标签>：打印改动集来由与选中、跳过的步骤。
cs_report() {
  printf '%s %s\n' "$1" "$CS_WHY"
  printf '  选中:%s\n' "${CS_SEL:- 无}"
  printf '  跳过:%s\n' "${CS_SKIP:- 无}"
}
