#!/system/bin/sh
# 把两份完整回放夹具同样改成“机身热、电池需限流、充电器投票更低”，各跑 5 轮后逐文件比较全部输出。
# 只改本目录下的夹具副本。
O=/data/local/tmp/eta/overhead2-20261020
heat() { # $1=夹具目录
  F=$1
  for z in "$F"/sys/class/thermal/thermal_zone*; do
    t=$(cat "$z/type" 2>/dev/null)
    case "$t" in pa_therm1|charger_therm|pa_therm2|quiet_therm|wifi_therm|battery|cpu_therm)
      tv=$(cat "$z/temp"); echo $((tv + 6000)) > "$z/temp" ;;
    esac
  done
  echo 445 > "$F/sys/class/power_supply/battery/temp"
  sed -i 's/adapter:\t\t\ten=1 v=20000/adapter:\t\t\ten=1 v=6000/' "$F/vote/status"
}
for v in baseline candidate; do heat "$O/full-$v"; /system/bin/sh "$O/full-$v.sh" 5 0 >/dev/null 2>"$O/hot-$v.err"; done
cd "$O"
( cd full-baseline && find sys vote dst data -type f | sort ) > hot-files.txt
fail=0; n=0
while IFS= read -r f; do
  n=$((n+1))
  case "$f" in data/state.txt) grep -v '^ts' "full-baseline/$f" > /tmp/hb; grep -v '^ts' "full-candidate/$f" > /tmp/hc; cmp -s /tmp/hb /tmp/hc || { echo "DIFF $f"; diff /tmp/hb /tmp/hc; fail=1; } ;;
    *) cmp -s "full-baseline/$f" "full-candidate/$f" || { echo "DIFF $f"; fail=1; } ;;
  esac
done < hot-files.txt
( cd full-candidate && find sys vote dst data -type f | sort ) | cmp -s - hot-files.txt || { echo "file set differs"; fail=1; }
echo "compared=$n fail=$fail stderr=$(cat hot-baseline.err hot-candidate.err | wc -c)"
grep -E '^(body|rt_desc|cdev0|cdev1|gpu_desc|gpu_cdev|ch_mode|ch_band|batt|ch_effective)=' full-candidate/data/state.txt
echo "force: $(cat full-candidate/vote/force_active) $(cat full-candidate/vote/force_val)"
