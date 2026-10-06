#!/system/bin/sh
# Read-only high-cadence view of MSM performance requests and effective CPU limits.
OUT=$1
[ -d "$OUT" ] || exit 2
P=/sys/devices/system/cpu/cpufreq
Q=/sys/kernel/msm_performance/parameters
rv() { RV=NA; [ -r "$1" ] && { IFS= read -r RV < "$1" 2>/dev/null || :; }; }
i=0
while :; do
 if [ $((i%3600)) -eq 0 ]; then
  seg=$(printf '%06d' $((i/3600)))
  F=$OUT/perf-requests-$seg.csv
  [ ! -e "$F" ] || exit 1
  echo 'sample,time,uptime_start,uptime_end,max_requests_pre,max_requests_post,min_requests,p0_max_pre,p6_max_pre,p0_min,p6_min,p0_max_post,p6_max_post,lmh0_pre,lmh6_pre,lmh0_post,lmh6_post' > "$F"
 fi
 t=$(date '+%Y-%m-%dT%H:%M:%S%z'); rv /proc/uptime; u=${RV%% *}
 rv "$Q/cpu_max_freq"; qp=$RV
 rv /sys/kernel/lmh_stats_0/dcvsh_freq_limit; l0=$RV; rv /sys/kernel/lmh_stats_6/dcvsh_freq_limit; l6=$RV
 rv "$P/policy0/scaling_max_freq"; p0=$RV; rv "$P/policy6/scaling_max_freq"; p6=$RV
 rv "$P/policy0/scaling_min_freq"; n0=$RV; rv "$P/policy6/scaling_min_freq"; n6=$RV
 rv "$Q/cpu_min_freq"; qn=$RV; rv "$Q/cpu_max_freq"; qb=$RV
 rv "$P/policy0/scaling_max_freq"; p0b=$RV; rv "$P/policy6/scaling_max_freq"; p6b=$RV
 rv /sys/kernel/lmh_stats_0/dcvsh_freq_limit; l0b=$RV; rv /sys/kernel/lmh_stats_6/dcvsh_freq_limit; l6b=$RV
 rv /proc/uptime; ub=${RV%% *}
 echo "$i,$t,$u,$ub,$qp,$qb,$qn,$p0,$p6,$n0,$n6,$p0b,$p6b,$l0,$l6,$l0b,$l6b" >> "$F"
 i=$((i+1)); sleep 1
done
