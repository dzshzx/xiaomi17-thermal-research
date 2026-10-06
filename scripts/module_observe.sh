#!/system/bin/sh
# Continuous read-only module, SCMI-limit and charging-path observation.
# Writes only its new evidence directory. No load, trace controls or sysfs writes.
export PATH=/data/adb/ksu/bin:/system/bin:$PATH
OUT=$1
[ -n "$OUT" ] || exit 2
mkdir -p "$OUT" || exit 1
[ ! -e "$OUT/start.txt" ] || { echo 'Refusing an existing evidence directory'; exit 1; }
S=/data/adb/xiaomi_charge_thermal/state.txt
M=/data/adb/modules/xiaomi17_charge_thermal
C=/data/adb/xiaomi_charge_thermal/config.conf
P=/sys/devices/system/cpu/cpufreq
X=/sys/class/xm_power
TM=/sys/class/thermal/thermal_message
rv() { RV=NA; if [ -r "$1" ]; then IFS= read -r RV < "$1" 2>/dev/null || :; fi; }
now() { date '+%Y-%m-%dT%H:%M:%S%z'; }
{
 echo "start=$(now) pid=$$ interval_sleep_s=2 detail_every_samples=5";
 echo 'Mode: read-only controls; sequential sample windows; continues until stopped/reboot.';
 cat /proc/sys/kernel/random/boot_id; uname -a; cat "$M/module.prop";
 sha256sum "$M"/run.sh "$M"/ctl.sh "$C";
} > "$OUT/start.txt"
cp "$C" "$OUT/config.start"
cp /data/adb/xiaomi_charge_thermal/engine.log "$OUT/engine.start.log"
: > "$OUT/sensors.tsv"
for z in /sys/class/thermal/thermal_zone*; do
 rv "$z/type"; typ=$RV
 case "$typ" in cpu-0-*|cpullc-0-*) group=c0;; cpu-1-*|cpullc-1-*) group=c1;; qmx-0-*) group=qmx0;; qmx-1-*) group=qmx1;; gpuss-*) group=gpu;; cpu_therm) group=cpu_therm;; cpu-hw-trip-*) group=threshold;; *) continue;; esac
 printf '%s\t%s\t%s\n' "$group" "$typ" "$z/temp" >> "$OUT/sensors.tsv"
done
: > "$OUT/cdevs.tsv"
D0=NA; D6=NA; F0=NA; F6=NA; DG=NA; KG=NA
for d in /sys/class/thermal/cooling_device*; do
 rv "$d/type"; typ=$RV
 case "$typ" in cpu-cluster0) D0=$d;; cpu-cluster1) D6=$d;; cpufreq-cpu0) F0=$d;; cpufreq-cpu6) F6=$d;; gpu) DG=$d;; kgsl) KG=$d;; *) continue;; esac
 printf '%s\t%s\n' "$typ" "$d" >> "$OUT/cdevs.tsv"
done
: > "$OUT/power.tsv"
for q in /sys/class/powercap/qpt:*; do
 [ -r "$q/power_uw" ] || continue
 rv "$q/name"; printf '%s\t%s\n' "$RV" "$q/power_uw" >> "$OUT/power.tsv"
done
votes='curr_max buck_charge_curr buck_input quick_chg_disable quick_chg_en input_suspend chg_enable input_voltage div1_single div1_multi div2_single div2_multi div4_single div4_multi smartchg_delta_ichg smartchg_set_fcc soc_limit'
VROOT=NA
for root in /dev/*/*/business-votable; do [ -r "$root/curr_max/status" ] && VROOT=$root && break; done
printf 'vote_root=%s\n' "$VROOT" >> "$OUT/start.txt"
header='sample,time,uptime_start,uptime_end,state_ts,mode,rt_active,rt_desc,gpu_active,ch_mode,trip_src,trip_reason,body_dC,battery_dC,battery_current_uA,battery_voltage_uV,battery_capacity_pct,usb_online,usb_current_uA,usb_voltage_uV,p0_min_khz,p0_max_khz,p0_cur_khz,p6_min_khz,p6_max_khz,p6_cur_khz,lmh0_pre_khz,lmh6_pre_khz,lmh0_post_khz,lmh6_post_khz,cpu_cluster0_state,cpu_cluster1_state,cpufreq0_state,cpufreq6_state,gpu_state,kgsl_state,gpu_max_hz,gpu_cur_hz,boost,cpu_nolimit_temp,sconfig,dynamic_tj_mC,wtr,wired_ctrl_limit,force_active,force_val,cp_die_dC,cp_ibus_mA,cp_vbus_mV,cp_ibus_total_mA,cp_chip_ok,quickchg_current_ratio,quickchg_type,common_quickchg_type,real_type,common_handle_state,common_stop_handle_charge,charge_suspend_status,tj0_max_mC,tj1_max_mC,qmx0_max_mC,qmx1_max_mC,gpu_hotspot_mC,cpu_therm_mC,detail,cpu_below_target'
cpulog_prev=NA; detail_stamp=NA; tj0=NA; tj1=NA; q0=NA; q1=NA; gt=NA; ct=NA
oldconf=NA; i=0
trap 'echo "exit=$(now) sample=$i" >> "$OUT/start.txt"' EXIT
trap 'exit 0' TERM INT HUP
while :; do
 if [ $((i%1800)) -eq 0 ]; then
  seg=$(printf '%06d' $((i/1800)))
  CSV=$OUT/samples-$seg.csv; RAW=$OUT/details-$seg.log; TEMP=$OUT/temperatures-$seg.tsv
  [ ! -e "$CSV" ] || exit 1
  echo "$header" > "$CSV"
 fi
 timestamp=$(now); rv /proc/uptime; begin=${RV%% *}
 rv /sys/kernel/lmh_stats_0/dcvsh_freq_limit; l0=$RV
 rv /sys/kernel/lmh_stats_6/dcvsh_freq_limit; l6=$RV
 state_ts=NA; mode=NA; rt=NA; rtd=NA; ga=NA; cm=NA; tsrc=NA; trip=NA; body=NA
 while IFS='=' read -r k v; do
  case "$k" in ts) state_ts=$v;; mode) mode=$v;; rt_active) rt=$v;; rt_desc) rtd=$v;; gpu_active) ga=$v;; ch_mode) cm=$v;; trip_src) tsrc=$v;; trip) trip=$v;; body) body=$v;; esac
 done < "$S"
 rv "$P/policy0/scaling_min_freq"; p0lo=$RV; rv "$P/policy0/scaling_max_freq"; p0hi=$RV; rv "$P/policy0/scaling_cur_freq"; p0cur=$RV
 rv "$P/policy6/scaling_min_freq"; p6lo=$RV; rv "$P/policy6/scaling_max_freq"; p6hi=$RV; rv "$P/policy6/scaling_cur_freq"; p6cur=$RV
 rv "$D0/cur_state"; d0=$RV; rv "$D6/cur_state"; d6=$RV; rv "$F0/cur_state"; f0=$RV; rv "$F6/cur_state"; f6=$RV
 rv "$DG/cur_state"; dg=$RV; rv "$KG/cur_state"; kg=$RV
 rv /sys/class/kgsl/kgsl-3d0/max_gpuclk; gm=$RV; rv /sys/class/kgsl/kgsl-3d0/gpuclk; gc=$RV
 rv "$P/boost"; boost=$RV; rv "$TM/cpu_nolimit_temp"; nl=$RV; rv "$TM/sconfig"; sc=$RV; rv "$TM/dynamic_tj"; dt=$RV
 rv /sys/class/power_supply/battery/temp; bt=$RV; rv /sys/class/power_supply/battery/current_now; bc=$RV
 rv /sys/class/power_supply/battery/voltage_now; bv=$RV; rv /sys/class/power_supply/battery/capacity; soc=$RV
 rv /sys/class/power_supply/usb/online; usb=$RV; rv /sys/class/power_supply/usb/current_now; ui=$RV; rv /sys/class/power_supply/usb/voltage_now; uv=$RV
 rv "$X/charger/charger_thermal/wired_thermal_remove"; wtr=$RV; rv "$X/charger/charger_thermal/wired_ctrl_limit"; wt=$RV
 rv "$VROOT/curr_max/force_active"; fa=$RV; rv "$VROOT/curr_max/force_val"; fv=$RV
 rv "$X/cp_master/tdie"; die=$RV; rv "$X/cp_master/ibus"; ci=$RV; rv "$X/cp_master/vbus"; cv=$RV; rv "$X/cp_master/chip_ok"; ok=$RV
 rv "$X/charger/chargerpump/ibus_total"; cit=$RV
 rv "$X/charger/quick_charge/current_ration"; ratio=$RV; rv "$X/charger/quick_charge/quick_charge_type"; qt=$RV
 rv "$X/charger/charger_common/quick_charge_type"; cqt=$RV; rv "$X/charger/charger_common/real_type"; real=$RV
 rv "$X/charger/charger_common/handle_state"; hs=$RV; rv "$X/charger/charger_common/stop_handle_charge"; stop=$RV
 rv "$X/charger/charge_interface/suspend_status"; sus=$RV
 bad=0
 if [ "$rt" = 1 ] && [ "$mode" = ARMED ]; then
  case "$rtd" in p0:*' p6:'*) target0=${rtd#p0:}; target0=${target0%% *}; target6=${rtd##*p6:}; target6=${target6%% *}
   case "$target0:$target6:$p0hi:$p6hi" in *[!0-9:]*) :;; *) { [ "$p0hi" -lt "$target0" ] || [ "$p6hi" -lt "$target6" ]; } && bad=1;; esac;; esac
 fi
 detail=0
 if [ $((i%5)) -eq 0 ] || [ "$bad" != "$cpulog_prev" ]; then
  detail=1; tj0=-999999; tj1=-999999; q0=-999999; q1=-999999; gt=-999999; ct=NA
  while read -r group name path; do
   rv "$path"; v=$RV; printf '%s\t%s\t%s\t%s\n' "$i" "$begin" "$name" "$v" >> "$TEMP"
   case "$v" in ''|*[!0-9-]*) continue;; esac
   case "$group" in c0) [ "$v" -gt "$tj0" ] && tj0=$v;; c1) [ "$v" -gt "$tj1" ] && tj1=$v;; qmx0) [ "$v" -gt "$q0" ] && q0=$v;; qmx1) [ "$v" -gt "$q1" ] && q1=$v;; gpu) [ "$v" -gt "$gt" ] && gt=$v;; cpu_therm) ct=$v;; esac
  done < "$OUT/sensors.tsv"
  {
   echo "=== sample=$i time=$timestamp uptime=$begin ==="
   cat "$S"
   for name in $votes; do
    [ -r "$VROOT/$name/status" ] || continue
    echo "--- vote=$name ---"; cat "$VROOT/$name/status"
    rv "$VROOT/$name/force_active"; printf 'force_active=%s\n' "$RV"
    rv "$VROOT/$name/force_val"; printf 'force_val=%s\n' "$RV"
   done
   for f in "$X/charger/charge_interface/charge_enable" "$X/charger/charge_interface/ichg_limit" "$X/charger/charge_interface/iin_limit" "$X/charger/charge_interface/input_suspend" "$X/charger/quick_charge/current_limit" "$X/charger/quick_charge/cp_path_enable" "$X/charger/chargerpump/cp_mode"; do printf '%s=' "$f"; cat "$f" 2>/dev/null; echo; done
   while read -r name path; do rv "$path"; echo "power:$name=$RV"; done < "$OUT/power.tsv"
   echo "--- engine ---"; tail -5 /data/adb/xiaomi_charge_thermal/engine.log
   echo "=== end_sample=$i ==="
  } >> "$RAW" 2>&1
 fi
 cpulog_prev=$bad
 if [ $((i%30)) -eq 0 ]; then
  conf=$(stat -c '%Y:%s' "$C" 2>/dev/null)
  if [ "$conf" != "$oldconf" ]; then cp "$C" "$OUT/config.sample-$i"; oldconf=$conf; fi
  rv /data/adb/xiaomi_charge_thermal/engine.pid; ep=$RV
  if kill -0 "$ep" 2>/dev/null; then alive=1; else alive=0; fi
  printf '%s sample=%s daemon_alive=%s detail=%s out=%s\n' "$timestamp" "$i" "$alive" "$detail" "$OUT" > "$OUT/heartbeat.txt.tmp"
  mv "$OUT/heartbeat.txt.tmp" "$OUT/heartbeat.txt"
 fi
 rv /sys/kernel/lmh_stats_0/dcvsh_freq_limit; l0b=$RV; rv /sys/kernel/lmh_stats_6/dcvsh_freq_limit; l6b=$RV
 rv /proc/uptime; end=${RV%% *}
 echo "$i,$timestamp,$begin,$end,$state_ts,$mode,$rt,$rtd,$ga,$cm,$tsrc,$trip,$body,$bt,$bc,$bv,$soc,$usb,$ui,$uv,$p0lo,$p0hi,$p0cur,$p6lo,$p6hi,$p6cur,$l0,$l6,$l0b,$l6b,$d0,$d6,$f0,$f6,$dg,$kg,$gm,$gc,$boost,$nl,$sc,$dt,$wtr,$wt,$fa,$fv,$die,$ci,$cv,$cit,$ok,$ratio,$qt,$cqt,$real,$hs,$stop,$sus,$tj0,$tj1,$q0,$q1,$gt,$ct,$detail,$bad" >> "$CSV"
 i=$((i+1)); sleep 2
done
