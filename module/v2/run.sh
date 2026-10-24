#!/system/bin/sh
# xiaomi17_charge_thermal — 守护进程
#   运行侧：自合成体感温度(5 方位取最大) -> 分级频率上限。
#           用 cpu_nolimit_temp 豁免原厂 SS 表，再通过 cpu-cluster0/1 冷却设备施加曲线（替代式）。
#   充电侧：电池温度 -> 分级电流上限。用 votable curr_max 的 force_val 覆盖选举值；
#           最热档回退原厂（force_active=0 + wired_thermal_remove=0），不用 force_val=0。
#   保护：电池 FUSE_TEMP / CP die TDIE_FUSE 双保险丝优先级最高，触发即恢复充电原厂；电池来源另把芯片阈值回 95°C，
#         FUSE_CPU_KEEP=0 时还撤 CPU/GPU 曲线（默认 1 保留）。
#   所有阈值支持运行时改 config.conf（守护每循环检测 mtime 自动重载）。
export PATH="/data/adb/ksu/bin:/data/adb/magisk:/system/bin:$PATH"

SELFDIR=$(dirname "$0")
DATA=${XTC_DATA:-/data/adb/xiaomi_charge_thermal}
CONF="$DATA/config.conf"
LOG="$DATA/engine.log"
PIDF="$DATA/engine.pid"
STATEF="$DATA/state.txt"

TM=/sys/class/thermal/thermal_message
NLIMIT=$TM/cpu_nolimit_temp
SCONF=$TM/sconfig
WTR=/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove
BATTT=/sys/class/power_supply/battery/temp
TDIEF=/sys/class/xm_power/cp_master/tdie
CP_VBUS=/sys/class/xm_power/cp_master/vbus      # 电荷泵输入电压(mV)，0 = 电荷泵未工作
CP_IBUS=/sys/class/xm_power/cp_master/ibus      # 电荷泵输入电流(mA)
WCTRL=/sys/class/xm_power/charger/charger_thermal/wired_ctrl_limit   # 系统充电温控档位（0 = 不介入）
BOOSTF=/sys/devices/system/cpu/cpufreq/boost
# votable 根目录：debugfs 挂载在 /dev 下，**两段目录名每次开机随机化**
# （实测 ksm_wnuw/ngn_fsjb → kziymrmw/nujxhwkc），因此必须动态发现，不能写死。
# 由 find_vote_v 在启动时填充，指向 .../business-votable/curr_max
VOTE=""

# —— 冷却设备标定表从 freq_table.conf 读取（单一来源，WebUI 也用它生成下拉选项）——
CDEV_F0=""
CDEV_F6=""
if [ -f "$SELFDIR/freq_table.conf" ]; then
  CDEV_F0=$(sed -n 's/^F0=//p' "$SELFDIR/freq_table.conf" | head -1)
  CDEV_F6=$(sed -n 's/^F6=//p' "$SELFDIR/freq_table.conf" | head -1)
fi
# 兜底：标定表缺失时用 policy0 的可用频率降序（方向正确，但 p6 会退化为按频率查表）
if [ -z "$CDEV_F0" ]; then
  CDEV_F0=$(cat /sys/devices/system/cpu/cpufreq/policy0/scaling_available_frequencies 2>/dev/null | tr ' ' '\n' | sort -rn | tr '\n' ' ')
fi
if [ -z "$CDEV_F6" ]; then
  CDEV_F6=$(cat /sys/devices/system/cpu/cpufreq/policy6/scaling_available_frequencies 2>/dev/null | tr ' ' '\n' | sort -rn | tr '\n' ' ')
fi

# —— GPU 冷却设备标定表（同样单一来源）——
CDEV_G0=""
if [ -f "$SELFDIR/gpu_freq_table.conf" ]; then
  CDEV_G0=$(sed -n 's/^G0=//p' "$SELFDIR/gpu_freq_table.conf" | head -1)
fi
# 兜底：直接用 kgsl 的可用频率（本就是降序，等于 state 顺序）
if [ -z "$CDEV_G0" ]; then
  CDEV_G0=$(cat /sys/class/kgsl/kgsl-3d0/gpu_available_frequencies 2>/dev/null)
fi

mkdir -p "$DATA" 2>/dev/null

# 单实例保护：mkdir 原子锁。
# 不用扫描 /proc —— 两个实例几乎同时启动时，先启动者的 /proc 条目 cmdline 可能尚未填充，
# 会让双方都通过检查。mkdir 是原子的，不存在这个窗口。
LOCK="$DATA/daemon.lock"
_acquire=0
if mkdir "$LOCK" 2>/dev/null; then
  _acquire=1
else
  lpid=$(cat "$LOCK/pid" 2>/dev/null)
  if [ -z "$lpid" ]; then
    # mkdir 成功与写入 pid 之间存在窗口，稍等再判定，避免把正在获取锁的实例误判为陈旧锁
    _w=0
    while [ $_w -lt 10 ] && [ -z "$lpid" ]; do
      sleep 1; _w=$((_w+1))
      lpid=$(cat "$LOCK/pid" 2>/dev/null)
    done
  fi
  # 判定锁持有者是否真的还活着：**必须校验 cmdline，不能只看 /proc/$pid 是否存在**。
  # 重启后 PID 会重新分配，陈旧锁里的 PID 极易被新进程复用；
  # 只检查存在性会导致守护误判"已有实例"并永久拒绝启动（实测复现）。
  # 陈旧锁里的 PID 也可能恰好分给了本进程自己：那一定不是另一个实例，按陈旧锁接管。
  if [ -n "$lpid" ] && [ "$lpid" != "$$" ] && [ -d "/proc/$lpid" ]; then
    case "$(cat "/proc/$lpid/cmdline" 2>/dev/null | tr '\0' ' ')" in
      *"$SELFDIR/run.sh"*)
        echo "$(date '+%Y-%m-%d %H:%M:%S') [run] another instance alive (pid=$lpid); exit" >> "$DATA/engine.log" 2>/dev/null
        exit 0
        ;;
      *)
        echo "$(date '+%Y-%m-%d %H:%M:%S') [run] stale lock (pid=$lpid is not run.sh); taking over" >> "$DATA/engine.log" 2>/dev/null
        ;;
    esac
  fi
  # 陈旧锁（持有者已死）：接管
  rm -rf "$LOCK" 2>/dev/null
  mkdir "$LOCK" 2>/dev/null && _acquire=1
fi
if [ "$_acquire" != 1 ]; then
  echo "$(date '+%Y-%m-%d %H:%M:%S') [run] lock contention; exit" >> "$DATA/engine.log" 2>/dev/null
  exit 0
fi
echo $$ > "$LOCK/pid" 2>/dev/null

echo $$ > "$PIDF" 2>/dev/null

# 函数库按原顺序原地载入（拆分只为控制单文件体积，载入后与单文件等价）；
# 两个库须与 run.sh 一同打包（scripts/build_module_zip.py 的 FILES）。
. "$SELFDIR/run_core.sh"
. "$SELFDIR/run_layer.sh"

# ============ 启动 ============
# 配置变更检测：加载前用 touch -r 把锁目录里的参考文件对齐到配置文件 mtime。
# 平时只用内建 -nt/-ot 比较两者（都为假即 mtime 未变），不为此启动 stat；有差异或参考文件
# 不可用（建不出、被删、配置文件缺失）时才用 stat 复核，是否重载仍按原来的 stat 秒值比较决定。
CONF_REF="$LOCK/conf.ref"
conf_dirty() { # 0 = 需要用 stat 复核
  [ -f "$CONF_REF" ] && [ -f "$CONF" ] || return 0
  [ "$CONF" -nt "$CONF_REF" ] || [ "$CONF" -ot "$CONF_REF" ]
}
conf_mark() { # 先对齐参考文件再取 mtime：之后的保存一定与参考文件不同，下一轮必被发现
  if [ -f "$CONF" ]; then
    touch -r "$CONF" "$CONF_REF" 2>/dev/null || rm -f "$CONF_REF" 2>/dev/null
  else
    rm -f "$CONF_REF" 2>/dev/null
  fi
  CONF_MT=$(stat -c %Y "$CONF" 2>/dev/null || echo 0)
}
# 先取 mtime 再读配置：等待节点（最长约 180 秒）期间的保存会在首轮被发现并重载
conf_mark
load_conf
# 已加载配置的哈希写进状态文件：WebUI 用它与文件当前哈希比较，区分「已保存」和「已生效」
CONF_SHA=$(sha_of "$CONF")
layer_pend_load
VERSION=$(sed -n 's/^version=//p' "$SELFDIR/module.prop" 2>/dev/null | head -1)
[ -n "$VERSION" ] || VERSION=unknown
log "start $VERSION: ENABLE=$ENABLE RT=$RUNTIME_ENABLE/$RUNTIME_TRIGGER CH=$CHARGE_ENABLE/$CHARGE_CLAMP"
log "  RT_CURVE=$RUNTIME_CURVE (withdraw>=$RUNTIME_WITHDRAW)"
log "  CH_CURVE=$CHARGE_CURVE"
log "  FUSE=$FUSE_TEMP/$TDIE_FUSE rearm=$REARM_ENABLE/$REARM_TEMP/${REARM_HOLD}s"
log "  BOOST_ENABLE=$BOOST_ENABLE"
log "  GPU_ENABLE=$GPU_ENABLE curve='${GPU_CURVE:-none}' withdraw>=$GPU_WITHDRAW"

i=0
while [ ! -e "$WTR" ] && [ $i -lt 90 ]; do sleep 2; i=$((i+1)); done
if [ ! -e "$WTR" ]; then
  log "FATAL: $WTR 不存在，退出"
  # 守护不运行就没有芯片过热保险与 GPU 曲线：先撤下本模块放进系统的温控文件、撤销上一实例可能残留的豁免
  nolimit_off
  layer_sync 0; layer_pend_save
  rm -rf "$LOCK" 2>/dev/null
  exit 1
fi

discover || log "WARN: 部分节点缺失，降级运行"
discover_tj
log "  TJ_LAYER=$TJ_LAYER GPU_STOCK_OFF=$GPU_STOCK_OFF target=$TJ_TARGET guard=$TJ_GUARD/${TJ_GUARD_HOLD}s rearm=$TJ_GUARD_REARM/${TJ_GUARD_COOL}s"

# 清理历史版本遗留文件（原地升级路径不经过管理器，需自行兜底）
CLEANED=$(sh "$SELFDIR/clean.sh" "$SELFDIR" 2>/dev/null)
[ -n "$CLEANED" ] && log "clean:$CLEANED"

cleanup() {
  # 冷却设备只在本模块持有时归零：已交还、未开启或从未接管时它们归原厂，不能把原厂限频清掉
  if [ "$RT_ACTIVE" = 1 ]; then
    [ -n "$CD_L0" ] && echo 0 > "$CD_L0/cur_state" 2>/dev/null
    [ -n "$CD_L1" ] && echo 0 > "$CD_L1/cur_state" 2>/dev/null
    RT_ACTIVE=0
  fi
  if [ "$GPU_ACTIVE" = 1 ]; then
    [ -n "$CD_GPU" ] && echo 0 > "$CD_GPU/cur_state" 2>/dev/null
    GPU_ACTIVE=0
  fi
  [ -e "$NLIMIT" ] && echo 0 > "$NLIMIT" 2>/dev/null
  charge_original
  # 退出时还原 boost，不留残留
  [ -e "$BOOSTF" ] && echo 1 > "$BOOSTF" 2>/dev/null
  # 配置层文件保留（原厂其余规则都在），但芯片阈值回到出厂值：守护不在就没有 Tj 保险
  case "$LAYER" in active|error:*) dyntj_write "$TJ_FACTORY" ;; esac
  # 撤下或接管途中（服务重启最长阻塞约 10 秒）被结束：把未确认的恢复落盘，新实例读回补做
  layer_pend_save
  return 0
}
trap 'cleanup; rm -rf "$LOCK" 2>/dev/null; echo "[run] exit: restore attempted" >> "$LOG" 2>/dev/null; exit 0' EXIT TERM INT HUP

state=IDLE
hold=0; miss=0
# RT_REL=1：上一实例可能被强杀而留下 cpu_nolimit_temp 放宽；首轮按"交还未确认"只撤豁免（不碰冷却设备），
# 运行曲线生效时由正常路径接管清零
RT_REL=1
RT_ACTIVE=0; RT_DESC="off"; CH_MODE=original; TRIP_REASON=""; TRIP_SRC=""; BOOST_ACTIVE=0; BOOST_WARN=""; VOTE_WARNED=0
GPU_ACTIVE=0; GPU_DESC="off"; GPU_LAST=""
BIND_AGE=0; NL_BIND=""

while :; do
  sleep 2

  if conf_dirty; then
    _cm=$CONF_MT; conf_mark
    if [ "$CONF_MT" != "$_cm" ]; then
      load_conf; CONF_SHA=$(sha_of "$CONF"); LAYER_WANT=""; log "config reloaded: RT=$RUNTIME_ENABLE CH=$CHARGE_ENABLE TJ=$TJ_LAYER/$TJ_TARGET"
    fi
  fi

  if [ "$LOG_DIRTY" = 1 ]; then
    LOG_DIRTY=0
    sz=$(wc -c < "$LOG" 2>/dev/null | tr -d ' ')
    [ -n "$sz" ] && [ "$sz" -gt 131072 ] && tail -n 400 "$LOG" > "$LOG.tmp" 2>/dev/null && mv "$LOG.tmp" "$LOG" 2>/dev/null
  fi

  if ! [ -f "$SELFDIR/module.prop" ]; then
    miss=$((miss+1))
    if [ $miss -ge 3 ]; then
      cleanup
      layer_sync 0
      log "module dir gone; restored; exit"; exit 0
    fi
  else
    miss=0
  fi

  rtemp "$BATTT"; T=$RTEMP
  rtemp "$TDIEF"; CP=$RTEMP
  calc_body

  # ---- ① 保险丝（最高优先级） ----
  # 两个来源分开处理，语义完全不同：
  #   batt -> 恢复充电；FUSE_CPU_KEEP=0 时另撤 CPU/GPU 曲线
  #   tdie -> 充电泵(CP)热了：**只撤充电**。tdie 由充电加热，与 CPU 温度无关；
  #            连带撤掉 CPU 曲线会把 CPU 从"模块曲线"打回更严的工厂表
  #            （实测 1.3~1.7GHz），既无助保护 CP，也让"充电时跑高负载"不可能。
  # 注意：本块在 TRIPPED 期间也要继续评估 —— 否则"先 tdie 触发、随后电池真热"
  # 这一路径会被漏掉，CPU 曲线将无人收回。
  if [ "$ENABLE" = 1 ]; then
    tripped=""; tsrc=""
    if [ -n "$T" ] && [ "$T" -ge "$FUSE_TEMP" ]; then tripped="batt ${T}>=${FUSE_TEMP}"; tsrc="batt"; fi
    if [ -z "$tripped" ] && [ -n "$CP" ] && [ "$CP" -ge "$TDIE_FUSE" ]; then tripped="tdie ${CP}>=${TDIE_FUSE}"; tsrc="tdie"; fi
    if [ "$tsrc" = "batt" ] && [ "$FUSE_CPU_KEEP" = 1 ]; then
      # 电池热但用户选择只交还充电：CPU/GPU 曲线保留（与 tdie 路径相同），避免被原厂表压到约 1GHz
      if [ "$TRIP_SRC" != "batt" ]; then
        charge_original
        state=TRIPPED; hold=0; TRIP_REASON="$tripped"; TRIP_SRC="batt"
        log "fuse trip: $tripped; charge only (cpu/gpu curve kept, FUSE_CPU_KEEP=1)"
      fi
    elif [ "$tsrc" = "batt" ]; then
      # 电池真热：整机退让（含由 tdie 升级为 batt 的情形）
      if [ "$TRIP_SRC" != "batt" ]; then
        # 只撤本模块持有的：CPU 曲线生效中才交还并清零冷却设备一次，交还未确认时只撤豁免；
        # 已交还、关闭或刚启动时冷却设备归原厂，最热的时候更不能把原厂限频清掉。GPU 同理
        if [ "$RT_ACTIVE" = 1 ] || [ "$RT_REL" = 1 ]; then rt_release fuse; else RT_DESC=fuse; fi
        if [ "$GPU_ACTIVE" = 1 ]; then
          [ -n "$CD_GPU" ] && echo 0 > "$CD_GPU/cur_state" 2>/dev/null
        fi
        GPU_ACTIVE=0
        [ "$GPU_DESC" != off ] && { GPU_DESC="off"; GPU_LAST=$GPU_DESC; }
        charge_original
        state=TRIPPED; hold=0; TRIP_REASON="$tripped"; TRIP_SRC="batt"
        log "fuse trip: $tripped; runtime curve off, charge restored"
      fi
    elif [ "$tsrc" = "tdie" ] && [ "$state" != "TRIPPED" ]; then
      # 充电泵热：只撤充电，CPU/GPU 曲线保留（由体感曲线自己管）
      charge_original
      state=TRIPPED; hold=0; TRIP_REASON="$tripped"; TRIP_SRC="tdie"
      log "fuse trip: $tripped; charge only (cpu/gpu curve kept)"
    fi
  fi

  # ---- ①b boost 开关（独立项，不并入曲线；与保险丝无关——关闭 boost 本身更保守）----
  if [ "$ENABLE" = 1 ] && [ "$BOOST_ENABLE" = 0 ]; then
    # 节点不存在或读不到时不动作；写不进时每轮重试但只记一次日志
    rclean "$BOOSTF"; _bv=$RVAL
    if [ -n "$_bv" ] && [ "$_bv" != 0 ]; then
      boost_apply
      [ "$BOOST_WARN" != disable ] && log "boost: disabled (Prime 上限降至 4396800)"
      BOOST_WARN=disable
    elif [ "$_bv" = 0 ]; then
      BOOST_WARN=""
    fi
    BOOST_ACTIVE=1
  elif [ "$BOOST_ACTIVE" = 1 ]; then
    boost_restore; BOOST_ACTIVE=0; log "boost: restored"
  elif [ "$ENABLE" = 1 ] && [ -e "$BOOSTF" ]; then
    # BOOST_ENABLE=1 的语义是「保持系统默认（boost 启用）」，但默认值可能被外部工具改掉
    # 且没有任何一方还原（实测：某性能工具只在 powersave 档写 boost=0，无档位恢复它），
    # 所以必须主动校核，不能只信任系统默认。读到空值时不动作（避免读失败导致误写）。
    rclean "$BOOSTF"; BVAL=$RVAL
    if [ -n "$BVAL" ] && [ "$BVAL" != 1 ]; then
      boost_restore
      [ "$BOOST_WARN" != "$BVAL" ] && {
        log "boost: corrected $BVAL -> 1 (外部改动且无人还原)"
        BOOST_WARN=$BVAL
      }
    else
      BOOST_WARN=""
    fi
  fi

  # ---- ①c 配置层与芯片温度阈值 ----
  # 文件校验较重：只在期望变化、配置重载或每 300 秒复核；阈值与保险每轮评估。
  _lw=0; [ "$ENABLE" = 1 ] && [ "$TJ_LAYER" = 1 ] && _lw=1
  if [ -e "$SELFDIR/disable" ] || [ -e "$SELFDIR/remove" ]; then _lw=0; fi
  # 保险丝期间换回保留原厂段的载荷：电池保险丝整机退让（FUSE_CPU_KEEP=0）时模块撤销 GPU 曲线，不能让 GPU 无人限制；
  # 任一保险丝触发时充电已交还系统，原厂按机身温度压充电的段也要在场
  _lg=0; _lc=0
  if [ "$GPU_STOCK_OFF" = 1 ] && ! { [ "$state" = TRIPPED ] && [ "$TRIP_SRC" = batt ] && [ "$FUSE_CPU_KEEP" != 1 ]; }; then _lg=1; fi
  if [ "$CHG_STOCK_OFF" = 1 ] && [ "$state" != TRIPPED ]; then _lc=1; fi
  case "$_lg$_lc" in 00) _ls=base ;; 10) _ls=nogpu ;; 01) _ls=nochg ;; *) _ls=nogpu-nochg ;; esac
  layer_tick "$_lw" "$_ls"
  tj_step

  # ---- ② 运行侧曲线 ----
  # CPU 曲线只在功能关闭或电池保险丝且 FUSE_CPU_KEEP=0 时放手；tdie 过热不影响 CPU 曲线
  # （否则 CPU 被打回工厂表，实测 1.3–1.7GHz）。
  RT_ALLOW=1
  [ "$ENABLE" = 1 ] || RT_ALLOW=0
  if [ "$state" = TRIPPED ] && [ "$TRIP_SRC" = "batt" ] && [ "$FUSE_CPU_KEEP" != 1 ]; then RT_ALLOW=0; fi
  RT_RESULT=""
  if [ "$ENABLE" = 1 ] && [ "$RUNTIME_ENABLE" = 1 ] && [ "$RT_ALLOW" = 1 ]; then
    # 过热交还原厂优先：cpu_nolimit_temp 是全局节点，交还必然同时影响两簇
    if [ "$RUNTIME_WITHDRAW" -gt 0 ] && [ "$BODY" -ge "$RUNTIME_WITHDRAW" ]; then
      if [ "$RT_ACTIVE" = 1 ] || [ "$RT_REL" = 1 ]; then
        rt_release withdrawn && log "runtime: withdrawn (body=$BODY >= $RUNTIME_WITHDRAW)"
      elif [ "$RT_DESC" = error ]; then
        RT_DESC=withdrawn
      fi
    else
    # 芯片温度曲线（实验项）：与机身曲线各自算出档位，每簇取较严（state 更大）的那个
    tj_cpu_max_v; TJ_CPU=$TJCM; tst=0; tst6=0; TJC_DESC=""
    if tj_curve_eval "$TJ_CPU"; then
      if [ "$CURVE_V0" = 0 ]; then tst=0; else sof_v "$CURVE_V0" "$CDEV_F0"; tst=$SOF; fi
      if [ -z "$CURVE_V6" ]; then tst6=$tst
      elif [ "$CURVE_V6" = 0 ]; then tst6=0
      else sof_v "$CURVE_V6" "$CDEV_F6"; tst6=$SOF; fi
      TJC_DESC=" tj:${CURVE_V0}/${CURVE_V6:-follow}@$TJC_TH"
    fi
    if curve_lookup_rt "$BODY" "$RUNTIME_CURVE"; then
      if [ "$CURVE_V0" = 0 ]; then st=0; else sof_v "$CURVE_V0" "$CDEV_F0"; st=$SOF; fi
      if [ -z "$CURVE_V6" ]; then st6=$st
      elif [ "$CURVE_V6" = 0 ]; then st6=0
      else sof_v "$CURVE_V6" "$CDEV_F6"; st6=$SOF; fi
      [ "$tst" -gt "$st" ] && st=$tst
      [ "$tst6" -gt "$st6" ] && st6=$tst6
      # 先写上限并读回确认，再放宽原厂表；任一簇失败则撤豁免，下一轮重试
      if set_cpu_state "$st" "$st6"; then
        nolimit_on
        RT_ACTIVE=1; RT_REL=0; RT_DESC="p0:${CURVE_V0} p6:${CURVE_V6:-follow}$TJC_DESC"
        if [ "$RT_DESC" != "$RT_LAST" ]; then
          log "runtime: cap p0=${CURVE_V0}(s$st) p6=${CURVE_V6:-follow}(s$st6) body=$BODY${TJC_DESC:+ tjcpu=$TJ_CPU$TJC_DESC}"
        fi
      else
        rt_release error
        [ "$RT_DESC" = error ] && [ "$RT_DESC" != "$RT_LAST" ] && log "runtime: cap write s$st/s$st6 not confirmed (l0=${CD_L0:-MISSING} l1=${CD_L1:-MISSING}); stock limits kept"
      fi
    else
      # 机身未过热：只按芯片曲线（无命中即 0/0 不设 cap）；同样要求两簇确认
      if set_cpu_state "$tst" "$tst6"; then
        nolimit_on
        RT_ACTIVE=1; RT_REL=0
        if [ -n "$TJC_DESC" ]; then RT_DESC="nolimit$TJC_DESC"; else RT_DESC="nolimit"; fi
        if [ "$RT_DESC" != "$RT_LAST" ]; then log "runtime: nolimit no-cap (body=$BODY)${TJC_DESC:+ tjcpu=$TJ_CPU$TJC_DESC s$tst/s$tst6}"; fi
      else
        rt_release error
        [ "$RT_DESC" = error ] && [ "$RT_DESC" != "$RT_LAST" ] && log "runtime: cap reset not confirmed (l0=${CD_L0:-MISSING} l1=${CD_L1:-MISSING}); stock limits kept"
      fi
    fi
    fi
    RT_LAST=$RT_DESC
  elif [ "$RT_ACTIVE" = 1 ] || [ "$RT_REL" = 1 ]; then
    _rd=off; [ "$state" = TRIPPED ] && [ "$TRIP_SRC" = batt ] && [ "$FUSE_CPU_KEEP" != 1 ] && _rd=fuse
    rt_release "$_rd" && log "runtime: disabled ($_rd)"
    RT_LAST=$RT_DESC
  elif [ "$RT_DESC" = error ]; then
    RT_DESC=off; RT_LAST=$RT_DESC
  fi

  # ---- ②b GPU 上限曲线（独立项，默认关闭；与 CPU 曲线互不影响）----
  # GPU 上限 = 冷却设备 type=gpu（内核 qti_devfreq_cdev）与 type=kgsl（专有）取较严者，
  # state 就是频率档位序号（0=满频）。原厂会按体感与场景反复改写，所以每轮都要重写。
  if [ "$ENABLE" = 1 ] && [ "$GPU_ENABLE" = 1 ] && [ "$RT_ALLOW" = 1 ] && [ -n "$CD_GPU" ]; then
    if [ "$GPU_WITHDRAW" -gt 0 ] && [ "$BODY" -ge "$GPU_WITHDRAW" ]; then
      [ "$GPU_DESC" != "withdrawn" ] && {
        # 只在本模块持有时归零一次；之后 GPU 冷却设备归原厂
        [ "$GPU_ACTIVE" = 1 ] && echo 0 > "$CD_GPU/cur_state" 2>/dev/null
        GPU_DESC="withdrawn"; log "gpu: withdrawn (body=$BODY >= $GPU_WITHDRAW)"
      }
      GPU_ACTIVE=0
    elif curve_lookup "$BODY" "$GPU_CURVE"; then
      if [ "$CURVE_VAL" = 0 ]; then gs=0; else sof_v "$CURVE_VAL" "$CDEV_G0"; gs=$SOF; fi
      echo "$gs" > "$CD_GPU/cur_state" 2>/dev/null
      GPU_ACTIVE=1; GPU_DESC="cap ${CURVE_VAL}(s$gs)"
    else
      echo 0 > "$CD_GPU/cur_state" 2>/dev/null
      GPU_ACTIVE=1; GPU_DESC="nolimit"
    fi
    if [ "$GPU_DESC" != "$GPU_LAST" ]; then
      log "gpu: $GPU_DESC body=$BODY"
      GPU_LAST=$GPU_DESC
    fi
  elif [ "$GPU_ACTIVE" = 1 ]; then
    echo 0 > "$CD_GPU/cur_state" 2>/dev/null
    GPU_ACTIVE=0; GPU_DESC="off"; GPU_LAST=$GPU_DESC
    log "gpu: disabled"
  fi

  # ---- ③ 充电侧曲线 ----
  # 台账可能晚挂载或失效；未就绪不允许保持强制限流/放行状态。
  if [ -z "$VOTE" ] || [ ! -r "$VOTE/status" ] || [ ! -e "$VOTE/force_active" ]; then
    find_vote_v
  fi
  CH_NEXT=original; CH_KEEP=0
  if [ "$ENABLE" = 1 ] && [ "$CHARGE_ENABLE" = 1 ] && [ "$state" = ARMED ] && [ -n "$T" ]; then
    # 回差：目标档比当前档更松（温度回落）时，按 T+CHARGE_HYST 再判一次，取两者中更紧的
    curve_band "$T" "$CHARGE_CURVE"; _b=$BAND
    if [ "$CHARGE_CURVE" = "${CH_BAND_CURVE:-}" ] && [ -n "${CH_BAND:-}" ] && [ "$_b" -lt "$CH_BAND" ]; then
      curve_band $((T + CHARGE_HYST)) "$CHARGE_CURVE"
      [ "$BAND" -lt "$CH_BAND" ] || BAND=$CH_BAND
      [ "$BAND" -gt "$_b" ] && _b=$BAND
    fi
    CH_BAND=$_b; CH_BAND_CURVE=$CHARGE_CURVE
    if [ "$_b" -gt 0 ]; then
      band_value "$_b" "$CHARGE_CURVE"
      cval=$CURVE_VAL
      # 零值档是曲线本身要求交还原厂：保留档位记录，降温时照样按回差放宽
      [ "$cval" = 0 ] && CH_KEEP=1
      if [ "$cval" != 0 ]; then
        lim=$cval
        if [ "$CHARGE_CLAMP" = 1 ]; then
          adapter_vote_v; av=$ADPV
          if [ -n "$av" ] && [ "$lim" -gt "$av" ]; then lim=$av; fi
        fi
        if [ "$lim" = 0 ]; then
          # 充电器明确要求 0：不强制（force_val=0 语义未标定），交给系统；档位记录保留以便按回差恢复
          CH_KEEP=1
          [ "$CH_MODE" != original ] && log "charge: adapter vote 0; handing back to stock"
        elif charge_limit "$lim"; then
          CH_NEXT="limit:$lim"
        else
          log "charge: limit failed; restoring original"
        fi
      fi
    elif [ -n "$VOTE" ] && [ -r "$VOTE/status" ]; then
      if charge_bypass; then CH_NEXT=bypass; fi
    fi
  fi
  if [ "$CH_NEXT" = original ]; then
    [ "$CH_KEEP" = 1 ] || CH_BAND=""
    if ! charge_original; then CH_NEXT=error; log "charge: restore failed"; fi
  fi
  if [ "$CH_MODE" != "$CH_NEXT" ]; then log "charge: $CH_NEXT (batt=$T)"; fi
  CH_MODE=$CH_NEXT

  # ---- ④ 状态文件（供 WebUI 读取） ----
  # 每轮只调用一次 date；节点读数用 rval 内建读取，机身七个传感器复用本轮 calc_body 的原始读数。
  # 绑定挂载计数只用于显示，每 15 轮（约 30 秒）重查一次 /proc/mounts。
  S_NOW=$(date '+%Y-%m-%d %H:%M:%S %s')
  BIND_AGE=$((BIND_AGE+1))
  if [ -z "$NL_BIND" ] || [ "$BIND_AGE" -ge 15 ]; then
    NL_BIND=$(grep -c 'thermal_message/cpu_nolimit_temp' /proc/mounts 2>/dev/null); BIND_AGE=0
  fi
  vote_effective
  if [ -n "$TJ_NOW" ]; then S_TJS=ok; else S_TJS=fault; fi
  {
    echo "ts=${S_NOW% *}"
    echo "ts_epoch=${S_NOW##* }"
    echo "mode=$state"
    echo "body=$BODY"
    echo "dirs=F:$DIR_F B:$DIR_B L:$DIR_L R:$DIR_R T:$DIR_T"
    echo "sensors=pa1:$S_PA1 ct:$S_CT pa2:$S_PA2 qt:$S_QT wt:$S_WT bt:$S_BT cu:$S_CU"
    # 注意：每行只放一个 key=value —— WebUI 侧按行解析，同一行多个键值只会读到第一个
    echo "rt_enable=$RUNTIME_ENABLE"
    echo "rt_active=$RT_ACTIVE"
    echo "rt_desc=${RT_DESC:-off}"
    echo "trip_src=${TRIP_SRC:-}"
    rval "$NLIMIT"; echo "nolimit=$RVAL"
    rval "$CD_L0/cur_state"; echo "cdev0=$RVAL"
    rval "$CD_L1/cur_state"; echo "cdev1=$RVAL"
    echo "gpu_enable=$GPU_ENABLE"
    echo "gpu_active=$GPU_ACTIVE"
    echo "gpu_desc=${GPU_DESC:-off}"
    rval "$CD_GPU/cur_state"; echo "gpu_cdev=$RVAL"
    rval /sys/class/kgsl/kgsl-3d0/max_gpuclk; echo "gpu_max=$RVAL"
    rval /sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq; echo "p0_max=$RVAL"
    rval /sys/devices/system/cpu/cpufreq/policy0/scaling_min_freq; echo "p0_min=$RVAL"
    rval /sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq; echo "p6_max=$RVAL"
    rval /sys/devices/system/cpu/cpufreq/policy6/scaling_min_freq; echo "p6_min=$RVAL"
    echo "ch_enable=$CHARGE_ENABLE"
    echo "ch_mode=$CH_MODE"
    echo "ch_band=${CH_BAND:-}"
    echo "batt=$T"
    echo "tdie=$CP"
    rval /sys/class/power_supply/usb/online; echo "usb=$RVAL"
    echo "ch_effective=$S_EFF"
    # 充电测量：WebUI 并排显示模块动作、系统动作与测量值，不由页面推断因果
    rval /sys/class/power_supply/usb/voltage_now; echo "usb_uv=$RVAL"
    rval /sys/class/power_supply/usb/current_now; echo "usb_ua=$RVAL"
    rval /sys/class/power_supply/battery/current_now; echo "bat_ua=$RVAL"
    rval "$CP_VBUS"; echo "cp_vbus=$RVAL"
    rval "$CP_IBUS"; echo "cp_ibus=$RVAL"
    rval "$WTR"; echo "wtr=$RVAL"
    rval "$WCTRL"; echo "wctrl=$RVAL"
    echo "conf_sha=$CONF_SHA"
    echo "boost_enable=$BOOST_ENABLE"
    rval "$BOOSTF"; echo "boost=$RVAL"
    rval "$SCONF"; echo "sconfig=$RVAL"
    echo "trip=$TRIP_REASON"
    echo "layer=$LAYER"
    echo "layer_set=$LAYER_SET"
    echo "layer_reload=$LAYER_RS_TD"
    echo "gpu_stock_off=$GPU_STOCK_OFF"
    echo "chg_stock_off=$CHG_STOCK_OFF"
    echo "fuse_cpu_keep=$FUSE_CPU_KEEP"
    echo "tj_cpu=${TJ_CPU:-}"
    echo "tjc_th=${TJC_TH:-0}"
    echo "tj_layer=$TJ_LAYER"
    echo "tj_target=$TJ_TARGET"
    echo "tj_state=$TJ_STATE"
    echo "tj_sensor=$S_TJS"
    echo "tj_max=$TJ_NOW"
    echo "tj_guard=$TJ_GUARD"
    rval "$DTJF"; echo "dyntj=$RVAL"
    rval "$HWTRIP0"; echo "hwtrip=$RVAL"
    rval "$GTRIP"; echo "gpu_trip=$RVAL"
    echo "nolimit_bind=$NL_BIND"
    echo "trip_bad=$TRIP_BAD"
    echo "trip_fixes=$TRIP_FIXES"
  } > "$STATEF.tmp" 2>/dev/null && mv "$STATEF.tmp" "$STATEF" 2>/dev/null

  # ---- ⑤ 状态机 ----
  if [ "$state" = IDLE ]; then
    if [ "$ENABLE" = 1 ]; then
      state=ARMED; TRIP_REASON=""
      log "armed"
    fi
  elif [ "$state" = ARMED ]; then
    if [ "$ENABLE" != 1 ]; then
      [ "$RT_ACTIVE" = 1 ] && rt_release off
      state=IDLE
      [ "$BOOST_ACTIVE" = 1 ] && { boost_restore; BOOST_ACTIVE=0; }
      log "disabled"
      # 充电动作统一由上方曲线分支每轮校核；不得绕过模式重写 WTR。
    fi
  elif [ "$state" = TRIPPED ]; then
    # 只等【触发它】的那个条件回落：
    #   batt 触发 -> 等电池凉（REARM_TEMP）
    #   tdie 触发 -> 等充电泵凉（TDIE_REARM）
    # tdie 触发不看电池：充电时电池常驻 44~46°C，等电池回落会让 tdie 回落后仍无法 re-arm。
    cool_ok=0
    if [ "$REARM_ENABLE" = 1 ]; then
      # 同时要求低于对应上限：上限设得不高于恢复温度时，不能"恢复→立即再触发"反复跳闸
      if [ "$TRIP_SRC" = "tdie" ]; then
        if [ -n "$CP" ] && [ "$CP" -le "$TDIE_REARM" ] && [ "$CP" -lt "$TDIE_FUSE" ]; then cool_ok=1; fi
      else
        if [ -n "$T" ] && [ "$T" -le "$REARM_TEMP" ] && [ "$T" -lt "$FUSE_TEMP" ]; then
          if [ -n "$CP" ]; then [ "$CP" -le "$TDIE_REARM" ] && [ "$CP" -lt "$TDIE_FUSE" ] && cool_ok=1; else cool_ok=1; fi
        fi
      fi
    fi
    if [ "$cool_ok" = 1 ]; then
      hold=$((hold+2))
      if [ $hold -ge "$REARM_HOLD" ]; then
        state=ARMED; hold=0; TRIP_REASON="re-armed"
        log "re-arm: src=${TRIP_SRC:-batt} batt=$T tdie=$CP held ${REARM_HOLD}s"
        TRIP_SRC=""
      fi
    else
      hold=0
    fi
  fi
done
