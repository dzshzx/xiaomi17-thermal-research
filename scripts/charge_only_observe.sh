#!/system/bin/sh
# charge_only_observe.sh OUT_DIR [MAX_S=7200]
# Read-only charging recorder (no load). Writes nothing to sysfs or votables.
# 1 s samples (cp_master ADC every 5 s: each read logs into the MCA ring); every 10 s: all business-votable effective lines + changes; ring log via charge_ring_observe.sh.
# Stop early: touch OUT_DIR/STOP
OUT=$1; MAX=${2:-7200}
[ -n "$OUT" ] || { echo usage; exit 2; }
[ -e "$OUT/samples.csv" ] && { echo "exists $OUT"; exit 1; }
mkdir -p "$OUT" || exit 1
B=/sys/class/power_supply/battery
U=/sys/class/power_supply/usb
CP=/sys/class/xm_power/cp_master
QC=/sys/class/xm_power/charger/quick_charge
TM=/sys/class/thermal/thermal_message
# 第一个匹配到的路径；没有匹配时输出为空。
first_path() { if [ -e "$1" ]; then printf '%s\n' "$1"; fi; }
BL=$(first_path /sys/class/backlight/*)
SC=/sys/class/xm_power/charger/smart_charge
VD=$(first_path /dev/*/*/business-votable)
WTR=/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove

ZB=""; ZBT=""; ZCH=""; ZQ=""; ZC2=""; ZCONN=""; C1=""; C0=""
for z in /sys/class/thermal/thermal_zone*; do
  IFS= read -r t < "$z/type" || continue
  case "$t" in
    battery) ZB=$z/temp;; batt_therm) ZBT=$z/temp;; charger_therm) ZCH=$z/temp;;
    quiet_therm) ZQ=$z/temp;; conn_therm2) ZC2=$z/temp;; conn_therm) ZCONN=$z/temp;;
    cpu-1-*) C1="$C1 $z/temp";; cpu-0-*) C0="$C0 $z/temp";;
  esac
done
rd() { cat "$1" 2>/dev/null | tr '\n' ' ' | sed 's/ *$//'; }
mx() { m=0; for p in $1; do read -r v < "$p"; [ "$v" -gt "$m" ] && m=$v; done; echo "$m"; }
vot() { cat "$VD/$1/status" 2>/dev/null | sed -n 's/.*effective=\([^ ]*\) type=[^ ]* v=\([0-9-]*\).*/\1:\2/p'; }

{
  echo "start=$(date '+%F %T %z') up=$(cut -d' ' -f1 /proc/uptime) votable_dir=$VD"
  echo "zones battery=$ZB batt_therm=$ZBT charger=$ZCH quiet=$ZQ conn2=$ZC2 conn=$ZCONN"
  echo "thermal_mode=$(cat /data/vendor/thermal/config/files.ini) mi_thermald=$(pidof mi_thermald) dynamic_tj=$(cat $TM/dynamic_tj)"
  echo "modules=$(for p in /data/adb/modules/*; do [ -e "$p" ] || [ -L "$p" ] && printf '%s ' "${p##*/}"; done)"
  echo "wtr=$(rd $WTR)"
  for f in "$CP"/* "$QC"/* /sys/class/xm_power/typec/*; do [ -f "$f" ] && echo "$f=$(rd "$f" | cut -c1-200)"; done
} > "$OUT/static.txt" 2>&1

echo "wall,up,batt_01c,z_battery,z_batt_therm,z_charger,z_quiet,z_conn2,c1max,c0max,ibat_uA,vbat_uV,cap,status,usb_online,usb_type,usb_uA,usb_uV,cp_vbus,cp_ibus,cp_tdie,cp_vusb,qc_type,cp_cur_limit,eff_curr_max,eff_single,eff_multi,eff_buck_curr,eff_buck_in,eff_qc_dis,eff_qc_en,eff_suspend,eff_chg_en,tm_charger_temp,tm_board_charge,tm_temp_state,sconfig,screen_state,bl_brightness,wake,sc_board_temp,sc_scene,sc_smart_chg,sc_sic_mode,sc_night" > "$OUT/samples.csv"

sh /data/local/tmp/eta/charge_ring_observe.sh "$OUT" &
RP=$!
LASTV=""; i=0
end=$(( $(cut -d. -f1 /proc/uptime) + MAX ))
while :; do
  read -r u _ < /proc/uptime; s=${u%%.*}
  [ "$s" -ge "$end" ] && break
  [ -e "$OUT/STOP" ] && break
  if [ $((i % 5)) = 0 ]; then cpv="$(rd $CP/vbus),$(rd $CP/ibus),$(rd $CP/tdie),$(rd $CP/vusb)"; wk=$(dumpsys power 2>/dev/null | sed -n "s/^ *mWakefulness=\([A-Za-z]*\).*/\1/p" | head -1); scv="$(rd $SC/board_temp),$(rd $SC/scene),$(rd $SC/smart_chg),$(rd $SC/smart_sic_mode),$(rd $SC/smart_night)"; fi
  echo "$(date '+%T'),$u,$(rd $B/temp),$(rd "$ZB"),$(rd "$ZBT"),$(rd "$ZCH"),$(rd "$ZQ"),$(rd "$ZC2"),$(mx "$C1"),$(mx "$C0"),$(rd $B/current_now),$(rd $B/voltage_now),$(rd $B/capacity),$(rd $B/status),$(rd $U/online),$(rd $U/usb_type | tr ' ' '|'),$(rd $U/current_now),$(rd $U/voltage_now),$cpv,$(rd $QC/quick_charge_type),$(rd $QC/current_limit),$(vot curr_max),$(vot single_chg_cur),$(vot multi_chg_cur),$(vot buck_charge_curr),$(vot buck_input),$(vot quick_chg_disable),$(vot quick_chg_en),$(vot input_suspend),$(vot chg_enable),$(rd $TM/charger_temp),$(rd $TM/board_sensor_charge_temp),$(rd $TM/temp_state),$(rd $TM/sconfig),$(rd $TM/screen_state),$(rd "$BL/brightness"),$wk,$scv" >> "$OUT/samples.csv"
  if [ $((i % 10)) = 0 ]; then
    v=""; for d in "$VD"/*; do v="$v$(basename "$d")=$(cat "$d/status" 2>/dev/null | grep effective | sed 's/.*effective=//');"; done
    if [ "$v" != "$LASTV" ]; then
      { echo "=== $(date '+%T') up=$u"; for d in "$VD"/*; do echo "-- $(basename "$d")"; cat "$d/status" 2>/dev/null; done; } >> "$OUT/votables.log"
      LASTV=$v
    fi
    echo "$(date '+%T') up=$u batt=$(rd $B/temp) cap=$(rd $B/capacity) usb=$(rd $U/online)" > "$OUT/heartbeat.txt"
  fi
  i=$((i+1))
  sleep 1
done
kill $RP 2>/dev/null; wait $RP 2>/dev/null
{
  echo "end=$(date '+%F %T %z') up=$(cut -d' ' -f1 /proc/uptime) rows=$(($(wc -l < "$OUT/samples.csv")-1))"
  echo "thermal_mode=$(cat /data/vendor/thermal/config/files.ini) mi_thermald=$(pidof mi_thermald) dynamic_tj=$(cat $TM/dynamic_tj) wtr=$(rd $WTR)"
} >> "$OUT/static.txt"
dmesg | grep -iE 'charg|quick|cp_|batt_thermal|mca' | tail -n 200 > "$OUT/dmesg_tail.txt"
