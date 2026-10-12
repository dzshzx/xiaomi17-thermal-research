#!/system/bin/sh
O=$1; D="$O/fixture"; mkdir -p "$D"; : > "$D/env.sh"
put() { printf "%s='%s'\n" "$1" "$2" >> "$D/env.sh"; }
TJ_ZONES=""
for z in /sys/class/thermal/thermal_zone*; do
 IFS= read -r ty < "$z/type" || continue
 case "$ty" in cpu-0-*|cpu-1-*|cpullc-*|gpuss-*|nsphmx-*|pa_therm1|charger_therm|pa_therm2|quiet_therm|wifi_therm|battery|cpu_therm) ;; *) continue;; esac
 dz="$D/${z##*/}"; mkdir -p "$dz"; printf '%s\n' "$ty" > "$dz/type"; cat "$z/temp" > "$dz/temp"
 case "$ty" in cpu-0-*|cpu-1-*|cpullc-*|gpuss-*|nsphmx-*) TJ_ZONES="$TJ_ZONES $dz/temp";; esac
 case "$ty" in pa_therm1) put Z_PA1 "$dz/temp";; charger_therm) put Z_CT "$dz/temp";; pa_therm2) put Z_PA2 "$dz/temp";; quiet_therm) put Z_QT "$dz/temp";; wifi_therm) put Z_WT "$dz/temp";; battery) put Z_BT "$dz/temp";; cpu_therm) put Z_CU "$dz/temp";; esac
done
put TJ_ZONES "$TJ_ZONES"
cat /sys/class/power_supply/battery/temp > "$D/batt"; put BATTT "$D/batt"
cat /sys/class/xm_power/cp_master/tdie > "$D/tdie"; put TDIEF "$D/tdie"
printf 'fixture_ready\n'
