#!/system/bin/sh
# real_load_observe.sh OUT_DIR [MAX_S=3600] [PERIOD_US=500000]
# Read-only recorder for real app load. Writes nothing to sysfs.
# Stop early: touch OUT_DIR/STOP
OUT=$1; MAX=${2:-3600}; PER=${3:-500000}
[ -n "$OUT" ] || { echo usage; exit 2; }
[ -e "$OUT/fast.csv" ] && { echo "exists $OUT"; exit 1; }
mkdir -p "$OUT" || exit 1
T=/sys/class/thermal/thermal_message
B=/sys/class/power_supply/battery
U=/sys/class/power_supply/usb
K=/sys/class/kgsl/kgsl-3d0
P0=/sys/devices/system/cpu/cpufreq/policy0
P6=/sys/devices/system/cpu/cpufreq/policy6

C0=""; C1=""; G=""; N=""; HT0=""; HT1=""; GT=""; NT=""; QT=""; DT=""; CT=""
for z in /sys/class/thermal/thermal_zone*; do
  IFS= read -r t < "$z/type" || continue
  case "$t" in
    cpu-0-*|cpullc-0-*) C0="$C0 $z/temp";;
    cpu-1-*|cpullc-1-*) C1="$C1 $z/temp";;
    gpuss-*) G="$G $z/temp"; [ -z "$GT" ] && GT=$z/trip_point_2_temp;;
    nsphmx-*) N="$N $z/temp"; [ -z "$NT" ] && NT=$z/trip_point_2_temp;;
    cpu-hw-trip-0) HT0=$z/temp;;
    cpu-hw-trip-1) HT1=$z/temp;;
    quiet_therm) QT=$z/temp;;
    display_therm) DT=$z/temp;;
    cpu_therm) CT=$z/temp;;
  esac
done
CD_KGSL=""; CD_GPU=""; CD_HMX=""; CD_C0=""; CD_C1=""
for c in /sys/class/thermal/cooling_device*; do
  IFS= read -r t < "$c/type" || continue
  case "$t" in
    kgsl) CD_KGSL=$c/cur_state;; gpu) CD_GPU=$c/cur_state;; cdsp_sw_hmx) CD_HMX=$c/cur_state;;
    cpu-cluster0) CD_C0=$c/cur_state;; cpu-cluster1) CD_C1=$c/cur_state;;
  esac
done

snap() {
  {
    echo "== $1 $(date '+%F %T') up=$(cut -d' ' -f1 /proc/uptime)"
    echo "dynamic_tj=$(cat $T/dynamic_tj) sconfig=$(cat $T/sconfig)"
    echo "hwtrip=$(cat "$HT0")/$(cat "$HT1") gpu_trip2=$(cat "$GT") nsp_trip2=$(cat "$NT")"
    echo "p0=$(cat $P0/scaling_min_freq)/$(cat $P0/scaling_max_freq) p6=$(cat $P6/scaling_min_freq)/$(cat $P6/scaling_max_freq)"
    echo "gpu max_gpuclk=$(cat $K/max_gpuclk) thermal_pwrlevel=$(cat $K/thermal_pwrlevel)"
    echo "batt=$(cat $B/temp) cap=$(cat $B/capacity) status=$(cat $B/status) usb=$(cat $U/online)"
    echo "mi_thermald=$(pidof mi_thermald) scene=$(pidof scene-daemon) thermal_mode=$(cat /data/vendor/thermal/config/files.ini)"
    echo "scene_branch=$(grep -o 'CLOUD_PROFILE_BRANCH\">[a-z]*' /data_mirror/data_ce/null/0/com.omarea.vtools/shared_prefs/global.xml 2>/dev/null)"
  } >> "$OUT/snapshots.txt"
}
snap start
echo "periods_us=$PER max_s=$MAX c0=[$C0] c1=[$C1] gpu=[$G] nsp=[$N]" > "$OUT/meta.txt"
dmesg | tail -n 1 > "$OUT/dmesg_mark.txt"

echo "uptime,c0max,c1max,gpumax,nspmax,cpu_therm,quiet,display,batt,p0max,p6max,p0cur,p6cur,lmh0,lmh6,gpuclk,gpubusy,cd_c0,cd_c1,cd_kgsl,cd_gpu,cd_hmx,ibat,vbat,cap,usb" > "$OUT/fast.csv"

taskset 2 simpleperf stat -e cpu-cycles -a --per-core --interval 1000 --duration "$MAX" -o "$OUT/cycles.txt" >/dev/null 2>"$OUT/simpleperf.err" &
PP=$!

mx() { m=0; for p in $1; do read -r v < "$p"; [ "$v" -gt "$m" ] && m=$v; done; echo "$m"; }
LASTFG=""; LASTEV=""; i=0
end=$(( $(cut -d. -f1 /proc/uptime) + MAX ))
while :; do
  read -r u _ < /proc/uptime; s=${u%%.*}
  [ "$s" -ge "$end" ] && break
  [ -e "$OUT/STOP" ] && break
  c0=$(mx "$C0"); c1=$(mx "$C1"); g=$(mx "$G"); n=$(mx "$N")
  read -r ct < "$CT"; read -r qt < "$QT"; read -r dt < "$DT"; read -r bt < $B/temp
  read -r a < $P0/scaling_max_freq; read -r b < $P6/scaling_max_freq
  read -r e < $P0/scaling_cur_freq; read -r f < $P6/scaling_cur_freq
  read -r l0 < /sys/kernel/lmh_stats_0/dcvsh_freq_limit; read -r l6 < /sys/kernel/lmh_stats_6/dcvsh_freq_limit
  read -r gc < $K/gpuclk; read -r gb < $K/gpu_busy_percentage
  read -r k0 < "$CD_C0"; read -r k1 < "$CD_C1"; read -r kk < "$CD_KGSL"; read -r kg < "$CD_GPU"; read -r kh < "$CD_HMX"
  read -r ib < $B/current_now; read -r vb < $B/voltage_now; read -r cp < $B/capacity; read -r uo < $U/online
  echo "$u,$c0,$c1,$g,$n,$ct,$qt,$dt,$bt,$a,$b,$e,$f,$l0,$l6,$gc,${gb% %},$k0,$k1,$kk,$kg,$kh,$ib,$vb,$cp,$uo" >> "$OUT/fast.csv"
  if [ $((i % 10)) = 0 ]; then
    fg=$(dumpsys window 2>/dev/null | grep -m1 mCurrentFocus | sed 's/.* u0 //; s/[}/].*//')
    ev="dtj=$(cat $T/dynamic_tj) sc=$(cat $T/sconfig) hw=$(cat "$HT0")/$(cat "$HT1") gt=$(cat "$GT") mi=$(pidof mi_thermald) p6=$(cat $P6/scaling_min_freq)/$b gmax=$(cat $K/max_gpuclk)"
    [ "$fg" != "$LASTFG" ] && { echo "$u fg=$fg" >> "$OUT/events.log"; LASTFG=$fg; }
    [ "$ev" != "$LASTEV" ] && { echo "$u $ev" >> "$OUT/events.log"; LASTEV=$ev; }
    [ "$c0" -ge 105000 ] || [ "$c1" -ge 105000 ] || [ "$g" -ge 105000 ] || [ "$bt" -ge 450 ] && \
      echo "$u WARN c0=$c0 c1=$c1 gpu=$g nsp=$n batt=$bt" >> "$OUT/events.log"
  fi
  i=$((i+1))
  usleep "$PER"
done
kill $PP 2>/dev/null; wait $PP 2>/dev/null
snap end
dmesg | grep -E 'set dyntj|thermal|lmh' | tail -n 50 > "$OUT/dmesg_tail.txt"
echo "DONE rows=$(($(wc -l < "$OUT/fast.csv")-1))" >> "$OUT/meta.txt"
