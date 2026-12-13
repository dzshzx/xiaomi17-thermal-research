#!/system/bin/sh
# charge_only_observe.sh OUT_DIR [MAX_S=7200]
# 只读充电采样器（不施加负载），不写入任何 sysfs 或 votable。
# 每 1 秒采样（每 5 秒读一次 cp_master ADC：每次读取都会写入 MCA 环形日志）；每 10 秒记录所有 business-votable 的 effective 行与变化；环形日志由 charge_ring_observe.sh 采集。
# 提前停止：执行 touch OUT_DIR/STOP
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
find_votes() {
  VD=""
  for status in /dev/*/*/business-votable/curr_max/status; do
    if [ -r "$status" ]; then VD=${status%/curr_max/status}; break; fi
  done
}
find_votes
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
rd() { tr '\n' ' ' 2>/dev/null < "$1" | sed 's/ *$//'; }
mx() { m=0; for p in $1; do read -r v < "$p"; [ "$v" -gt "$m" ] && m=$v; done; echo "$m"; }
vot() { [ -n "$VD" ] || return 0; sed -n 's/.*effective=\([^ ]*\) type=[^ ]* v=\([0-9-]*\).*/\1:\2/p' 2>/dev/null < "$VD/$1/status"; }

{
  echo "start=$(date '+%F %T %z') up=$(cut -d' ' -f1 /proc/uptime) votable_dir=$VD"
  echo "zones battery=$ZB batt_therm=$ZBT charger=$ZCH quiet=$ZQ conn2=$ZC2 conn=$ZCONN"
  echo "thermal_mode=$(cat /data/vendor/thermal/config/files.ini) mi_thermald=$(pidof mi_thermald) dynamic_tj=$(cat $TM/dynamic_tj)"
  echo "modules=$(for p in /data/adb/modules/*; do [ -e "$p" ] || [ -L "$p" ] && printf '%s ' "${p##*/}"; done)"
  echo "wtr=$(rd $WTR)"
  for f in "$CP"/* "$QC"/* /sys/class/xm_power/typec/*; do [ -f "$f" ] && echo "$f=$(rd "$f" | cut -c1-200)"; done
} > "$OUT/static.txt" 2>&1

echo "wall,up,batt_01c,z_battery,z_batt_therm,z_charger,z_quiet,z_conn2,c1max,c0max,ibat_uA,vbat_uV,cap,status,usb_online,usb_type,usb_uA,usb_uV,cp_vbus,cp_ibus,cp_tdie,cp_vusb,qc_type,cp_cur_limit,eff_curr_max,eff_single,eff_multi,eff_buck_curr,eff_buck_in,eff_qc_dis,eff_qc_en,eff_suspend,eff_chg_en,tm_charger_temp,tm_board_charge,tm_temp_state,sconfig,screen_state,bl_brightness,wake,sc_board_temp,sc_scene,sc_smart_chg,sc_sic_mode,sc_night" > "$OUT/samples.csv"

RP=""
stop_ring() {
  [ -n "$RP" ] || return 0
  kill "$RP" 2>/dev/null
  wait "$RP" 2>/dev/null
  RP=""
}
trap stop_ring EXIT
trap 'exit 130' INT TERM HUP
sh /data/local/tmp/eta/charge_ring_observe.sh "$OUT" &
RP=$!
LASTV=""; i=0
end=$(( $(cut -d. -f1 /proc/uptime) + MAX ))
while :; do
  read -r u _ < /proc/uptime; s=${u%%.*}
  [ "$s" -ge "$end" ] && break
  [ -e "$OUT/STOP" ] && break
  if [ -z "$VD" ] || [ ! -r "$VD/curr_max/status" ]; then find_votes; LASTV=""; fi
  if [ $((i % 5)) = 0 ]; then cpv="$(rd $CP/vbus),$(rd $CP/ibus),$(rd $CP/tdie),$(rd $CP/vusb)"; wk=$(dumpsys power 2>/dev/null | sed -n "s/^ *mWakefulness=\([A-Za-z]*\).*/\1/p" | head -1); scv="$(rd $SC/board_temp),$(rd $SC/scene),$(rd $SC/smart_chg),$(rd $SC/smart_sic_mode),$(rd $SC/smart_night)"; fi
  echo "$(date '+%T'),$u,$(rd $B/temp),$(rd "$ZB"),$(rd "$ZBT"),$(rd "$ZCH"),$(rd "$ZQ"),$(rd "$ZC2"),$(mx "$C1"),$(mx "$C0"),$(rd $B/current_now),$(rd $B/voltage_now),$(rd $B/capacity),$(rd $B/status),$(rd $U/online),$(rd $U/usb_type | tr ' ' '|'),$(rd $U/current_now),$(rd $U/voltage_now),$cpv,$(rd $QC/quick_charge_type),$(rd $QC/current_limit),$(vot curr_max),$(vot single_chg_cur),$(vot multi_chg_cur),$(vot buck_charge_curr),$(vot buck_input),$(vot quick_chg_disable),$(vot quick_chg_en),$(vot input_suspend),$(vot chg_enable),$(rd $TM/charger_temp),$(rd $TM/board_sensor_charge_temp),$(rd $TM/temp_state),$(rd $TM/sconfig),$(rd $TM/screen_state),$(rd "$BL/brightness"),$wk,$scv" >> "$OUT/samples.csv"
  if [ $((i % 10)) = 0 ]; then
    if [ -n "$VD" ]; then
      v=""; for d in "$VD"/*; do v="$v${d##*/}=$(sed -n '/effective/s/.*effective=//p' 2>/dev/null < "$d/status");"; done
      if [ "$v" != "$LASTV" ]; then
        { echo "=== $(date '+%T') up=$u"; for d in "$VD"/*; do echo "-- ${d##*/}"; cat "$d/status" 2>/dev/null; done; } >> "$OUT/votables.log"
        LASTV=$v
      fi
    fi
    echo "$(date '+%T') up=$u batt=$(rd $B/temp) cap=$(rd $B/capacity) usb=$(rd $U/online)" > "$OUT/heartbeat.txt"
  fi
  i=$((i+1))
  sleep 1
done
stop_ring
{
  echo "end=$(date '+%F %T %z') up=$(cut -d' ' -f1 /proc/uptime) rows=$(($(wc -l < "$OUT/samples.csv")-1))"
  echo "thermal_mode=$(cat /data/vendor/thermal/config/files.ini) mi_thermald=$(pidof mi_thermald) dynamic_tj=$(cat $TM/dynamic_tj) wtr=$(rd $WTR)"
} >> "$OUT/static.txt"
dmesg | grep -iE 'charg|quick|cp_|batt_thermal|mca' | tail -n 200 > "$OUT/dmesg_tail.txt"
