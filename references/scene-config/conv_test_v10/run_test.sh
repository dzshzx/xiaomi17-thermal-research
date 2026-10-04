#!/system/bin/sh
# xiaomi17_charge_thermal — 守护进程 v1.0.0
# 作用：开机置位 wired_thermal_remove=1；双保险丝（电池 48.0°C / CP die 85.0°C）自动还原。
# 详细说明见模块 README.md；项目档案 /data/local/tmp/thermal_work/。
export PATH="/data/adb/ksu/bin:/data/adb/magisk:/system/bin:$PATH"

SELFDIR=$(dirname "$0")
DATA=/data/local/tmp/thermal_work/conv_test_v10/data
CONF="$DATA/config.conf"
LOG="$DATA/engine.log"
PIDF="$DATA/engine.pid"
NODE=/data/local/tmp/thermal_work/conv_test_v10/node
BATT=/data/local/tmp/thermal_work/conv_test_v10/batt
TDIE=/data/local/tmp/thermal_work/conv_test_v10/die

mkdir -p "$DATA" 2>/dev/null
echo $$ > "$PIDF" 2>/dev/null

# —— 默认配置 ——
ENABLE=1
FUSE_TEMP=480        # 电池保险丝 0.1°C；480 = 48.0°C
TDIE_FUSE=850        # CP die 保险丝 0.1°C；850 = 85.0°C
TDIE_REARM=750       # die 降温重武装阈值 0.1°C；750 = 75.0°C
REARM_ENABLE=1
REARM_TEMP=430       # 电池重武装阈值 0.1°C；430 = 43.0°C
REARM_HOLD=120       # 秒
REASSERT=1

if [ ! -f "$CONF" ]; then
  cat > "$CONF" <<'EOF'
# xiaomi17_charge_thermal 配置（修改后重启生效；温度单位 0.1°C）
ENABLE=1
FUSE_TEMP=480
TDIE_FUSE=850
TDIE_REARM=750
REARM_ENABLE=1
REARM_TEMP=430
REARM_HOLD=120
REASSERT=1
EOF
fi

# —— 解析配置（容忍行尾注释）——
while IFS= read -r line; do
  case "$line" in ''|'#'*) continue;; esac
  case "$line" in *=*) ;; *) continue;; esac
  k=${line%%=*}; v=${line#*=}
  v=${v%%#*}
  k=$(echo "$k"); v=$(echo "$v")
  case "$k" in
    ENABLE)       ENABLE=$v ;;
    FUSE_TEMP)    FUSE_TEMP=$v ;;
    TDIE_FUSE)    TDIE_FUSE=$v ;;
    TDIE_REARM)   TDIE_REARM=$v ;;
    REARM_ENABLE) REARM_ENABLE=$v ;;
    REARM_TEMP)   REARM_TEMP=$v ;;
    REARM_HOLD)   REARM_HOLD=$v ;;
    REASSERT)     REASSERT=$v ;;
  esac
done < "$CONF"

# 数值兜底
case "$ENABLE" in 0|1) ;; *) ENABLE=1 ;; esac
case "$FUSE_TEMP" in ''|*[!0-9]*) FUSE_TEMP=480 ;; esac
case "$TDIE_FUSE" in ''|*[!0-9]*) TDIE_FUSE=850 ;; esac
case "$TDIE_REARM" in ''|*[!0-9]*) TDIE_REARM=750 ;; esac
case "$REARM_ENABLE" in 0|1) ;; *) REARM_ENABLE=1 ;; esac
case "$REARM_TEMP" in ''|*[!0-9]*) REARM_TEMP=430 ;; esac
case "$REARM_HOLD" in ''|*[!0-9]*) REARM_HOLD=120 ;; esac
case "$REASSERT" in 0|1) ;; *) REASSERT=1 ;; esac

log() { echo "$(date '+%Y-%m-%d %H:%M:%S') [run] $*" >> "$LOG" 2>/dev/null; }

log_rotate() {
  sz=$(wc -c < "$LOG" 2>/dev/null | tr -d ' ')
  [ -n "$sz" ] && [ "$sz" -gt 131072 ] && tail -n 400 "$LOG" > "$LOG.tmp" 2>/dev/null && mv "$LOG.tmp" "$LOG" 2>/dev/null
}

write_node() { # $1 = 0|1；写后回读校验，重试 3 次
  v=$1; i=0
  while [ $i -lt 3 ]; do
    echo "$v" > "$NODE" 2>/dev/null
    [ "$(cat "$NODE" 2>/dev/null | tr -d ' \r\n')" = "$v" ] && return 0
    i=$((i+1)); sleep 1
  done
  return 1
}

module_alive() { [ -f "$SELFDIR/module.prop" ]; }

# —— 等待节点出现（最多 180s）——
i=0
while [ ! -e "$NODE" ] && [ $i -lt 90 ]; do sleep 2; i=$((i+1)); done
if [ ! -e "$NODE" ]; then
  log "FATAL: $NODE 不存在，模块未生效，退出"
  exit 1
fi

log "start: ENABLE=$ENABLE FUSE=$FUSE_TEMP TDIE=$TDIE_FUSE/$TDIE_REARM REARM=$REARM_ENABLE/$REARM_TEMP/${REARM_HOLD}s REASSERT=$REASSERT"

state=IDLE
if [ "$ENABLE" = 1 ]; then
  if write_node 1; then state=ARMED; log "armed: node=1"
  else state=ARMED; log "arm failed at boot; will retry (reassert)"; fi
else
  log "disabled by config; node untouched"
fi

hold=0; last_reassert=0; miss=0

while :; do
  sleep 5
  log_rotate

  if ! module_alive; then
    miss=$((miss+1))
    if [ $miss -ge 3 ]; then
      write_node 0
      log "module dir gone; node restored; exit"
      exit 0
    fi
  else
    miss=0
  fi

  T=$(cat "$BATT" 2>/dev/null | tr -d ' \r\n')
  case "$T" in ''|*[!0-9]*) T= ;; esac
  CP=$(cat "$TDIE" 2>/dev/null | tr -d ' \r\n')
  case "$CP" in ''|*[!0-9]*) CP= ;; esac

  if [ "$ENABLE" != 1 ]; then
    if [ "$state" != IDLE ]; then
      write_node 0; log "disabled: node=0"
    fi
    state=IDLE; hold=0
    continue
  fi

  if [ "$state" = IDLE ]; then
    if write_node 1; then log "enabled: node=1"; state=ARMED; fi
    continue
  fi

  [ -z "$T" ] && [ -z "$CP" ] && continue

  if [ "$state" = ARMED ]; then
    tripped=""
    if [ -n "$T" ] && [ "$T" -ge "$FUSE_TEMP" ]; then tripped="batt ${T}>=${FUSE_TEMP}"; fi
    if [ -z "$tripped" ] && [ -n "$CP" ] && [ "$CP" -ge "$TDIE_FUSE" ]; then tripped="tdie ${CP}>=${TDIE_FUSE}"; fi
    if [ -n "$tripped" ]; then
      if write_node 0; then
        log "fuse trip: $tripped; node=0 (protection restored)"
      else
        log "fuse trip: $tripped but write failed"
      fi
      state=TRIPPED; hold=0
    elif [ "$REASSERT" = 1 ]; then
      cur=$(cat "$NODE" 2>/dev/null | tr -d ' \r\n')
      now=$(date +%s)
      if [ "$cur" != 1 ] && [ $((now - last_reassert)) -ge 30 ]; then
        if write_node 1; then log "reassert: '$cur' -> 1"; else log "reassert failed (cur='$cur')"; fi
        last_reassert=$now
      fi
    fi
  elif [ "$state" = TRIPPED ]; then
    cool_ok=0
    if [ "$REARM_ENABLE" = 1 ]; then
      if [ -n "$T" ] && [ "$T" -le "$REARM_TEMP" ]; then
        if [ -n "$CP" ] && [ "$CP" -le "$TDIE_REARM" ]; then cool_ok=1; fi
        [ -z "$CP" ] && cool_ok=1
      fi
    fi
    if [ "$cool_ok" = 1 ]; then
      hold=$((hold+5))
      if [ $hold -ge "$REARM_HOLD" ]; then
        if write_node 1; then log "re-arm: batt=${T} tdie=${CP} held ${REARM_HOLD}s; node=1"; state=ARMED; else log "re-arm failed"; fi
        hold=0
      fi
    else
      hold=0
    fi
  fi
done
