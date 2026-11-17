#!/system/bin/sh
# expA_guardian.sh — 实验 A 守护脚本 v0.5 (2026-10-04)
# v0.5: 新增 --tdie-max（CP die 自动红线，默认 650=65.0°C；0=关闭）
# v0.4: 起始温度检查移到开跑时刻（旧版在置位时刻检查，会被基线升温误触发）
# v0.3: 插拔/温控档(wired_ctrl_limit)变化时立即抓 votable 快照（因果追踪）
# v0.2: CSV 增加 wake 列（屏幕唤醒状态）
# 用法：
#   sh expA_guardian_v05.sh                          # 演练/基线：只采样，绝不写开关
#   sh expA_guardian_v05.sh --go --arm-delay 300     # 正式：基线 300s 后置 1（需 usb 已接入）
#   sh expA_guardian_v05.sh --go --arm-file /path    # 正式：触发文件出现即置 1
#   可选： --max-min 15 --interval 2 --snap 120 --tdie-max 650
# 红线：电池>=45.0°C / conn_therm>=48.0°C / cp tdie>=--tdie-max → 立即写 0。
# 输出：/data/local/tmp/thermal_work/expA/expA_<ts>.csv|.log|votable_<ts>/
W=/data/local/tmp/thermal_work
OUT=$W/expA
mkdir -p "$OUT"

NODE=/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
BATT_T=/sys/class/power_supply/battery/temp
CP_TDIE=/sys/class/xm_power/cp_master/tdie
CONN=""
for z in /sys/class/thermal/thermal_zone*/; do
  [ "$(cat "$z/type" 2>/dev/null)" = "conn_therm" ] && CONN="$z/temp"
done

GO=0; ARM_DELAY=300; ARM_FILE=""; MAX_MIN=15; INT=2; SNAP=120; TDIE_MAX=650
while [ $# -gt 0 ]; do
  case "$1" in
    --go) GO=1 ;;
    --arm-delay) ARM_DELAY=$2; shift ;;
    --arm-file) ARM_FILE=$2; shift ;;
    --max-min) MAX_MIN=$2; shift ;;
    --interval) INT=$2; shift ;;
    --snap) SNAP=$2; shift ;;
    --tdie-max) TDIE_MAX=$2; shift ;;
  esac
  shift
done

TS=$(date +%Y%m%d_%H%M%S)
CSV="$OUT/expA_${TS}.csv"
LOG="$OUT/expA_${TS}.log"
VDIR="$OUT/votable_${TS}"
mkdir -p "$VDIR"

log() { m="$(date '+%F %T') $*"; echo "$m" >> "$LOG"; echo "$m"; }
rd() { cat "$1" 2>/dev/null | tr -d ' \r\n'; }
num() { case "$1" in ''|*[!0-9]*) return 1;; *) return 0;; esac; }

write_node() {
  echo "$1" > "$NODE" 2>/dev/null
  sleep 1
  [ "$(rd "$NODE")" = "$1" ]
}

RESTORED=0
# shellcheck disable=SC2329 # cleanup 只由下面的 trap 调用；脚本末尾有 exit 时 shellcheck 误判为从未调用
cleanup() {
  log "cleanup: signal -> restore"
  if [ "$GO" = 1 ] && [ "$RESTORED" = 0 ]; then
    if write_node 0; then RESTORED=1; log "cleanup ok: node=$(rd "$NODE")"; else log "cleanup FAILED: node=$(rd "$NODE")"; fi
  fi
}
trap 'cleanup; exit 4' INT TERM HUP

snap() {
  tag=$1
  d="$VDIR/$tag"; mkdir -p "$d"
  cp "$NODE" "$d/node" 2>/dev/null
  for x in wired_ctrl_limit wired_chg_curr wired_chg_curr2; do cp /sys/class/xm_power/charger/charger_thermal/$x "$d/$x" 2>/dev/null; done
  cp /sys/class/xm_power/charger/charge_interface/ichg_limit "$d/ichg_limit" 2>/dev/null
  cp /sys/class/xm_power/charger/charge_interface/iin_limit "$d/iin_limit" 2>/dev/null
  printf 'strategy_pbb=' > "$d/pbb.txt"
  cat /sys/class/xm_power/charger/strategy_pbb/pbb_normal_info >> "$d/pbb.txt" 2>&1
  for p in /dev/yaguhr_y/xiflchiu/business-votable/*/; do
    n=${p%/}; n=${n##*/}
    { echo "force_active=$(rd "$p/force_active")"; echo "force_val=$(rd "$p/force_val")"; cat "$p/status" 2>/dev/null; } > "$d/$n.txt" 2>/dev/null
  done
  log "snapshot: $tag ($(find "$d" -mindepth 1 -maxdepth 1 2>/dev/null | wc -l) files) -> $d"
}

log "=== expA_guardian v0.5 start (GO=$GO delay=${ARM_DELAY}s max=${MAX_MIN}min int=${INT}s snap=${SNAP}s tdie_max=${TDIE_MAX}) ==="
log "node=$(rd $NODE) batt=$(rd $BATT_T) usb=$(rd /sys/class/power_supply/usb/online) cap=$(rd /sys/class/power_supply/battery/capacity)"
[ -n "$CONN" ] || log "WARN: conn_therm zone 未找到，接口红线停用"
T0=$(rd $BATT_T)
if [ "$GO" = 1 ] && num "$T0" && [ "$T0" -gt 350 ]; then
  log "ABORT: 起始温度 $T0 > 34.0C；未写入任何开关，退出"
  exit 2
fi

echo 'epoch,batt_t,cap,status,usb,wake,vbus_uv,ibus_ua,ibatt_ua,cp_tdie,conn_mC,ctrl_limit,node' > "$CSV"

S=$(date +%s)
lastU=""; lastCL=""
armed=0; armT=0; endT=0; STATE=RUN; maxb=0
i=0
while :; do
  T=$(date +%s); e=$((T-S)); i=$((i+1))
  B=$(rd $BATT_T); C=$(rd /sys/class/power_supply/battery/capacity); ST=$(rd /sys/class/power_supply/battery/status)
  U=$(rd /sys/class/power_supply/usb/online); VB=$(rd /sys/class/power_supply/usb/voltage_now); IB=$(rd /sys/class/power_supply/usb/current_now)
  IBC=$(rd /sys/class/power_supply/battery/current_now); CP=$(rd $CP_TDIE)
  WK=$(dumpsys power 2>/dev/null | grep -m1 -oE 'mWakefulness=[A-Za-z]+' | cut -d= -f2); [ -z "$WK" ] && WK="?"
  CN=""; [ -n "$CONN" ] && CN=$(rd "$CONN")
  CL=$(rd /sys/class/xm_power/charger/charger_thermal/wired_ctrl_limit)
  N=$(rd $NODE)
  echo "$T,$B,$C,$ST,$U,$WK,$VB,$IB,$IBC,$CP,$CN,$CL,$N" >> "$CSV"

  [ "$U" != "$lastU" ] && { snap "usb_${U}"; lastU=$U; }
  [ "$CL" != "$lastCL" ] && { snap "ctrl_${CL}"; lastCL=$CL; }

  num "$B" && [ "$B" -gt "$maxb" ] && maxb=$B

  [ $((i % 5)) -eq 1 ] && echo "[guard] t=+${e}s temp=${B} node=${N} usb=${U} wake=${WK} cap=${C} tdie=${CP}"

  if [ "$SNAP" -gt 0 ] 2>/dev/null; then
    [ $((i % SNAP)) -eq 1 ] && [ "$i" -gt 1 ] && snap "t${e}"
  fi

  # 红线（电池 / 接口 / CP die）
  if [ "$STATE" = "RUN" ]; then
    tripped=""
    if num "$B" && [ "$B" -ge 450 ]; then tripped="batt>=450 ($B)"; fi
    if [ -z "$tripped" ] && num "$CN" && [ "$CN" -ge 48000 ]; then tripped="conn>=48000 ($CN)"; fi
    if [ -z "$tripped" ] && [ "$TDIE_MAX" -gt 0 ] && num "$CP" && [ "$CP" -ge "$TDIE_MAX" ]; then tripped="cp_tdie>=${TDIE_MAX} ($CP)"; fi
    if [ -n "$tripped" ]; then
      if [ "$GO" = 1 ]; then
        log "### REDLINE TRIP: $tripped -> write node=0"
        write_node 0
        log "restore: node=$(rd $NODE)"
        RESTORED=1
        snap trip
        STATE=DONE_TRIP; endT=$T
      else
        [ $((i % 5)) -eq 1 ] && log "redline observed (dry): $tripped"
      fi
    fi
  fi

  # 置位（仅 --go）
  if [ "$STATE" = "RUN" ] && [ "$GO" = 1 ] && [ "$armed" = 0 ]; then
    doit=""
    if [ -n "$ARM_FILE" ] && [ -f "$ARM_FILE" ]; then doit="file:$ARM_FILE"; fi
    if [ -z "$doit" ] && [ "$ARM_DELAY" -ge 0 ] && [ "$e" -ge "$ARM_DELAY" ] && [ "$U" = 1 ]; then doit="delay:${ARM_DELAY}s"; fi
    if [ -n "$doit" ]; then
      if [ "$(rd $NODE)" = "1" ]; then
        log "ABORT: node 已是 1（异常），不动"; STATE=DONE_ABORT; endT=$T
      else
        snap pre-arm
        if write_node 1; then
          armed=1; armT=$T
          log "### ARMED (${doit}): node=$(rd $NODE); batt=${B} cap=${C} usb=${U}"
        else
          log "ARM FAILED: 写 1 后读回失败; 实验取消"; STATE=DONE_ABORT; endT=$T
        fi
      fi
    elif [ "$ARM_DELAY" -ge 0 ] && [ "$e" -ge "$ARM_DELAY" ] && [ "$U" != 1 ] && [ $((i % 5)) -eq 1 ]; then
      echo "[guard] waiting usb for arm... (t=+${e}s)"
    fi
  fi

  if [ "$STATE" = "RUN" ] && [ "$armed" = 1 ] && [ $((T - armT)) -ge $((MAX_MIN * 60)) ]; then
    log "max duration ($MAX_MIN min since arm) -> write node=0"
    write_node 0; RESTORED=1
    log "restore: node=$(rd $NODE)"
    snap end
    STATE=DONE_OK; endT=$T
  fi

  if [ "$STATE" != "RUN" ] && [ $((T - endT)) -ge 30 ]; then break; fi
  sleep "$INT"
done

if [ "$GO" = 1 ] && [ "$(rd $NODE)" = "1" ]; then
  write_node 0 && log "final restore: node -> 0"
fi
log "=== end: state=$STATE restored=$RESTORED node=$(rd $NODE) maxbatt=$maxb ==="
exit 0
