#!/system/bin/sh
# $1 fixture dir, $2 function variant, $3 section, $4 iterations; reads only fixture + /proc.
D=$1; VAR=$2; SECTION=$3; N=${4:-10}
case "$D" in /data/local/tmp/eta/daemon-overhead-*/*|/workspace/*) ;; *) echo INVALID_FIXTURE >&2; exit 2;; esac
. "${D%/fixture}/$VAR.funcs.sh"
. "$D/env.sh"
read_ticks() {
 IFS= read -r _bs < /proc/$$/stat
 _bs=${_bs##*) }; set -- $_bs; shift 11
 BT_SELF=$(($1+$2)); BT_CHILD=$(($3+$4))
 IFS=' ' read -r BT_TIME _rest < /proc/uptime
}
read_group() {
 T=$(read_temp "$BATTT"); CP=$(read_temp "$TDIEF"); calc_body
 BS="$(read_temp "$Z_PA1") $(read_temp "$Z_CT") $(read_temp "$Z_PA2") $(read_temp "$Z_QT") $(read_temp "$Z_WT") $(read_temp "$Z_BT") $(read_temp "$Z_CU")"
}
read_ticks; START_SELF=$BT_SELF; START_CHILD=$BT_CHILD; START_TIME=$BT_TIME
j=0
while [ "$j" -lt "$N" ]; do
 case "$SECTION" in
  cpu) TJ_CPU=$(tj_cpu_max) ;;
  temps) read_group ;;
  tjmax) TJ_NOW=$(tj_max) ;;
  combined) read_group; TJ_NOW=$(tj_max); TJ_CPU=$(tj_cpu_max) ;;
  *) exit 2 ;;
 esac
 j=$((j+1))
done
read_ticks
printf '%s,%s,%s,%s,%s,%s,%s\n' "$VAR" "$SECTION" "$N" "$START_TIME" "$BT_TIME" "$((BT_SELF-START_SELF))" "$((BT_CHILD-START_CHILD))"
printf '%s|%s|%s|%s|%s|%s\n' "${T:-}" "${CP:-}" "${BODY:-}" "${TJ_NOW:-}" "${TJ_CPU:-}" "${BS:-}" > "${D%/fixture}/result-$VAR-$SECTION.txt"
