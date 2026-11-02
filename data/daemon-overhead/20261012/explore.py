#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Isolated read-path experiment. Never sources run.sh or calls its startup/control loop."""
from pathlib import Path
import re,hashlib,json,argparse,shlex
P=argparse.ArgumentParser();P.add_argument('source',type=Path);P.add_argument('out',type=Path);a=P.parse_args()
s=a.source.read_text();a.out.mkdir(parents=True,exist_ok=True)
def fn(n):
 m=re.search(r'^'+n+r'\(\).*?^}\n',s,re.M|re.S);assert m,n;return m.group(0)
old=fn('read_temp')
new='''read_temp() {
  [ -n "$1" ] || return 1
  v=""
  {
    while IFS= read -r _rt_line || [ -n "$_rt_line" ]; do
      v="$v$_rt_line"
    done < "$1"
  } 2>/dev/null || return 1
  # Normal numeric sysfs values need no subprocess. Keep the original cleanup
  # semantics for exceptional whitespace/CR input, including multiline values.
  case "$v" in *[!0-9-]*) v=$(printf '%s' "$v" | tr -d ' \\r\\n') ;; esac
  case "$v" in ''|-|*[!0-9-]*|?*-*) return 1 ;; esac
  [ "$v" -lt -40000 ] && return 1
  [ "$v" -gt 200000 ] && return 1
  echo "$v"
}
'''
cpu=fn('tj_cpu_max');needle='    _ty=$(cat "${_p%/temp}/type" 2>/dev/null)\n';assert needle in cpu
fastcpu=cpu.replace(needle,'    _ty=""\n    { IFS= read -r _ty < "${_p%/temp}/type"; } 2>/dev/null || [ -n "$_ty" ] || continue\n')
# Preserve byte-for-byte type trimming semantics by testing inputs. Real type nodes are single-line.
for name,f in [('baseline',s),('builtin-type',s.replace(cpu,fastcpu)),('builtin-temp',s.replace(old,new)),('combined',s.replace(cpu,fastcpu).replace(old,new))]:
 (a.out/(name+'.run.sh')).write_text(f)
 funcs=fn('calc_body')+fn('tj_max')+(fastcpu if name in ('builtin-type','combined') else cpu)+(new if name in ('builtin-temp','combined') else old)
 (a.out/(name+'.funcs.sh')).write_text(funcs)
(a.out/'source-identity.json').write_text(json.dumps({'source':str(a.source),'sha256':hashlib.sha256(s.encode()).hexdigest(),'candidate_note':'Only two read-only functions changed; not integrated or deployed.'},indent=2))
harness='''#!/system/bin/sh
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
printf '%s,%s,%s,%s,%s,%s,%s\\n' "$VAR" "$SECTION" "$N" "$START_TIME" "$BT_TIME" "$((BT_SELF-START_SELF))" "$((BT_CHILD-START_CHILD))"
printf '%s|%s|%s|%s|%s|%s\\n' "${T:-}" "${CP:-}" "${BODY:-}" "${TJ_NOW:-}" "${TJ_CPU:-}" "${BS:-}" > "${D%/fixture}/result-$VAR-$SECTION.txt"
'''
(a.out/'bench.sh').write_text(harness)
# Android read-only snapshot of known sensor leaves; source functions never run here.
snapshot='''#!/system/bin/sh
O=$1; D="$O/fixture"; mkdir -p "$D"; : > "$D/env.sh"
put() { printf "%s='%s'\\n" "$1" "$2" >> "$D/env.sh"; }
TJ_ZONES=""
for z in /sys/class/thermal/thermal_zone*; do
 IFS= read -r ty < "$z/type" || continue
 case "$ty" in cpu-0-*|cpu-1-*|cpullc-*|gpuss-*|nsphmx-*|pa_therm1|charger_therm|pa_therm2|quiet_therm|wifi_therm|battery|cpu_therm) ;; *) continue;; esac
 dz="$D/${z##*/}"; mkdir -p "$dz"; printf '%s\\n' "$ty" > "$dz/type"; cat "$z/temp" > "$dz/temp"
 case "$ty" in cpu-0-*|cpu-1-*|cpullc-*|gpuss-*|nsphmx-*) TJ_ZONES="$TJ_ZONES $dz/temp";; esac
 case "$ty" in pa_therm1) put Z_PA1 "$dz/temp";; charger_therm) put Z_CT "$dz/temp";; pa_therm2) put Z_PA2 "$dz/temp";; quiet_therm) put Z_QT "$dz/temp";; wifi_therm) put Z_WT "$dz/temp";; battery) put Z_BT "$dz/temp";; cpu_therm) put Z_CU "$dz/temp";; esac
done
put TJ_ZONES "$TJ_ZONES"
cat /sys/class/power_supply/battery/temp > "$D/batt"; put BATTT "$D/batt"
cat /sys/class/xm_power/cp_master/tdie > "$D/tdie"; put TDIEF "$D/tdie"
printf 'fixture_ready\\n'
'''
(a.out/'snapshot.sh').write_text(snapshot)
print('GENERATED',a.out)
