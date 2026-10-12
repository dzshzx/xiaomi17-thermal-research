#!/system/bin/sh
O=$1
calc_body() {
  p1=$(read_temp "$Z_PA1"); [ -n "$p1" ] || p1=35000
  ct=$(read_temp "$Z_CT");  [ -n "$ct" ] || ct=35000
  p2=$(read_temp "$Z_PA2"); [ -n "$p2" ] || p2=35000
  qt=$(read_temp "$Z_QT");  [ -n "$qt" ] || qt=35000
  wt=$(read_temp "$Z_WT");  [ -n "$wt" ] || wt=35000
  bt=$(read_temp "$Z_BT");  [ -n "$bt" ] || bt=35000
  cu=$(read_temp "$Z_CU");  [ -n "$cu" ] || cu=35000
  f=$(( (-182*p1 -80*ct +80*p2 +1082*qt -360*wt +35*bt +340*cu)/1000 + 1704 ))
  b=$(( (-115*p1 -138*ct +124*p2 +775*qt -265*wt +209*bt +373*cu)/1000 + 212 ))
  l=$(( (-215*p1 -3*ct +516*p2 +866*qt -369*wt -30*bt +82*cu)/1000 + 3779 ))
  r=$(( (-130*p1 -99*ct +48*p2 +1140*qt -318*wt +30*bt +251*cu)/1000 + 1191 ))
  t=$(( (-195*p1 -13*ct +350*p2 +1065*qt -356*wt -74*bt +84*cu)/1000 + 3290 ))
  m=$f
  [ "$b" -gt "$m" ] && m=$b
  [ "$l" -gt "$m" ] && m=$l
  [ "$r" -gt "$m" ] && m=$r
  [ "$t" -gt "$m" ] && m=$t
  # 公式在毫摄氏度(m°C)域计算；对外统一换算为 0.1°C（与 config 曲线阈值同单位）
  BODY=$(( m / 100 ))
  DIR_F=$(( f / 100 )); DIR_B=$(( b / 100 )); DIR_L=$(( l / 100 ))
  DIR_R=$(( r / 100 )); DIR_T=$(( t / 100 ))
}
tj_max() { # m°C；没有任何有效读数时输出空串（故障），不能当作 0°C
  _m=""
  for _p in $TJ_ZONES; do
    read -r _v 2>/dev/null < "$_p" || continue
    case "$_v" in ''|*[!0-9]*) continue ;; esac
    if [ -z "$_m" ] || [ "$_v" -gt "$_m" ]; then _m=$_v; fi
  done
  echo "$_m"
}
base_tj_cpu_max() { # 只取 CPU 核心传感器(cpu-0-*/cpu-1-*)的最高值(m°C)；无读数输出空串
  _m=""
  for _p in $TJ_ZONES; do
    case "$_p" in */thermal_zone*) ;; *) continue ;; esac
    _ty=$(cat "${_p%/temp}/type" 2>/dev/null)
    case "$_ty" in cpu-0-*|cpu-1-*) ;; *) continue ;; esac
    read -r _v 2>/dev/null < "$_p" || continue
    case "$_v" in ''|*[!0-9]*) continue ;; esac
    if [ -z "$_m" ] || [ "$_v" -gt "$_m" ]; then _m=$_v; fi
  done
  echo "$_m"
}
base_read_temp() {
  [ -n "$1" ] || return 1
  v=$(cat "$1" 2>/dev/null | tr -d ' \r\n')
  case "$v" in ''|-|*[!0-9-]*|?*-*) return 1 ;; esac   # 只接受「可选前导负号 + 数字」
  [ "$v" -lt -40000 ] && return 1
  [ "$v" -gt 200000 ] && return 1
  echo "$v"
}

. "$O/combined.funcs.sh"
pass=0; fail=0
check_temp() {
 a=$(base_read_temp "$1" 2> "$O/base.err"); ar=$?
 b=$(read_temp "$1" 2> "$O/new.err"); br=$?
 if [ "$a:$ar" = "$b:$br" ] && cmp -s "$O/base.err" "$O/new.err"; then pass=$((pass+1)); else echo "FAIL temp $1 old=<$a>:$ar new=<$b>:$br"; fail=$((fail+1)); fi
}
for f in "$O"/regression/[0-9]* "$O/regression/missing" "$O/regression/directory" ''; do check_temp "$f"; done
# Preserve 'no usable reading' and selective CPU-only max behavior.
for tcase in normal missing_temp invalid_temp missing_type no_newline_type gpu_only partial negative empty all_missing; do
 z="$O/regression/thermal_zone_test"; z2="$O/regression/thermal_zone_second"; mkdir -p "$z" "$z2"
 echo cpu-0-1-0 > "$z/type"; echo 65000 > "$z/temp"; echo cpu-1-0-0 > "$z2/type"; echo 75000 > "$z2/temp"
 TJ_ZONES="$z/temp $z2/temp"
 case "$tcase" in
 missing_temp) rm "$z/temp";; invalid_temp) echo invalid > "$z/temp";; missing_type) rm "$z/type";;
 no_newline_type) printf cpu-0-1-0 > "$z/type";; gpu_only) echo gpuss-0 > "$z/type"; echo gpuss-1 > "$z2/type";;
 partial) echo 0 > "$z/temp"; echo invalid > "$z2/temp";; negative) echo -100 > "$z/temp"; echo -200 > "$z2/temp";;
 empty) echo '' > "$z/temp"; echo '' > "$z2/temp";; all_missing) rm "$z/temp" "$z2/temp";; esac
 a=$(base_tj_cpu_max 2> "$O/base.err"); ar=$?; b=$(tj_cpu_max 2> "$O/new.err"); br=$?
 if [ "$a:$ar" = "$b:$br" ] && cmp -s "$O/base.err" "$O/new.err"; then pass=$((pass+1)); else echo "FAIL cpu $tcase old=<$a>:$ar new=<$b>:$br"; fail=$((fail+1)); fi
done
echo "DIFFERENTIAL PASS=$pass FAIL=$fail"
[ "$fail" = 0 ]
