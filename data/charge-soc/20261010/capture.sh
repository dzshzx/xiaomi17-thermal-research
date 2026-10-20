#!/system/bin/sh
# Bounded read-only charge inspection; writes evidence only.
export PATH=/data/adb/ksu/bin:/system/bin:$PATH
OUT=/data/local/tmp/thermal_work/charge-soc-20261010-2030
mkdir -p "$OUT" || exit 1
[ ! -e "$OUT/start.txt" ] || exit 2
X=/sys/class/xm_power
B=/sys/class/power_supply/battery
Q=$X/charger/quick_charge
D=/proc/device-tree/soc/mca_strategy_quick_charge
M=/data/adb/xiaomi_charge_thermal
rd() { cat "$1" 2>/dev/null || printf NA; }
for r in /dev/*/*/business-votable; do [ -r "$r/curr_max/status" ] && V=$r && break; done
{ date -Ins; uname -a; cat /data/adb/modules/xiaomi17_charge_thermal/module.prop; sha256sum "$M/config.conf"; } > "$OUT/start.txt"
cp "$M/config.conf" "$OUT/config.start"
cp "$M/state.txt" "$OUT/state.start"
dmesg | grep -E 'mca_quick_charge|mca_strategy_fg|mca_smart_charge|soc_limit|mca_buckchg_jeita|mca_strategy_buckchg' > "$OUT/dmesg.start.log"
mkdir -p "$OUT/dt"
for f in "$D"/*; do [ -f "$f" ] && cp "$f" "$OUT/dt/"; done
printf 'time,soc,temp_dC,vbat_uV,ibat_uA,usb_online,usb_vbus_uV,usb_ibus_uA,cp_vbus_mV,cp_ibus_mA,cp_total_mA,cp_tdie_dC,qc_type,force_active,force_val,wired_ctrl\n' > "$OUT/samples.csv"
i=0
while [ "$i" -lt 25 ]; do
 printf '%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s\n' "$(date -Ins)" "$(rd "$B/capacity")" "$(rd "$B/temp")" "$(rd "$B/voltage_now")" "$(rd "$B/current_now")" "$(rd /sys/class/power_supply/usb/online)" "$(rd /sys/class/power_supply/usb/voltage_now)" "$(rd /sys/class/power_supply/usb/current_now)" "$(rd "$X/cp_master/vbus")" "$(rd "$X/cp_master/ibus")" "$(rd "$X/charger/chargerpump/ibus_total")" "$(rd "$X/cp_master/tdie")" "$(rd "$Q/quick_charge_type")" "$(rd "$V/curr_max/force_active")" "$(rd "$V/curr_max/force_val")" "$(rd "$X/charger/charger_thermal/wired_ctrl_limit")" >> "$OUT/samples.csv"
 if [ $((i%6)) -eq 0 ]; then
  { echo "=== $(date -Ins) sample=$i"; cat "$M/state.txt"; for n in curr_max term_volt term_curr smartchg_delta_fv smartchg_delta_ichg smartchg_set_fcc soc_limit quick_chg_disable chg_enable input_suspend buck_charge_curr buck_input div4_single div4_multi; do echo "== $n"; cat "$V/$n/status"; done; for n in soc_limit smart_fv smart_ichg smart_chg smart_night smart_batt batt_safe_lvl batt_safe_vlim; do printf '%s=' "$n"; rd "$X/charger/smart_charge/$n"; echo; done; } >> "$OUT/details.log" 2>&1
 fi
 i=$((i+1)); [ "$i" -lt 25 ] && sleep 5
done
dmesg | grep -E 'mca_quick_charge|mca_strategy_fg|mca_smart_charge|soc_limit|mca_buckchg_jeita|mca_strategy_buckchg' > "$OUT/dmesg.end.log"
cp "$M/state.txt" "$OUT/state.end"
sha256sum "$M/config.conf" > "$OUT/config.end.sha256"
date -Ins > "$OUT/end.txt"
find "$OUT" -type f ! -name SHA256SUMS -exec sha256sum {} \; > "$OUT/SHA256SUMS"
echo "$OUT"
