#!/bin/sh
# 变异对照：每个变异只改临时副本中的 run.sh，确认对应新测试失败（反例有效）。不碰仓库与设备。
R=/workspace/repos/xiaomi17-thermal-research
T=$(mktemp -d /tmp/xtc_mut.XXXXXX)
mkdir -p "$T/module" "$T/scripts"
cp -r "$R/module/v2" "$T/module/v2"; cp "$R/scripts/test_daemon_overhead.py" "$R/scripts/test_tj_layer.py" "$T/scripts/"
cp "$R/module/v2/run.sh" "$T/run.sh.orig"
mut() { # $1=名称 $2=python 替换表达式（old, new）
  cp "$T/run.sh.orig" "$T/module/v2/run.sh"
  python3 - "$T/module/v2/run.sh" "$2" "$3" <<'EOF'
import sys
p,old,new=sys.argv[1:4]; s=open(p).read(); assert s.count(old)>=1, old; open(p,'w').write(s.replace(old,new,1))
EOF
  out=$(python3 "$T/scripts/test_daemon_overhead.py" "$T" 2>&1 | grep '^FAIL' | grep -v 'read_value' | head -3)
  if [ -n "$out" ]; then echo "KILLED $1 :: $out"; else echo "SURVIVED $1"; fi
}
mut rval_fast_drops_value '*) RVAL=$_rv_value ;;' '*) RVAL=${_rv_value%?} ;;'
mut rtemp_no_range_check '  [ "$_rt_v" -gt 200000 ] && return 1
  RTEMP=$_rt_v' '  RTEMP=$_rt_v'
mut rclean_keeps_cr "RVAL=\$(printf '%s' \"\$RVAL\" | tr -d ' \\r\\n')" "RVAL=\$(printf '%s' \"\$RVAL\" | tr -d ' \\n')"
mut adapter_first_occurrence '_av=${_al##*v=}' '_av=${_al#*v=}'
mut adapter_ignores_en '[ "$_ae" = 1 ] || return 0
  case "$_av"' '[ -n "$_ae" ] || return 0
  case "$_av"'
mut effective_last_line 'S_EFF=${_se_line##*effective=}; break' 'S_EFF=${_se_line##*effective=}'
mut sof_off_by_one 'SOF=$((_sf_i-1))' 'SOF=$_sf_i'
mut sof_uses_global_f 'for _sf_f in $2; do
    [ "$_sf_f" -le "$1" ]' 'for f in $2; do
    [ "$f" -le "$1" ]'
mut conf_dirty_never '  [ "$CONF" -nt "$CONF_REF" ] || [ "$CONF" -ot "$CONF_REF" ]' '  return 1'
mut conf_dirty_only_newer '  [ "$CONF" -nt "$CONF_REF" ] || [ "$CONF" -ot "$CONF_REF" ]' '  [ "$CONF" -nt "$CONF_REF" ]'
mut loop_new_subst '  rtemp "$BATTT"; T=$RTEMP' '  T=$(read_temp "$BATTT")'
mut hot_fn_new_subst '  tj_max_v; TJ_NOW=$TJM' '  TJ_NOW=$(tj_max_v; echo "$TJM")'
mut state_key_dropped '    echo "nolimit_bind=$NL_BIND"
' ''
rm -rf "$T"
