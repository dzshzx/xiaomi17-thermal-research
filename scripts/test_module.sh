#!/usr/bin/env bash
# 模块守护逻辑的隔离测试。
#
# 为什么需要：守护的曲线/保险丝逻辑用真实 DATA 目录测会**污染用户配置**，
# 所以用隔离目录 + XTC_DATA 覆盖来跑。
#
# 用法（必须在**设备上**执行，因为要读写设备节点）:
#   cp scripts/test_module.sh /data/local/tmp/    # 从 Debian 侧拷过去
#   sh /data/local/tmp/test_module.sh             # 跑全部（需 root）
#   sh /data/local/tmp/test_module.sh --keep      # 保留隔离目录便于排查
# 宿主的源在仓库；设备上那份是运行副本。
#
# 前置：真实守护会被临时停掉，测完自动恢复。设备上执行。
# 注意：会短暂改动 cpu_nolimit_temp / 冷却设备 state / boost；结束后归位。
set -uo pipefail

MODDIR=${MODDIR:-/data/adb/modules/xiaomi17_charge_thermal}
# MODDIR 可指向测试副本；收尾要拉起的是**真实模块**的守护，两者必须分开，
# 否则用 MODDIR=副本 跑测试时会把副本守护启动起来，真实守护反而留在 dead。
REAL_MODDIR=${REAL_MODDIR:-/data/adb/modules/xiaomi17_charge_thermal}
T=${T:-/data/local/tmp/xtc_selftest}
KEEP=0
[ "${1:-}" = "--keep" ] && KEEP=1

PASS=0; FAIL=0
ok()   { printf '  ok   %s\n' "$1"; PASS=$((PASS+1)); }
bad()  { printf '  FAIL %s\n' "$1"; FAIL=$((FAIL+1)); }
sect() { printf '\n== %s ==\n' "$1"; }

[ -d "$MODDIR" ] || { echo "找不到模块目录 $MODDIR"; exit 1; }
[ -x "$MODDIR/run.sh" ] || { echo "$MODDIR/run.sh 不可执行"; exit 1; }

NL=/sys/class/thermal/thermal_message/cpu_nolimit_temp
BO=/sys/devices/system/cpu/cpufreq/boost
C0=$(for d in /sys/class/thermal/cooling_device*; do
       [ "$(cat "$d/type" 2>/dev/null)" = cpu-cluster0 ] && { echo "$d"; break; }; done)
C1=$(for d in /sys/class/thermal/cooling_device*; do
       [ "$(cat "$d/type" 2>/dev/null)" = cpu-cluster1 ] && { echo "$d"; break; }; done)
# GPU：优先 type=gpu；退化到 type=kgsl
GPU=$(for d in /sys/class/thermal/cooling_device*; do
        [ "$(cat "$d/type" 2>/dev/null)" = gpu ] && { echo "$d"; break; }; done)
[ -n "$GPU" ] || GPU=$(for d in /sys/class/thermal/cooling_device*; do
        [ "$(cat "$d/type" 2>/dev/null)" = kgsl ] && { echo "$d"; break; }; done)

# 统计「本隔离目录」的实例：cmdline 对所有实例相同，故改用 /proc/<pid>/environ
# 里的 XTC_DATA 精确区分（这是早期测试脚本反复搞错的地方）
iso_pids() {
  for p in /proc/[0-9]*; do
    [ -r "$p/environ" ] || continue
    case "$(cat "$p/cmdline" 2>/dev/null | tr '\0' ' ')" in
      *"$MODDIR/run.sh"*)
        env_x=$(tr '\0' '\n' < "$p/environ" 2>/dev/null | sed -n 's/^XTC_DATA=//p' | head -1)
        [ "$env_x" = "$T/data" ] && echo "${p#/proc/}"
        ;;
    esac
  done
}
count_iso() { iso_pids | wc -l; }
snap() {
  printf '    nolimit=%-6s c0=%-3s c1=%-3s p0max=%-9s p6max=%-9s\n' \
    "$(cat $NL 2>/dev/null)" "$(cat ${C0:-/dev/null}/cur_state 2>/dev/null)" \
    "$(cat ${C1:-/dev/null}/cur_state 2>/dev/null)" \
    "$(cat /sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq 2>/dev/null)" \
    "$(cat /sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq 2>/dev/null)"
}

# 全量写配置（避免重复键把先写的覆盖掉——这在早期测试脚本里踩过）
wconf() { # $1=curve $2=withdraw $3=fuse $4=boost $5=gpu_curve
  mkdir -p "$T/data"
  cat > "$T/data/config.conf" <<EOF
ENABLE=1
RUNTIME_ENABLE=1
RUNTIME_TRIGGER=51000
RUNTIME_CURVE=$1
RUNTIME_WITHDRAW=$2
BOOST_ENABLE=$4
GPU_ENABLE=$([ -n "${5:-}" ] && echo 1 || echo 0)
GPU_CURVE=${5:-}
GPU_WITHDRAW=0
CHARGE_ENABLE=1
CHARGE_CLAMP=1
CHARGE_CURVE=400:8000 450:5000 480:0
FUSE_TEMP=$3
TDIE_FUSE=850
TDIE_REARM=750
REARM_ENABLE=1
REARM_TEMP=430
REARM_HOLD=120
REASSERT=1
EOF
}

start_daemon() { XTC_DATA=$T/data setsid sh "$MODDIR/run.sh" >/dev/null 2>&1 </dev/null & }
stop_daemon() {
  local p
  p=$(cat "$T/data/engine.pid" 2>/dev/null)
  [ -n "$p" ] && kill "$p" 2>/dev/null
  sleep 4
  for q in $(iso_pids); do kill -9 "$q" 2>/dev/null; done
  sleep 2
  # 清掉隔离锁，避免上一节的锁影响下一节
  rm -rf "$T/data/daemon.lock" 2>/dev/null
}
restore() {
  [ -e "$NL" ] && echo 0 > "$NL" 2>/dev/null
  [ -e "${C0:-/dev/null}/cur_state" ] && echo 0 > "$C0/cur_state" 2>/dev/null
  [ -e "${C1:-/dev/null}/cur_state" ] && echo 0 > "$C1/cur_state" 2>/dev/null
  [ -e "$BO" ] && echo 1 > "$BO" 2>/dev/null
  [ -n "${GPU:-}" ] && [ -e "$GPU/cur_state" ] && echo 0 > "$GPU/cur_state" 2>/dev/null
}

printf '模块: %s (%s)\n' "$(sed -n 's/^version=//p' "$MODDIR/module.prop")" "$MODDIR"
printf '隔离 DATA: %s\n' "$T/data"

# ---------- 准备：停真实守护，清节点 ----------
sect "0. 准备"
REALPID=$(cat /data/adb/xiaomi_charge_thermal/engine.pid 2>/dev/null)
[ -n "$REALPID" ] && kill "$REALPID" 2>/dev/null
sleep 4
printf '  真实守护已停（原 pid=%s）\n' "${REALPID:-无}"
restore; sleep 2
snap

rm -rf "$T"; mkdir -p "$T/data"

# ---------- 1. ENABLE=0 不动作 ----------
sect "1. ENABLE=0 应完全不动作"
wconf "300:3187200/4262400" 0 480 1
sed -i 's/^ENABLE=1/ENABLE=0/' "$T/data/config.conf"
start_daemon; sleep 12
if [ "$(cat $NL)" = 0 ] && [ "$(cat $C0/cur_state)" = 0 ]; then
  ok "节点未被改动"
else
  bad "ENABLE=0 时仍在写节点"; snap
fi
stop_daemon

# ---------- 2. 未过热 → nolimit ----------
sect "2. 体感低于首档 → nolimit 不设上限"
wconf "500:1900800/2668800" 0 480 1
start_daemon; sleep 14
if [ "$(cat $NL)" = 51000 ] && grep -q 'nolimit no-cap' "$T/data/engine.log" 2>/dev/null; then
  ok "nolimit 档生效"
else
  bad "未进入 nolimit 档"; tail -3 "$T/data/engine.log" 2>/dev/null | sed 's/^/       /'
fi
stop_daemon

# ---------- 3. 命中档位 → 写入对应 state ----------
sect "3. 命中档位 → 双簇各自写入"
wconf "300:3187200/4262400 450:1900800/2668800" 0 480 1
start_daemon; sleep 14
grep -q 'runtime: cap p0=3187200' "$T/data/engine.log" 2>/dev/null \
  && ok "命中 300 档（p0=3187200）" || { bad "未命中 300 档"; tail -3 "$T/data/engine.log" | sed 's/^/       /'; }
if [ "$(cat $C0/cur_state)" = 4 ] && [ "$(cat $C1/cur_state)" = 4 ]; then
  ok "两簇写入 state=4"
else
  bad "state 不符（c0=$(cat $C0/cur_state) c1=$(cat $C1/cur_state)，期望 4/4）"
fi
stop_daemon

# ---------- 4. withdraw 交还原厂 ----------
sect "4. RUNTIME_WITHDRAW 触发 → 交还原厂"
# 阈值取 300(30.0°C)：低于常温体感，确保必然触发交还
wconf "300:3187200/4262400" 300 480 1
start_daemon; sleep 14
if [ "$(cat $NL)" = 0 ] && [ "$(cat $C0/cur_state)" = 0 ]; then
  ok "已交还（nolimit=0, cdev 归零）"
else
  bad "未交还"; snap
fi
stop_daemon

# ---------- 5. boost 开关 + 外部改写纠正 ----------
sect "5. BOOST_ENABLE=0：写入并被纠正"
wconf "420:3187200/4262400" 0 480 0
start_daemon; sleep 14
[ "$(cat $BO)" = 0 ] && ok "boost 已关闭" || bad "boost 未关闭（=$(cat $BO)）"
echo 1 > "$BO" 2>/dev/null; sleep 6
[ "$(cat $BO)" = 0 ] && ok "外部改写后被纠正回 0" || bad "外部改写未被纠正"
stop_daemon
sleep 4
[ "$(cat $BO)" = 1 ] && ok "退出时还原为 1" || bad "退出未还原（=$(cat $BO)）"

# ---------- 5b. BOOST_ENABLE=1 时外部改 boost ----------
sect "5b. BOOST_ENABLE=1：外部把 boost 置 0 应被校核纠正"
wconf "300:3187200/4262400" 0 480 1
start_daemon; sleep 14
echo 0 > "$BO" 2>/dev/null; sleep 6
[ "$(cat $BO)" = 1 ] && ok "外部置 0 后被纠正回 1" || bad "未被纠正（=$(cat $BO)）"
stop_daemon

# ---------- 6. 保险丝 ----------
sect "6. 保险丝触发 → 撤销曲线"
wconf "300:3187200/4262400" 0 200 1
start_daemon; sleep 14
if grep -q 'fuse trip' "$T/data/engine.log" 2>/dev/null && [ "$(cat $NL)" = 0 ]; then
  ok "保险丝触发且曲线已撤销"
else
  bad "保险丝未按预期触发"; tail -3 "$T/data/engine.log" | sed 's/^/       /'
fi
stop_daemon

# ---------- 7. 单实例锁 ----------
sect "7. 并发 5 个实例 → 收敛为 1"
wconf "300:3187200/4262400" 0 480 1
for i in 1 2 3 4 5; do start_daemon; done
sleep 16
N=$(count_iso)
[ "$N" = 1 ] && ok "单实例（1 个）" || bad "出现 $N 个实例"
stop_daemon

# ---------- 8. 陈旧锁接管 ----------
sect "8. 陈旧锁（PID 非 run.sh）→ 应接管"
wconf "300:3187200/4262400" 0 480 1
stop_daemon                     # 确保无残留实例
rm -rf "$T/data/engine.log"     # 清日志，只看本节
mkdir -p "$T/data/daemon.lock"; echo 1 > "$T/data/daemon.lock/pid"
start_daemon; sleep 14
if grep -qE 'stale lock|another instance' "$T/data/engine.log" 2>/dev/null; then
  if grep -q 'stale lock' "$T/data/engine.log"; then
    ok "识别为陈旧锁并接管"
  else
    bad "误判为存活实例（未校验 cmdline？）"
  fi
else
  bad "无相关日志"; tail -3 "$T/data/engine.log" 2>/dev/null | sed 's/^/       /'
fi
stop_daemon

# ---------- 9. GPU 曲线 ----------
sect "9. GPU 曲线（GPU_ENABLE=1）"
if [ -z "$GPU" ]; then
  bad "未找到 GPU 冷却设备，跳过"
else
  # 30°C 处限到 578MHz —— 体感远高于 30，应必定命中；578MHz 是降序表第 8 档
  wconf "300:3187200/4262400" 0 480 1 "300:578000000"
  start_daemon; sleep 16
  hit=0; i=0
  while [ $i -lt 10 ]; do
    [ "$(cat "$GPU/cur_state" 2>/dev/null)" = 8 ] && { hit=1; break; }
    sleep 1; i=$((i+1))
  done
  [ "$hit" = 1 ] && ok "GPU 上限已作用于 state 8（578MHz）" || bad "10 次采样未见 state 8（现值=$(cat "$GPU/cur_state" 2>/dev/null)）"
  echo 0 > "$GPU/cur_state" 2>/dev/null; sleep 8
  re=0; i=0
  while [ $i -lt 10 ]; do
    [ "$(cat "$GPU/cur_state" 2>/dev/null)" = 8 ] && { re=1; break; }
    sleep 1; i=$((i+1))
  done
  [ "$re" = 1 ] && ok "被外部改回后由守护重写" || bad "未重写（=$(cat "$GPU/cur_state" 2>/dev/null)）"
  stop_daemon; sleep 4
  # 不能断言 cdev 的具体值：它是【共享节点】，原厂 mi_thermald 会立刻按体感改写它
  # （实测退出后 4 秒内就被写成 4）。只能断言"模块不再把它写回我们设的 8"。
  g8=0; i=0
  while [ $i -lt 5 ]; do
    [ "$(cat "$GPU/cur_state" 2>/dev/null)" = 8 ] && g8=$((g8+1))
    sleep 1; i=$((i+1))
  done
  [ "$g8" = 0 ] && ok "退出后模块不再施加（5 次采样均未回到 state 8）" \
                || bad "退出后仍被写回 state 8（命中 $g8/5 次）"
fi

# ---------- 9b. tdie 保险丝只撤充电、保留 CPU 曲线 ----------
# 由来：tdie 是充电泵温度，由充电加热，与 CPU 无关。旧逻辑跳闸时把 CPU 曲线
# 一并撤掉 -> CPU 落工厂表（实测 1.3~1.7GHz），使"充电时跑高负载"不可能。
sect "9b. tdie 跳闸只撤充电（CPU 曲线保留）"
wconf "300:3187200/4262400" 0 900 1
# 把 tdie 保险丝压到极低，保证必然触发
sed -i 's/^TDIE_FUSE=.*/TDIE_FUSE=1/' "$T/data/config.conf" 2>/dev/null
start_daemon; sleep 16
TD=$(grep -a '^tdie=' "$T/data/state.txt" 2>/dev/null | cut -d= -f2)
SRC=$(grep -a '^trip_src=' "$T/data/state.txt" 2>/dev/null | cut -d= -f2)
if grep -q 'charge only (cpu/gpu curve kept)' "$T/data/engine.log" 2>/dev/null; then
  ok "tdie 跳闸按「只撤充电」处理"
else
  bad "未走 tdie 专用分支"; tail -3 "$T/data/engine.log" | sed 's/^/       /'
fi
# CPU 曲线应仍在：nolimit 应为 51000（而非 0）
if [ "$(cat $NL 2>/dev/null)" = "51000" ]; then
  ok "CPU 曲线保留（nolimit=51000，未被撤销）"
else
  bad "CPU 曲线被误撤（nolimit=$(cat $NL 2>/dev/null)）"
fi
stop_daemon

# ---------- 10. ctl.sh 曲线的格式校验 ----------
# 由来：v2.0.6 引入双簇格式 温度:p0/p6 后，rt-curve 的校验仍只允许 数字/冒号/空格，
# 于是 WebUI「保存运行曲线」对任何带 / 的曲线都返回 1（页面只显示「退出码 1」）。
# 这个缺陷活了 v2.0.6、v2.0.7 两个版本，因为离线测试没覆盖 ctl.sh 的参数校验。
sect "10. ctl.sh 曲线校验（双簇必须可存）"
# 关键：必须带 XTC_DATA 指向隔离目录。
# ctl.sh 的 DATA 默认是【真实】数据目录，漏传会把用户真实 config.conf 覆盖掉
# （本节最初就是这样把线上运行/充电/GPU 三条曲线全冲掉的）。
CTL="$MODDIR/ctl.sh"
ctl(){ XTC_DATA="$T/data" sh "$CTL" "$@"; }
t_ok(){ lbl=$1; shift; [ "$(ctl "$@" >/dev/null 2>&1; echo $?)" = 0 ] && ok "$lbl" || bad "应接受却被拒: $*"; }
t_no(){ lbl=$1; shift; [ "$(ctl "$@" >/dev/null 2>&1; echo $?)" != 0 ] && ok "$lbl" || bad "应拒绝却接受: $*"; }
t_ok  "rt-curve 双簇"        rt-curve "480:3302400/4339200 510:2745600/3974400"
t_ok  "rt-curve 单簇"        rt-curve "480:3302400"
t_ok  "rt-curve 不限制档"    rt-curve "480:3302400/4339200 570:0"
t_ok  "ch-curve"             ch-curve "430:18400 480:0"
t_ok  "gpu-curve"            gpu-curve "450:1000000000 480:826000000"
t_no  "rt-curve 垃圾"        rt-curve "abc"
t_no  "rt-curve 注入"        rt-curve "480:1; rm -rf /"
t_no  "gpu-curve 不该有斜杠" gpu-curve "450:1000000000/826000000"
# 兜底自检：本节结束时隔离配置里应确实被改写过（证明走的是隔离目录）
if grep -q '^RUNTIME_CURVE=480:3302400/4339200 570:0' "$T/data/config.conf" 2>/dev/null; then
  ok "写入落在隔离配置上（未触碰真实 config.conf）"
else
  bad "隔离配置未见改动 —— 可能又写到了真实目录"
fi

# ---------- 收尾 ----------
sect "收尾"
restore; sleep 2
snap
if [ "$KEEP" = 0 ]; then rm -rf "$T"; printf '  隔离目录已清\n'; else printf '  保留 %s\n' "$T"; fi
# 恢复真实守护（用 REAL_MODDIR，不是可能被覆盖成测试副本的 MODDIR）
setsid sh "$REAL_MODDIR/run.sh" >/dev/null 2>&1 </dev/null &
sleep 12
printf '  真实守护已重启: %s\n' "$(sh "$REAL_MODDIR/ctl.sh" alive 2>/dev/null)"

printf '\n结果: %d 通过, %d 失败\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ] || exit 1
