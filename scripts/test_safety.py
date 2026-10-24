#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
# ///
"""Extract real shell branches and test against temporary files; never touch sysfs."""
from pathlib import Path
import subprocess,tempfile
import re, os, runpy, contextlib, io, zipfile, shutil, time
TJL=runpy.run_path(str(Path(__file__).with_name("test_tj_layer.py")))
src=TJL["SRC"]   # run.sh 已把 `. "$SELFDIR/<库>"` 原地展开
def between(a,b): return src.split(a,1)[1].split(b,1)[0]+"\n"
function=TJL["fn"]
funcs=between("read_temp()", "# ============ 启动")
funcs="read_temp()"+funcs+function("cleanup")+function("load_conf")+function("dec_norm")+function("tj_conf_check")
charge=between("# ---- ③ 充电侧曲线 ----", "# ---- ④ 状态文件")
state=between("# ---- ⑤ 状态机 ----", "\ndone")
gpu=between("# ---- ②b GPU 上限曲线", "# ---- ③ 充电侧曲线")
runtime=between("# ---- ② 运行侧曲线 ----", "# ---- ②b GPU 上限曲线")
fuse=between("# ---- ① 保险丝（最高优先级） ----", "# ---- ①b boost")
MOD=Path(__file__).resolve().parents[1].joinpath("module/v2")
CUSTOMIZE=MOD.joinpath("customize.sh").read_text()
CDATA="DATA=/data/adb/xiaomi_charge_thermal\n"
assert CDATA in CUSTOMIZE
def install(pre): return pre+'MODPATH="$MODSRC"; INST="$WTR.inst"\n'+CUSTOMIZE.replace(CDATA, 'DATA="$INST"\n')+"\n"
gpu="  RT_ALLOW=1"+between("  RT_ALLOW=1", "  RT_RESULT=")+gpu[gpu.index("\n  if "):]
cases=[
("总开关关闭后的第二轮", "ENABLE=0; CHARGE_ENABLE=1; state=ARMED; CH_MODE=limit:5000; RT_ACTIVE=1; BOOST_ACTIVE=0\n"+charge+state+charge+'echo "WTR=$(cat "$WTR") mode=$state"', "WTR=0 mode=IDLE"),
("充电曲线关闭", "ENABLE=1; CHARGE_ENABLE=0; state=ARMED; CH_MODE=limit:5000\n"+charge+'echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=0 CH_MODE=original"),
("退出清理", 'echo 1 > "$WTR"; cleanup; echo "WTR=$(cat "$WTR")"', "WTR=0"),
("热端回原厂后REASSERT", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=560; CHARGE_CURVE="550:0"; REASSERT=1; last_reassert=0\n'+charge+state+'echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=0 CH_MODE=original"),
("tdie跳闸保留GPU", 'ENABLE=1; GPU_ENABLE=1; state=TRIPPED; TRIP_SRC=tdie; GPU_ACTIVE=1; GPU_DESC=cap; GPU_LAST=cap; GPU_WITHDRAW=0; BODY=400; GPU_CURVE="300:578000000"; CDEV_G0="1200000000 578000000"; echo 1 > "$CD_GPU/cur_state"\n'+gpu+'echo "GPU_ACTIVE=$GPU_ACTIVE GPU_DESC=$GPU_DESC"', "GPU_ACTIVE=1 GPU_DESC=cap 578000000(s1)"),
("GPU零值档", 'ENABLE=1; GPU_ENABLE=1; state=ARMED; GPU_ACTIVE=1; GPU_WITHDRAW=0; BODY=560; GPU_CURVE="200:1200000000 500:1100000000 550:0"; CDEV_G0="1200000000 1100000000 578000000"; GPU_DESC=cap; GPU_LAST=cap\n'+gpu+'echo "GPU_STATE=$(cat "$CD_GPU/cur_state")"', "GPU_STATE=0"),
("投票台账缺失", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=460; CHARGE_CURVE="450:5000"; CHARGE_CLAMP=0; VOTE=""; VOTE_WARNED=0; echo 1 > "$WTR"\n'+charge+'echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=0 CH_MODE=original"),
]
cases += [
("对照：回原厂且未运行REASSERT", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=560; CHARGE_CURVE="550:0"; echo 1 > "$WTR"\n'+charge+'echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=0 CH_MODE=original"),
("对照：ARMED时GPU保留", 'ENABLE=1; GPU_ENABLE=1; state=ARMED; GPU_ACTIVE=1; GPU_DESC=cap; GPU_LAST=cap; GPU_WITHDRAW=0; BODY=400; GPU_CURVE="300:578000000"; CDEV_G0="1200000000 578000000"; echo 1 > "$CD_GPU/cur_state"\n'+gpu+'echo "GPU_ACTIVE=$GPU_ACTIVE GPU_DESC=$GPU_DESC"', "GPU_ACTIVE=1 GPU_DESC=cap 578000000(s1)")
]
cases += [
("限流成功", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=460; CHARGE_CURVE="450:5000"; CHARGE_CLAMP=0; VOTE_WARNED=0\n'+charge+'echo "WTR=$(cat "$WTR") MODE=$CH_MODE FORCE=$(cat "$VOTE/force_val") ACTIVE=$(cat "$VOTE/force_active")"', "WTR=0 MODE=limit:5000 FORCE=5000 ACTIVE=1"),
("限流写失败", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=460; CHARGE_CURVE="450:5000"; CHARGE_CLAMP=0; VOTE_WARNED=0; rm "$VOTE/force_val"; mkdir "$VOTE/force_val"; echo 1 > "$WTR"\n'+charge+'rmdir "$VOTE/force_val"; echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=0 CH_MODE=original", "Is a directory"),
("电池读数缺失恢复原厂", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=""; echo 1 > "$WTR"\n'+charge+'echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=0 CH_MODE=original"),
("启动武装不提前放行", 'ENABLE=1; CHARGE_ENABLE=0; state=IDLE; CH_MODE=original\n'+state+'echo "WTR=$(cat "$WTR") mode=$state"', "WTR=0 mode=ARMED"),
("台账晚挂载恢复限流", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=460; CHARGE_CURVE="450:5000"; CHARGE_CLAMP=0; VOTE_WARNED=0; NEXT_VOTE=$VOTE; VOTE=""; find_vote_v() { VOTE=$NEXT_VOTE; }\n'+charge+'echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=0 CH_MODE=limit:5000"),
("电池跳闸撤回GPU", 'ENABLE=1; GPU_ENABLE=1; RT_ALLOW=0; state=TRIPPED; TRIP_SRC=batt; GPU_ACTIVE=1; GPU_DESC=cap; GPU_LAST=cap\n'+gpu+'echo "GPU_ACTIVE=$GPU_ACTIVE GPU_DESC=$GPU_DESC"', "GPU_ACTIVE=0 GPU_DESC=off"),
("充电绕过正向对照", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=original; T=350; CHARGE_CURVE="450:5000"\n'+charge+'echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=1 CH_MODE=bypass"),
]
cases += [
("GPU删键后重载默认值", 'CONF="$WTR.conf"; echo "ENABLE=1" > "$CONF"; GPU_ENABLE=1; GPU_CURVE="550:0"; GPU_WITHDRAW=580; load_conf; echo "rc=$? GPU=$GPU_ENABLE CURVE=$GPU_CURVE WITHDRAW=$GPU_WITHDRAW"', "rc=0 GPU=0 CURVE= WITHDRAW=0"),
("充电回差：越过台阶后回落不立即放宽", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; CHARGE_CURVE="430:15000 440:8000"; CHARGE_CLAMP=0; CHARGE_HYST=10; VOTE_WARNED=0\n'+'T=441\n'+charge+'T=436\n'+charge+'a=$(cat "$VOTE/force_val")\nT=429\n'+charge+'echo "a=$a b=$(cat "$VOTE/force_val") MODE=$CH_MODE"', "a=8000 b=15000 MODE=limit:15000"),
("充电回差：升温立即收紧", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; CHARGE_CURVE="430:15000 440:8000"; CHARGE_CLAMP=0; CHARGE_HYST=10; VOTE_WARNED=0\n'+'T=435\n'+charge+'T=440\n'+charge+'echo "F=$(cat "$VOTE/force_val")"', "F=8000"),
("充电回差：低于首档减回差才放行", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; CHARGE_CURVE="430:15000"; CHARGE_CLAMP=0; CHARGE_HYST=10; VOTE_WARNED=0\n'+'T=431\n'+charge+'T=425\n'+charge+'a=$CH_MODE\nT=419\n'+charge+'echo "$a $CH_MODE WTR=$(cat "$WTR")"', "limit:15000 bypass WTR=1"),
("恢复失败不报原厂成功", 'ENABLE=0; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=350; BOOST_ACTIVE=0; rm "$WTR"; mkdir "$WTR"\n'+charge+state+'rmdir "$WTR"; echo "CH_MODE=$CH_MODE"', "CH_MODE=error", "Is a directory"),
]
# F1：空值与缺键同为内置默认；安装器写入的默认配置不得覆盖内置曲线；显式值（含 0）保留
LC='load_conf; echo "rc=$? $CHARGE_CURVE|$TDIE_FUSE|$FUSE_TEMP|$RUNTIME_WITHDRAW|$RUNTIME_CURVE|$CHARGE_HYST|$TJ_TARGET"'
DEF='rc=0 400:8000 450:5000 480:0|850|480|570|420:3187200/4262400 460:2745600/3859200 500:2227200/3129600 540:1900800/2880000|10|105000'
cases += [
("空值等同缺键回内置默认", 'CONF="$WTR.conf"; printf "ENABLE=1\\nCHARGE_CURVE=\\nTDIE_FUSE=\\nFUSE_TEMP=\\nRUNTIME_WITHDRAW=\\nRUNTIME_CURVE=\\nCHARGE_HYST=\\nTJ_TARGET=\\n" > "$CONF"; '+LC, DEF),
("缺键回内置默认", 'CONF="$WTR.conf"; echo "ENABLE=1" > "$CONF"; '+LC, DEF),
("显式值保留（含不交还0）", 'CONF="$WTR.conf"; printf "CHARGE_CURVE=400:18400 470:3000\\nTDIE_FUSE=1250\\nFUSE_TEMP=485\\nRUNTIME_WITHDRAW=0\\nRUNTIME_CURVE=200:3628800/4608000\\nCHARGE_HYST=20\\nTJ_TARGET=100000\\n" > "$CONF"; '+LC,
 'rc=0 400:18400 470:3000|1250|485|0|200:3628800/4608000|20|100000'),
("首装默认配置：充电曲线与保护按合同生效", install('')+'CONF="$INST/config.conf"; load_conf\nENABLE=1; state=ARMED; CH_MODE=bypass; T=460; VOTE_WARNED=0\n'+charge+'echo "curve=<$CHARGE_CURVE> tdie=$TDIE_FUSE mode=$CH_MODE FORCE=$(cat "$VOTE/force_val")"',
 "- 已写入默认配置\n- Xiaomi 17 温控模块文件已就位\ncurve=<400:8000 450:5000 480:0> tdie=850 mode=limit:5000 FORCE=5000"),
("首装默认配置：40/45/48°C边界", install('')+'CONF="$INST/config.conf"; load_conf; ENABLE=1; state=ARMED; VOTE_WARNED=0; o=""\nfor T in 399 400 449 450 479 480; do CH_MODE=x; CH_BAND=""\n'+charge+'o="$o $T:$CH_MODE"; done; echo "$o"',
 "- 已写入默认配置\n- Xiaomi 17 温控模块文件已就位\n 399:bypass 400:limit:8000 449:limit:8000 450:limit:5000 479:limit:5000 480:original"),
("升级保留已有配置字节", install('mkdir -p "$WTR.inst"; printf "CHARGE_CURVE=400:18400\\n" > "$WTR.inst/config.conf"; a=$(sha256sum < "$WTR.inst/config.conf")\n')+'[ "$(sha256sum < "$INST/config.conf")" = "$a" ] && echo kept',
 "- 检测到已有配置，保留不动\n- Xiaomi 17 温控模块文件已就位\nkept"),
]
# R2：值首尾空白一律去掉；只剩空白等同缺键；CRLF 行尾不污染数值
cases += [
("仅空白的曲线回内置默认", 'CONF="$WTR.conf"; printf "CHARGE_CURVE=   \\nTDIE_FUSE= \\t\\n" > "$CONF"; load_conf\nENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=x; T=460; VOTE_WARNED=0\n'+charge+'echo "curve=<$CHARGE_CURVE> tdie=$TDIE_FUSE mode=$CH_MODE"',
 "curve=<400:8000 450:5000 480:0> tdie=850 mode=limit:5000"),
("首尾空白去掉、内部保留", 'CONF="$WTR.conf"; printf "  CHARGE_CURVE =  400:8000  450:5000 \\nFUSE_TEMP=485 \\nRUNTIME_WITHDRAW=\\t0\\n" > "$CONF"; load_conf; echo "<$CHARGE_CURVE>|$FUSE_TEMP|$RUNTIME_WITHDRAW"',
 "<400:8000  450:5000>|485|0"),
("CRLF配置行", 'CONF="$WTR.conf"; printf "FUSE_TEMP=485\\r\\nCHARGE_HYST=20\\r\\n" > "$CONF"; load_conf; echo "$FUSE_TEMP|$CHARGE_HYST"', "485|20"),
]
# R4：交还原厂 CPU 限频时 cpu_nolimit_temp 未确认归零，不得记为已交还；下一轮继续撤
RTW='ENABLE=1; RUNTIME_ENABLE=1; state=ARMED; TRIP_SRC=""; RUNTIME_WITHDRAW=570; RUNTIME_CURVE="460:1000"; CDEV_F0="3000 2000 1000"; CDEV_F6="3000 2000 1000"; RT_ACTIVE=0; RT_LAST=""; BODY=470\n'+runtime
NLBAD='rm "$NLIMIT"; mkdir "$NLIMIT"; '
NLOK='rmdir "$NLIMIT"; echo 51000 > "$NLIMIT"\n'
RTE='echo "rt=$RT_ACTIVE desc=$RT_DESC nl=$(cat "$NLIMIT" 2>/dev/null)"'
cases += [
("交还原厂正常对照", RTW+'BODY=600\n'+runtime+RTE, "rt=0 desc=withdrawn nl=0"),
("交还写失败不记已交还", RTW+NLBAD+'BODY=600\n'+runtime+RTE, "rt=0 desc=release_error nl=", "Is a directory"),
("交还写失败恢复后重试成功", RTW+NLBAD+'BODY=600\n'+runtime+NLOK+runtime+RTE, "rt=0 desc=withdrawn nl=0", "Is a directory"),
("关闭运行曲线时写失败后重试", RTW+NLBAD+'RUNTIME_ENABLE=0\n'+runtime+'a=$RT_DESC; '+NLOK+runtime+'printf "%s " "$a"; '+RTE, "release_error rt=0 desc=off nl=0", "Is a directory"),
("持续失败保持待重试", RTW+NLBAD+'BODY=600\n'+runtime+runtime+runtime+'echo "desc=$RT_DESC"', "desc=release_error", "Is a directory"),
]
# N1：交还未确认时只重试 cpu_nolimit_temp，不再反复清零冷却设备（原厂在两轮之间重新限频要保留）
SYS2='echo 2 > "$CD_L0/cur_state"; echo 2 > "$CD_L1/cur_state"\n'
N1OUT='echo "pending=$RT_REL desc=$RT_DESC c0=$(cat "$CD_L0/cur_state") c1=$(cat "$CD_L1/cur_state")"'
cases += [
("交还重试不清零原厂限频（过热交还）", RTW+NLBAD+'BODY=600\n'+runtime+SYS2+runtime+runtime+N1OUT, "pending=1 desc=release_error c0=2 c1=2", "Is a directory"),
("交还重试不清零原厂限频（关闭CPU曲线）", RTW+NLBAD+'RUNTIME_ENABLE=0\n'+runtime+SYS2+runtime+runtime+N1OUT, "pending=1 desc=release_error c0=2 c1=2", "Is a directory"),
("交还重试不清零原厂限频（电池保险丝）", RTW+NLBAD+'state=TRIPPED; TRIP_SRC=batt; RT_ALLOW=0\n'+runtime+SYS2+runtime+runtime+N1OUT, "pending=1 desc=release_error c0=2 c1=2", "Is a directory"),
("首次交还仍清零一次", RTW+NLBAD+'BODY=600\n'+runtime+N1OUT, "pending=1 desc=release_error c0=0 c1=0", "Is a directory"),
("交还重试恢复后重新接管可再写上限", RTW+NLBAD+'BODY=600\n'+runtime+NLOK+'BODY=470\n'+runtime+'echo "rt=$RT_ACTIVE pending=$RT_REL c0=$(cat "$CD_L0/cur_state") nl=$(cat "$NLIMIT")"', "rt=1 pending=0 c0=2 nl=51000", "Is a directory"),
]
# N5：曲线零值末档进入原厂后保留档位记录，降温按回差放宽
CHZ=('ENABLE=1; CHARGE_ENABLE=1; CHARGE_CLAMP=0; state=ARMED; TRIP_SRC=""; FUSE_TEMP=485; TDIE_FUSE=1250; CP=400; CHARGE_HYST=10; VOTE_WARNED=0; CH_MODE=x; o=""\n'
     'for T in 480 479 470 469; do\n'+fuse+charge+'o="$o $T:$CH_MODE"; done; echo $o')
cases += [
("零值末档保留回差", 'CHARGE_CURVE="400:8000 450:5000 480:0"\n'+CHZ, "480:original 479:original 470:original 469:limit:5000"),
("非零末档回差对照", 'CHARGE_CURVE="400:8000 450:5000 480:3000"\n'+CHZ, "480:limit:3000 479:limit:3000 470:limit:3000 469:limit:5000"),
("关闭充电温控仍清档位", 'CHARGE_CURVE="400:8000 450:5000 480:0"; ENABLE=1; CHARGE_ENABLE=1; CHARGE_CLAMP=0; state=ARMED; CHARGE_HYST=10; VOTE_WARNED=0; T=480\n'+charge+'CHARGE_ENABLE=0\n'+charge+'CHARGE_ENABLE=1; T=479\n'+charge+'echo "$CH_MODE"', "limit:5000"),
]
# N4：ctl fuse 任一项写入失败返回非零，不报成功
# XTC_MODDIR 一律指向测试副本：Eta 的 Debian 环境与手机共用 /proc，留默认路径时 restart/alive 会按真实模块路径找到并结束真实守护
CTL='XTC_DATA="$WTR.d"; XTC_MODDIR="$MODSRC"; export XTC_DATA XTC_MODDIR; mkdir -p "$XTC_DATA"; '
cases += [
("ctl fuse 无配置文件返回失败", CTL+'o=$(sh "$MODSRC/ctl.sh" fuse 500 900 2>&1); echo "rc=$? conf=$([ -f "$XTC_DATA/config.conf" ] && echo y || echo n) ok=$(echo "$o" | grep -c ^OK)"', "rc=1 conf=n ok=0"),
("ctl fuse 正常写入", CTL+'printf "FUSE_TEMP=480\\nTDIE_FUSE=850\\n" > "$XTC_DATA/config.conf"; sh "$MODSRC/ctl.sh" fuse 500 900 >/dev/null; r=$?; echo "rc=$r" $(grep -E "^(FUSE_TEMP|TDIE_FUSE)=" "$XTC_DATA/config.conf")', "rc=0 FUSE_TEMP=500 TDIE_FUSE=900"),
("ctl fuse 非数字拒绝", CTL+'printf "FUSE_TEMP=480\\n" > "$XTC_DATA/config.conf"; sh "$MODSRC/ctl.sh" fuse 50x 900 >/dev/null 2>&1; echo "rc=$? $(cat "$XTC_DATA/config.conf")"', "rc=1 FUSE_TEMP=480"),
]
# 复审文字项：set_kv 临时文件建不出（文件名超长）时返回 1，不让 dash 直接退出
CTLSRC=MOD.joinpath("ctl.sh").read_text()
SETKV=(re.search(r"^_ws=.*\n", CTLSRC, re.M).group(0)+re.search(r"^line_key\(\).*?^}\n", CTLSRC, re.M|re.S).group(0)
       +re.search(r"^set_kv\(\).*?^}\n", CTLSRC, re.M|re.S).group(0))
LONG="c"*248
cases += [
("set_kv 临时文件失败返回 1", 'mkdir -p "$WTR.k"; CONF="$WTR.k/'+LONG+'"; echo K=1 > "$CONF"\n'+SETKV+'set_kv K 2; echo "rc=$? $(cat "$CONF") tmp=$(ls "$WTR.k" | wc -l | tr -d \' \')"', "rc=1 K=1 tmp=1"),
]
# F4：CPU 上限写失败、节点缺失或读回不符时，不得保留原厂限频豁免
RT0='ENABLE=1; RUNTIME_ENABLE=1; state=ARMED; TRIP_SRC=""; RUNTIME_WITHDRAW=0; RUNTIME_CURVE="460:1000"; CDEV_F0="3000 2000 1000"; CDEV_F6="3000 2000 1000"; RT_ACTIVE=1; RT_LAST=""; echo 51000 > "$NLIMIT"; '
RTOUT='echo "rt=$RT_ACTIVE desc=$RT_DESC nl=$(cat "$NLIMIT") c0=$(cat "$CD_L0/cur_state" 2>/dev/null) c1=$(cat "$CD_L1/cur_state" 2>/dev/null)"'
RTS='echo "rt=$RT_ACTIVE desc=$RT_DESC nl=$(cat "$NLIMIT")"'
BREAK1='rm "$CD_L1/cur_state"; mkdir "$CD_L1/cur_state"; '
cases += [
("CPU上限正常对照", RT0+'BODY=470\n'+runtime+RTOUT, "rt=1 desc=p0:1000 p6:follow nl=51000 c0=2 c1=2"),
("CPU上限单簇写失败撤豁免", RT0+'BODY=470; '+BREAK1+'\n'+runtime+RTS, "rt=0 desc=error nl=0", "Is a directory"),
("CPU上限双簇写失败撤豁免", RT0+'BODY=470; '+BREAK1+'rm "$CD_L0/cur_state"; mkdir "$CD_L0/cur_state"\n'+runtime+RTS, "rt=0 desc=error nl=0", "Is a directory"),
("CPU上限节点缺失撤豁免", RT0+'BODY=470; CD_L1=""\n'+runtime+RTS, "rt=0 desc=error nl=0"),
("CPU上限读回不符撤豁免", RT0+'BODY=470; rm "$CD_L1/cur_state"; ln -s /dev/null "$CD_L1/cur_state"\n'+runtime+RTS, "rt=0 desc=error nl=0"),
("CPU未过热放开写失败撤豁免", RT0+'BODY=300; '+BREAK1+'\n'+runtime+RTS, "rt=0 desc=error nl=0", "Is a directory"),
("CPU上限故障恢复后重新接管", RT0+'BODY=470; '+BREAK1+'\n'+runtime+'a="$RT_ACTIVE/$(cat "$NLIMIT")"; rmdir "$CD_L1/cur_state"; echo 0 > "$CD_L1/cur_state"\n'+runtime+'printf "%s " "$a"; '+RTOUT,
 "0/0 rt=1 desc=p0:1000 p6:follow nl=51000 c0=2 c1=2", "Is a directory"),
]
# 第五轮 M-2：保险丝、退出清理只清零本模块持有的冷却设备
CD2='echo 2 > "$CD_L0/cur_state"; echo 2 > "$CD_L1/cur_state"; echo 2 > "$CD_GPU/cur_state"\n'
CDOUT='echo "c0=$(cat "$CD_L0/cur_state") c1=$(cat "$CD_L1/cur_state") g=$(cat "$CD_GPU/cur_state") desc=$RT_DESC gdesc=$GPU_DESC nl=$(cat "$NLIMIT")"'
FZ='ENABLE=1; state=ARMED; TRIP_SRC=""; FUSE_TEMP=480; TDIE_FUSE=850; T=490; CP=400; FUSE_CPU_KEEP=0; '
FK='ENABLE=1; state=ARMED; TRIP_SRC=""; FUSE_TEMP=480; TDIE_FUSE=850; T=490; CP=400; FUSE_CPU_KEEP=1; '
LSEL=between("  # ---- ①c 配置层与芯片温度阈值 ----", "  layer_tick")
cases += [
("电池跳闸不清零未持有的冷却设备", FZ+'RT_ACTIVE=0; RT_REL=0; RT_DESC=withdrawn; GPU_ACTIVE=0; GPU_DESC=withdrawn\n'+CD2+fuse+CDOUT, "c0=2 c1=2 g=2 desc=fuse gdesc=off nl=0"),
("电池跳闸交还持有的曲线", FZ+'RT_ACTIVE=1; RT_REL=0; RT_DESC=nolimit; GPU_ACTIVE=1; GPU_DESC=cap; echo 51000 > "$NLIMIT"\n'+CD2+fuse+CDOUT, "c0=0 c1=0 g=0 desc=fuse gdesc=off nl=0"),
("电池跳闸时交还未确认只撤豁免", FZ+'RT_ACTIVE=0; RT_REL=1; RT_DESC=release_error; GPU_ACTIVE=0; GPU_DESC=off; echo 51000 > "$NLIMIT"\n'+CD2+fuse+CDOUT, "c0=2 c1=2 g=2 desc=fuse gdesc=off nl=0"),
# FUSE_CPU_KEEP=1：电池保险丝只交还充电，CPU/GPU 曲线与冷却设备不动；RT_ALLOW 保持；载荷集换回含充电段但保留去 GPU
("电池跳闸只交还充电（FUSE_CPU_KEEP=1）", FK+'RT_ACTIVE=1; RT_REL=0; RT_DESC=nolimit; GPU_ACTIVE=1; GPU_DESC=cap; echo 51000 > "$NLIMIT"; CH_MODE=limit:18400\n'+CD2+fuse+'echo "st=$state src=$TRIP_SRC rt=$RT_ACTIVE $(cat "$CD_L0/cur_state") $(cat "$CD_L1/cur_state") g=$(cat "$CD_GPU/cur_state") gdesc=$GPU_DESC nl=$(cat "$NLIMIT") wtr=$(cat "$WTR")"', "st=TRIPPED src=batt rt=1 2 2 g=2 gdesc=cap nl=51000 wtr=0"),
("电池跳闸后曲线继续允许（FUSE_CPU_KEEP=1）", FK+'state=TRIPPED; TRIP_SRC=batt; RUNTIME_ENABLE=0\n'+runtime+'echo "allow=$RT_ALLOW"', "allow=1"),
("电池跳闸后曲线不允许（FUSE_CPU_KEEP=0）", FZ+'state=TRIPPED; TRIP_SRC=batt; RUNTIME_ENABLE=0\n'+runtime+'echo "allow=$RT_ALLOW"', "allow=0"),
("载荷集选择：正常 nogpu-nochg，保险丝期间换回充电段", 'TJ_LAYER=1; ENABLE=1; GPU_STOCK_OFF=1; CHG_STOCK_OFF=1; FUSE_CPU_KEEP=1; o=""; for st in "ARMED:" "TRIPPED:batt" "TRIPPED:tdie"; do state=${st%%:*}; TRIP_SRC=${st#*:}\n'+LSEL+'o="$o $state/$TRIP_SRC=$_ls"; done; FUSE_CPU_KEEP=0; state=TRIPPED; TRIP_SRC=batt\n'+LSEL+'o="$o keep0=$_ls"; CHG_STOCK_OFF=0; state=ARMED; TRIP_SRC=\'\'\n'+LSEL+'o="$o chg0=$_ls"; GPU_STOCK_OFF=0\n'+LSEL+'echo "${o# } both0=$_ls"', "ARMED/=nogpu-nochg TRIPPED/batt=nogpu TRIPPED/tdie=nogpu keep0=base chg0=nogpu both0=base"),
("退出清理不清零未持有的冷却设备", 'RT_ACTIVE=0; GPU_ACTIVE=0; LAYER=off; echo 51000 > "$NLIMIT"\n'+CD2+'cleanup; '+CDOUT, "c0=2 c1=2 g=2 desc= gdesc= nl=0"),
("退出清理归零持有的冷却设备", 'RT_ACTIVE=1; GPU_ACTIVE=1; LAYER=off\n'+CD2+'cleanup; '+CDOUT, "c0=0 c1=0 g=0 desc= gdesc= nl=0"),
]
# M-3：新实例起步按"交还未确认"处理，上一实例被强杀留下的豁免要撤掉（不碰冷却设备）
INIT=between("hold=0; miss=0\n", "\nwhile :; do")
M3='echo 51000 > "$NLIMIT"\n'+INIT+'state=ARMED; RUNTIME_WITHDRAW=570; RUNTIME_CURVE="460:1000"; CDEV_F0="3000 2000 1000"; CDEV_F6="3000 2000 1000"; RT_LAST=""\n'+CD2
M3OUT='echo "rt=$RT_ACTIVE pending=$RT_REL desc=$RT_DESC nl=$(cat "$NLIMIT") c0=$(cat "$CD_L0/cur_state")"'
cases += [
("强杀残留豁免：运行曲线关闭时撤销", M3+'ENABLE=1; RUNTIME_ENABLE=0; BODY=300\n'+runtime+M3OUT, "rt=0 pending=0 desc=off nl=0 c0=2"),
("强杀残留豁免：交还区内撤销", M3+'ENABLE=1; RUNTIME_ENABLE=1; BODY=600\n'+runtime+M3OUT, "rt=0 pending=0 desc=withdrawn nl=0 c0=2"),
("强杀残留豁免：总开关关闭时撤销", M3+'ENABLE=0; RUNTIME_ENABLE=1; BODY=300\n'+runtime+M3OUT, "rt=0 pending=0 desc=off nl=0 c0=2"),
("新实例正常接管曲线", M3+'ENABLE=1; RUNTIME_ENABLE=1; BODY=470\n'+runtime+M3OUT, "rt=1 pending=0 desc=p0:1000 p6:follow nl=51000 c0=2"),
]
# W4：上限不高于恢复温度时不能"恢复→立即再触发"
RA='REARM_ENABLE=1; REARM_HOLD=4; TDIE_REARM=750; TDIE_FUSE=850; CP=""; hold=0; state=TRIPPED; TRIP_SRC=batt; ENABLE=1\n'
cases += [
("电池上限低于恢复温度时不解除", RA+'FUSE_TEMP=420; REARM_TEMP=430; T=425\n'+state+state+state+'echo "mode=$state"', "mode=TRIPPED"),
("电池低于上限后照常解除", RA+'FUSE_TEMP=420; REARM_TEMP=430; T=415\n'+state+state+state+'echo "mode=$state"', "mode=ARMED"),
("充电芯片上限低于恢复温度时不解除", RA+'TRIP_SRC=tdie; TDIE_FUSE=700; CP=720; FUSE_TEMP=480; REARM_TEMP=430; T=300\n'+state+state+state+'echo "mode=$state"', "mode=TRIPPED"),
]
# 其余：读数白名单、最后一行无换行、前导零、CPU 写入错误不跨轮残留
cases += [
("温度读数只接受可选负号加数字", 'o=""; for v in - 1-2 -5 450 4-; do echo "$v" > "$WTR.t"; o="$o $v:$(read_temp "$WTR.t")"; done; echo "${o# }"', "-: 1-2: -5:-5 450:450 4-:"),
("配置最后一行无换行也生效", 'CONF="$WTR.conf"; printf "FUSE_TEMP=485\\nCHARGE_HYST=20" > "$CONF"; load_conf; echo "$FUSE_TEMP|$CHARGE_HYST"', "485|20"),
("数值前导零按十进制", 'CONF="$WTR.conf"; printf "CHARGE_HYST=08\\nFUSE_TEMP=0485\\nTJ_TARGET=0100000\\nTJ_GUARD=0103000\\n" > "$CONF"; load_conf; echo "$CHARGE_HYST|$FUSE_TEMP|$TJ_TARGET|$TJ_GUARD|$((CHARGE_HYST+1))"', "8|485|100000|103000|9"),
("CPU写入错误在关闭曲线后不残留", 'ENABLE=1; RUNTIME_ENABLE=0; state=ARMED; RT_ACTIVE=0; RT_REL=0; RT_DESC=error; RT_LAST=error; BODY=300\n'+runtime+'echo "desc=$RT_DESC"', "desc=off"),
]
# ctl：键名与换行校验、enable 只认 0/1、restart 找不到 run.sh 返回失败、强杀后撤销残留放宽
RS=re.search(r"^restore_stock\(\).*?^}\n", CTLSRC, re.M|re.S).group(0)
cases += [
("ctl set 拒绝换行与非法键名", CTL+'printf "FUSE_TEMP=480\\n" > "$XTC_DATA/config.conf"; sh "$MODSRC/ctl.sh" set FUSE_TEMP "10\nTDIE_FUSE=900" >/dev/null; a=$?; sh "$MODSRC/ctl.sh" set "fuse x" 1 >/dev/null; b=$?; sh "$MODSRC/ctl.sh" enable yes >/dev/null; c=$?; echo "rc=$a$b$c $(cat "$XTC_DATA/config.conf")"', "rc=111 FUSE_TEMP=480"),
("ctl set 保留无换行的最后一行", CTL+'printf "FUSE_TEMP=480\\nCHARGE_HYST=20" > "$XTC_DATA/config.conf"; sh "$MODSRC/ctl.sh" set FUSE_TEMP 500 >/dev/null; echo "rc=$?" $(cat "$XTC_DATA/config.conf")', "rc=0 FUSE_TEMP=500 CHARGE_HYST=20"),
("ctl set 与守护按同一键名规则（带空格的同名键）", CTL+'printf "FUSE_TEMP=480\\nFUSE_TEMP =500\\n" > "$XTC_DATA/config.conf"; a=$(sh "$MODSRC/ctl.sh" get FUSE_TEMP); sh "$MODSRC/ctl.sh" set FUSE_TEMP 490 >/dev/null; CONF="$XTC_DATA/config.conf"; load_conf; echo "get=$a daemon=$FUSE_TEMP get2=$(sh "$MODSRC/ctl.sh" get FUSE_TEMP)"', "get=500 daemon=490 get2=490"),
("ctl 无参数显示用法", CTL+'sh "$MODSRC/ctl.sh" | head -1; echo "rc=$?"', "用法: sh ctl.sh <命令>\nrc=0"),
("ctl restart 找不到守护脚本返回失败", CTL+'XTC_MODDIR="$WTR.nomod" sh "$MODSRC/ctl.sh" restart; echo "rc=$?"', "run.sh 不存在\nrc=1"),
("强杀后撤销残留放宽", 'STATE="$WTR.state"; echo "layer=active" > "$STATE"; SYS_NL="$NLIMIT"; SYS_DTJ="$WTR.dtj"; SYS_WTR="$WTR"; SYS_BOOST="$BOOSTF"; VOTE_GLOB="$VOTE"\n'
 'echo 51000 > "$NLIMIT"; echo 105000 > "$SYS_DTJ"; echo 1 > "$WTR"; echo 1 > "$VOTE/force_active"; echo 0 > "$BOOSTF"\n'+CD2+RS+'restore_stock; echo "nl=$(cat "$NLIMIT") dtj=$(cat "$SYS_DTJ") wtr=$(cat "$WTR") fa=$(cat "$VOTE/force_active") boost=$(cat "$BOOSTF") c0=$(cat "$CD_L0/cur_state")"',
 "nl=0 dtj=95000 wtr=0 fa=0 boost=1 c0=2"),
("强杀后未接管时不动阈值", 'STATE="$WTR.state"; echo "layer=off" > "$STATE"; SYS_NL="$NLIMIT"; SYS_DTJ="$WTR.dtj"; SYS_WTR="$WTR"; SYS_BOOST="$BOOSTF"; VOTE_GLOB="$VOTE"\n'
 'echo 1095095 > "$SYS_DTJ"\n'+RS+'restore_stock; echo "dtj=$(cat "$SYS_DTJ")"', "dtj=1095095"),
]
# C1 小修：充电器投票按 en 判断；en=1 v=0 交给系统，不再当作"读不到"而不钳位
ADP=lambda line: ('ENABLE=1; CHARGE_ENABLE=1; CHARGE_CLAMP=1; state=ARMED; CH_MODE=bypass; T=460; CHARGE_CURVE="450:9000"; VOTE_WARNED=0\n'
  'printf "curr_max: jeita:\\t\\t\\ten=1 v=8136\\n'+line+'\\n" > "$VOTE/status"; echo 1 > "$WTR"\n')
ADPOUT='echo "mode=$CH_MODE fa=$(cat "$VOTE/force_active") fv=$(cat "$VOTE/force_val") wtr=$(cat "$WTR")"'
cases += [
("充电器投票启用时钳位", ADP('curr_max: adapter:\\t\\t\\ten=1 v=6000')+charge+ADPOUT, "mode=limit:6000 fa=1 fv=6000 wtr=0"),
("充电器投票高于曲线不改曲线值", ADP('curr_max: adapter:\\t\\t\\ten=1 v=24000')+charge+ADPOUT, "mode=limit:9000 fa=1 fv=9000 wtr=0"),
("充电器投票未启用不钳位", ADP('curr_max: adapter:\\t\\t\\ten=0 v=3000')+charge+ADPOUT, "mode=limit:9000 fa=1 fv=9000 wtr=0"),
("充电器投票为0交给系统", ADP('curr_max: adapter:\\t\\t\\ten=1 v=0')+charge+ADPOUT, "mode=original fa=0 fv=0 wtr=0"),
("充电器投票缺失按曲线", ADP('curr_max: channel:\\t\\t\\ten=1 v=18400')+charge+ADPOUT, "mode=limit:9000 fa=1 fv=9000 wtr=0"),
("充电器投票为0后恢复仍按回差", ADP('curr_max: adapter:\\t\\t\\ten=1 v=0')+'CHARGE_CURVE="430:9000 450:5000"; CHARGE_HYST=10\n'+charge
  +'printf "curr_max: adapter:\\t\\t\\ten=1 v=24000\\n" > "$VOTE/status"; T=445\n'+charge+ADPOUT, "mode=limit:5000 fa=1 fv=5000 wtr=0"),
]
# 第六轮 R6-5：配置行原样写回（dash、mksh 的 echo 会解释反斜杠转义）；set 拒绝反斜杠
cases += [
("ctl set 拒绝反斜杠且不注入配置行", CTL+'printf "FUSE_TEMP=480\\nRUNTIME_CURVE=420:1\\n" > "$XTC_DATA/config.conf"; sh "$MODSRC/ctl.sh" set RUNTIME_CURVE \'420:1\\nFUSE_TEMP=900\' >/dev/null; echo "rc=$?" $(cat "$XTC_DATA/config.conf")', "rc=1 FUSE_TEMP=480 RUNTIME_CURVE=420:1"),
("ctl set 原样保留含反斜杠的其余行", CTL+'printf "%s\\n" \'# 说明 \\c 后面的字\' \'NOTE=a\\nb\' "FUSE_TEMP=480" "# 尾行" > "$XTC_DATA/config.conf"; cp "$XTC_DATA/config.conf" "$WTR.before"; sh "$MODSRC/ctl.sh" fuse 500 >/dev/null; r=$?; '
 'sed "s/^FUSE_TEMP=500$/FUSE_TEMP=480/" "$XTC_DATA/config.conf" | cmp -s - "$WTR.before"; echo "rc=$r same=$? $(grep -c ^FUSE_TEMP=500$ "$XTC_DATA/config.conf")"', "rc=0 same=0 1"),
]
# R6-6：ctl get 与守护 load_conf 同一规则：空值跳过，取最后一个非空值
GET=CTL+'CONF="$XTC_DATA/config.conf"; load_conf; echo "get=$(sh "$MODSRC/ctl.sh" get FUSE_TEMP) daemon=$FUSE_TEMP"'
cases += [
("ctl get 跳过模板空键取覆盖值", CTL+'printf "FUSE_TEMP=500\\n# 默认模板\\nFUSE_TEMP=\\n" > "$XTC_DATA/config.conf"; '+GET, "get=500 daemon=500"),
("ctl get 只有注释与空白的值视为空", CTL+'printf "FUSE_TEMP = 500  # 覆盖\\nFUSE_TEMP=   # 留空\\n#FUSE_TEMP=470\\n" > "$XTC_DATA/config.conf"; '+GET, "get=500 daemon=500"),
("ctl get 同名多处取最后一个非空值", CTL+'printf "FUSE_TEMP=500\\nFUSE_TEMP=490\\n" > "$XTC_DATA/config.conf"; '+GET, "get=490 daemon=490"),
("ctl get 全部为空输出空", CTL+'printf "FUSE_TEMP=\\nCHARGE_CURVE= 400:8000  450:5000 \\n" > "$XTC_DATA/config.conf"; echo "<$(sh "$MODSRC/ctl.sh" get FUSE_TEMP)> <$(sh "$MODSRC/ctl.sh" get CHARGE_CURVE)> rc=$?"', "<> <400:8000  450:5000> rc=0"),
]
# WebUI 合同：apply 多键原子写入、defaults 与守护默认同源、snapshot 一次给齐
APPLY=CTL+'printf "ENABLE=1\\nCHARGE_CURVE=420:18400   # old\\nFUSE_TEMP=\\nFUSE_TEMP=485\\n" > "$XTC_DATA/config.conf"; '
cases += [
("ctl apply 任一项非法整批不写", APPLY+'sh "$MODSRC/ctl.sh" apply "CHARGE_CURVE=200:18400" "TJ_TARGET=200000" >/dev/null; echo "rc=$? $(sh "$MODSRC/ctl.sh" get CHARGE_CURVE)"', "rc=1 420:18400"),
("ctl apply 拒绝未知键与重复键", APPLY+'sh "$MODSRC/ctl.sh" apply "FOO=1" >/dev/null; a=$?; sh "$MODSRC/ctl.sh" apply "FUSE_TEMP=490" "FUSE_TEMP=491" >/dev/null; b=$?; echo "rc=$a$b $(sh "$MODSRC/ctl.sh" get FUSE_TEMP)"', "rc=11 485"),
("ctl apply 拒绝注入字符与空充电曲线", APPLY+'sh "$MODSRC/ctl.sh" apply "CHARGE_CURVE=200:18400;rm" >/dev/null; a=$?; sh "$MODSRC/ctl.sh" apply "CHARGE_CURVE=" >/dev/null; b=$?; sh "$MODSRC/ctl.sh" apply "ENABLE=2" >/dev/null; c=$?; echo "rc=$a$b$c"', "rc=111"),
("ctl apply 多键一次写入并读回；同名键全部改写、注释行保留", APPLY+'sh "$MODSRC/ctl.sh" apply "CHARGE_CURVE=200:18400 430:18400" "CHARGE_HYST=40" "FUSE_TEMP=490" "GPU_CURVE=" >/dev/null; r=$?; CONF="$XTC_DATA/config.conf"; load_conf; echo "rc=$r $CHARGE_CURVE|$CHARGE_HYST|$FUSE_TEMP|$GPU_CURVE| $(grep -c "^FUSE_TEMP=490$" "$CONF") $(grep -c "^GPU_CURVE=$" "$CONF")"', "rc=0 200:18400 430:18400|40|490|| 2 1"),
("ctl apply 配置缺失或无参数失败", CTL+'rm -f "$XTC_DATA/config.conf"; sh "$MODSRC/ctl.sh" apply "ENABLE=1" >/dev/null; a=$?; printf "ENABLE=1\\n" > "$XTC_DATA/config.conf"; sh "$MODSRC/ctl.sh" apply >/dev/null; b=$?; echo "rc=$a$b"', "rc=11"),
("ctl defaults 与守护 load_conf 内置默认逐键一致", CTL+'CONF="$XTC_DATA/nonexist.conf"; load_conf; sh "$MODSRC/ctl.sh" defaults | while IFS= read -r l; do k=${l%%=*}; v=${l#*=}; eval "d=\\$$k"; [ "$d" = "$v" ] || echo "DIFF $k ctl=<$v> daemon=<$d>"; done; echo "n=$(sh "$MODSRC/ctl.sh" defaults | wc -l | tr -d \' \')"', "n=31"),
("ctl snapshot 一次给出存活、哈希、状态、生效配置与频率表", APPLY+'printf "ts=1\\nmode=ARMED\\nconf_sha=x\\n" > "$XTC_DATA/state.txt"; o=$(sh "$MODSRC/ctl.sh" snapshot); echo "alive=$(echo "$o" | sed -n s/^meta.alive=//p) st=$(echo "$o" | grep -c ^st\\.) cf=$(echo "$o" | grep -c ^cf\\.) fq=$(echo "$o" | grep -c ^fq\\.) fuse=$(echo "$o" | sed -n s/^cf.FUSE_TEMP=//p)"; echo "$o" | sed -n s/^meta.conf_sha=//p | cut -c1-8 > "$WTR.sha"; sha256sum "$XTC_DATA/config.conf" | cut -c1-8 | cmp -s - "$WTR.sha" && echo sha-match', "alive=0 st=3 cf=31 fq=4 fuse=485\nsha-match"),
]
# TJ_CURVE（芯片温度曲线，实验项）：与机身曲线取较严；回差；无命中不封顶；CPU 传感器取自 discover_tj 建好的 TJ_CPU_ZONES（真实 tj_cpu_max_v）
TJC=('RT_ALLOW=1; ENABLE=1; RUNTIME_ENABLE=1; RUNTIME_WITHDRAW=0; RUNTIME_CURVE="200:3628800/4608000"; CDEV_F0="3628800 3302400 2745600"; CDEV_F6="4608000 3859200 3513600 2745600"; '
     'TJ_CURVE="100000:3628800/3859200 103000:3302400/3513600"; TJ_CURVE_HYST=3000; TJC_TH=0; RT_ACTIVE=0; RT_REL=0; RT_DESC=off; RT_LAST=off; BODY=400; '
     'mkdir -p "$WTR.z/a" "$WTR.z/b"; TJ_CPU_ZONES="$WTR.z/a/temp $WTR.z/b/temp"; '
     'tz() { echo "$1" > "$WTR.z/a/temp"; echo "$2" > "$WTR.z/b/temp"; }\n')
cases += [
("芯片曲线：低温不封顶", TJC+'tz 95000 90000\n'+runtime+'echo "c0=$(cat "$CD_L0/cur_state") c1=$(cat "$CD_L1/cur_state") desc=$RT_DESC th=$TJC_TH"', "c0=0 c1=0 desc=p0:3628800 p6:4608000 th=0"),
("芯片曲线：机身未到档只按芯片曲线", TJC+'BODY=150; tz 100500 0\n'+runtime+'echo "c0=$(cat "$CD_L0/cur_state") c1=$(cat "$CD_L1/cur_state") desc=$RT_DESC"', "c0=0 c1=1 desc=nolimit tj:3628800/3859200@100000"),
("芯片曲线：100°C 第一档", TJC+'tz 100500 90000\n'+runtime+'echo "c0=$(cat "$CD_L0/cur_state") c1=$(cat "$CD_L1/cur_state") th=$TJC_TH"', "c0=0 c1=1 th=100000"),
("芯片曲线：103°C 第二档（性能核触发）", TJC+'tz 99000 103200\n'+runtime+'echo "c0=$(cat "$CD_L0/cur_state") c1=$(cat "$CD_L1/cur_state") th=$TJC_TH"', "c0=1 c1=2 th=103000"),
("芯片曲线：回差内不放宽、回差外放宽", TJC+'tz 103200 0\n'+runtime+'tz 100500 0\n'+runtime+'a="$(cat "$CD_L1/cur_state")@$TJC_TH"; tz 99900 0\n'+runtime+'b="$(cat "$CD_L1/cur_state")@$TJC_TH"; tz 96900 0\n'+runtime+'echo "$a $b $(cat "$CD_L1/cur_state")@$TJC_TH"', "2@103000 1@100000 0@0"),
("芯片曲线与机身曲线取较严", TJC+'RUNTIME_CURVE="200:2745600/4608000"; tz 100500 0\n'+runtime+'echo "c0=$(cat "$CD_L0/cur_state") c1=$(cat "$CD_L1/cur_state")"', "c0=2 c1=1"),
("芯片曲线为空不影响原逻辑", TJC+'TJ_CURVE=""; tz 108000 0\n'+runtime+'echo "c0=$(cat "$CD_L0/cur_state") c1=$(cat "$CD_L1/cur_state") desc=$RT_DESC"', "c0=0 c1=0 desc=p0:3628800 p6:4608000"),
("芯片曲线传感器缺失不封顶", TJC+'TJ_CPU_ZONES=""; '+runtime+'echo "c0=$(cat "$CD_L0/cur_state") c1=$(cat "$CD_L1/cur_state") th=$TJC_TH"', "c0=0 c1=0 th=0"),
("discover_tj 只把 cpu-0/cpu-1 核心分区放进 TJ_CPU_ZONES", 'for n in 0:cpu-0-0-0 1:cpu-1-2-0 2:cpullc-0 3:gpuss-0 4:cpu-hw-trip-0; do mkdir -p "$WTR.tz/thermal_zone${n%%:*}"; echo "${n#*:}" > "$WTR.tz/thermal_zone${n%%:*}/type"; done\n'+function("discover_tj").replace("/sys/class/thermal/thermal_zone*", '"$WTR.tz"/thermal_zone*')+'discover_tj; echo "cpu=$TJ_CPU_ZONES all=$TJ_ZONES" | sed "s#$WTR.tz/##g"', "cpu= thermal_zone0/temp thermal_zone1/temp all= thermal_zone0/temp thermal_zone1/temp thermal_zone2/temp thermal_zone3/temp"),
]
export=[]
failures=0
with tempfile.TemporaryDirectory(prefix="xtc_audit_") as d:
 for case in cases:
  name,body,expected=case[:3]; allow=case[3] if len(case)>3 else None
  root=Path(d)
  shutil.rmtree(root/"wtr.inst", ignore_errors=True); (root/"wtr.conf").unlink(missing_ok=True)
  if (root/"nl").is_dir(): (root/"nl").rmdir()
  for sub in ("cpu0","cpu1"):
   q=root/sub/"cur_state"
   if q.is_symlink(): q.unlink()
   elif q.is_dir(): q.rmdir()
  shutil.rmtree(root/"mod", ignore_errors=True); (root/"mod").mkdir()
  for f in ("customize.sh","config.default.conf","ctl.sh"): shutil.copy(MOD/f, root/"mod"/f)
  for sub in ("vote","cpu0","cpu1","gpu"): (root/sub).mkdir(exist_ok=True)
  for f in ("wtr","nl","boost","vote/force_active","vote/force_val","vote/status","cpu0/cur_state","cpu1/cur_state","gpu/cur_state"): (root/f).write_text("0\n")
  setup=f'MODSRC="{d}/mod"; WTR="{d}/wtr"; NLIMIT="{d}/nl"; BOOSTF="{d}/boost"; VOTE="{d}/vote"; CD_L0="{d}/cpu0"; CD_L1="{d}/cpu1"; CD_GPU="{d}/gpu"; RT_ALLOW=1; RUNTIME_TRIGGER=51000; find_vote_v() {{ [ -n "$VOTE" ] && [ -r "$VOTE/status" ] || VOTE=""; }}; log() {{ :; }}\n'
  if os.environ.get("EXPORT_SHELL"):
   import shlex
   portable=(funcs+setup+body).replace(d, "${D}")
   fixture='D=$(mktemp -d "${TMPDIR:-/data/local/tmp}/xtc_test.XXXXXX") || exit 1\ntrap \'rm -rf "$D"\' EXIT\nmkdir "$D/vote" "$D/cpu0" "$D/cpu1" "$D/gpu"\n'
   fixture+='mkdir "$D/mod"\ncat > "$D/mod/config.default.conf" <<\'XTC_EOF\'\n'+MOD.joinpath("config.default.conf").read_text()+'XTC_EOF\n'
   fixture+='cat > "$D/mod/ctl.sh" <<\'XTC_EOF\'\n'+MOD.joinpath("ctl.sh").read_text()+'XTC_EOF\n'
   fixture+='for f in wtr nl boost vote/status vote/force_val vote/force_active cpu0/cur_state cpu1/cur_state gpu/cur_state; do echo 0 > "$D/$f"; done\n'
   export.append('actual=$(\n'+fixture+portable+'\n)\nif [ "$actual" = '+shlex.quote(expected)+' ]; then echo '+shlex.quote('PASS '+name)+'; else echo '+shlex.quote('FAIL '+name)+': "$actual"; failed=$((failed+1)); fi\n')
  r=subprocess.run([os.environ.get("TEST_SHELL", "sh")],input=funcs+setup+body,text=True,capture_output=True)
  actual=r.stdout.strip()
  # 未声明的 stderr（如命令缺失）一律判失败；故障注入用例须显式声明允许的诊断文本
  err=[l for l in r.stderr.splitlines() if l.strip() and not (allow and allow in l)]
  ok=actual==expected and r.returncode==0 and not err
  failures += int(not ok)
  print(f"{name}: {'PASS' if ok else 'FAIL'}\n  expected: {expected}\n  actual:   {actual}")
  if r.stderr: print("  stderr:",r.stderr.strip())

if os.environ.get("EXPORT_SHELL"):
 Path(os.environ["EXPORT_SHELL"]).write_text('#!/system/bin/sh\nfailed=0\n'+''.join(export)+'echo "failures=$failed"\n[ "$failed" = 0 ]\n')
# Exercise the real packager without writing to module/release.
build=runpy.run_path(str(Path(__file__).with_name("build_module_zip.py")))
with tempfile.TemporaryDirectory(prefix="xtc_package_") as d:
 build["main"].__globals__["OUTDIR"]=d
 with contextlib.redirect_stdout(io.StringIO()): build["main"]()
 with zipfile.ZipFile(next(Path(d).glob("*.zip"))) as z:
  present="gpu_freq_table.conf" in z.namelist()
  failures += int(not present)
  print("GPU table packaged:", "PASS" if present else "FAIL")
  # run.sh 载入的函数库缺一个，守护在非交互 sh 里 `.` 失败即退出：库须全部打进 ZIP
  libs=TJL["SOURCE_RE"].findall(MOD.joinpath("run.sh").read_text())
  missing=[f for f in libs if f not in z.namelist()]
  ok=bool(libs) and not missing
  failures += int(not ok)
  print("run.sh libraries packaged:", "PASS" if ok else "FAIL", libs, "missing:", missing)
# M-1：陈旧锁里的 PID 恰好分给了新守护自己时，按陈旧锁接管而不是自认另一实例退出
LOCKSEG=between('LOCK="$DATA/daemon.lock"\n', '# ============ 默认配置')
with tempfile.TemporaryDirectory(prefix="xtc_lock_") as d:
  m=Path(d)/"mod"; m.mkdir()
  m.joinpath("run.sh").write_text(f'DATA="{d}/data"; mkdir -p "$DATA"; SELFDIR="{m}"; LOCK="$DATA/daemon.lock"; PIDF="$DATA/engine.pid"\n'
    'mkdir -p "$LOCK"; echo $$ > "$LOCK/pid"\n'+LOCKSEG+'echo "acquired=$_acquire pid_ok=$([ "$(cat "$LOCK/pid")" = "$$" ] && echo y)"\n')
  r=subprocess.run([os.environ.get("TEST_SHELL","sh"), str(m/"run.sh")],text=True,capture_output=True)
  ok=r.stdout.strip()=="acquired=1 pid_ok=y" and r.returncode==0
  failures += int(not ok)
  print("陈旧锁PID为自己时接管:", "PASS" if ok else "FAIL", r.stdout.strip(), r.stderr.strip()[:200])
# 第六轮 R6-4：ctl restart 强杀分支。真实 ctl.sh + 用真实锁段的假守护；sleep 换成快速替身（PATH），
# 节点由 XTC_SYSROOT 指向临时目录。只按 /proc 中命令行含本次临时目录的 PID 结束进程。
# mode：plain 无并发；concurrent 强杀等待期间另一次 restart 已起守护（持锁）；
# orphan 等待期间出现命令行相同但不持锁的进程（模拟 run.sh 命令替换留下的孤儿子 shell）；
# stuck 被强杀的守护看似仍存活。离线造不出 SIGKILL 后仍存活的进程（不可中断内核读写），
# 改用替身：测试副本把 ctl.sh 的 daemon_pids 改名为 _dp_real，新的 daemon_pids 在其输出上
# 补报 stuck 文件里的 PID（即已被 kill -9 的旧守护；它是测试进程的子进程，未回收前是空命令行的僵尸），
# 其余代码与真实 ctl.sh 相同。
def restart_race(mode):
  concurrent = mode=="concurrent"
  with tempfile.TemporaryDirectory(prefix="xtc_restart_") as d:
    t=Path(d); m=t/"mod"; m.mkdir(); data=t/"data"; data.mkdir(); b=t/"bin"; b.mkdir()
    ctl=(MOD/"ctl.sh").read_text()
    if mode=="stuck":
      assert ctl.count("\ndaemon_pids() {")==1
      ctl=ctl.replace("\ndaemon_pids() {", "\ndaemon_pids() {\n  _o=$(_dp_real); [ -n \"$_o\" ] && echo \"$_o\"\n  [ -f \"$XTC_TEST_STUCK\" ] && { _sp=$(cat \"$XTC_TEST_STUCK\"); case \" $(echo $_o) \" in *\" $_sp \"*) ;; *) echo \"$_sp\" ;; esac; }\n  return 0\n}\n_dp_real() {")
    # busybox ash 的 sleep 是内建，不查 PATH：测试副本里用函数（优先于内建）转到下面的替身
    _first, _rest = ctl.split("\n", 1)
    ctl = _first + f'\nsleep() {{ "{b}/sleep" "$@"; }}\n' + _rest
    m.joinpath("ctl.sh").write_text(ctl)
    m.joinpath("run.sh").write_text(f'DATA="{data}"; SELFDIR="{m}"; LOCK="$DATA/daemon.lock"; PIDF="$DATA/engine.pid"\n'+LOCKSEG
      +f'if [ -f "{t}/ignore_term" ]; then trap "" TERM; else trap \'rm -rf "$LOCK"; exit 0\' TERM; fi\nwhile :; do /bin/sleep 0.1; done\n')
    # 替身 sleep：一律短睡；ctl 强杀后的 "sleep 2" 期间按需模拟另一次 restart 已起的新守护（等它拿到锁）
    t.joinpath("orphan.sh").write_text(f'echo $$ > "{t}/orphan.pid"\nwhile :; do /bin/sleep 0.1; done\n')
    b.joinpath("sleep").write_text(f'#!/bin/sh\nif [ "$1" = 2 ] && [ -f "{t}/ohook" ]; then rm -f "{t}/ohook"\n'
      f'  setsid sh "{t}/orphan.sh" "{m}/run.sh" >/dev/null 2>&1 </dev/null &\n'
      f'  i=0; while [ $i -lt 100 ] && [ ! -s "{t}/orphan.pid" ]; do /bin/sleep 0.05; i=$((i+1)); done\nfi\n'
      f'if [ "$1" = 2 ] && [ -f "{t}/hook" ]; then rm -f "{t}/hook" "{t}/ignore_term"\n'
      f'  setsid sh "{m}/run.sh" >/dev/null 2>&1 </dev/null &\n'
      f'  i=0; while [ $i -lt 100 ] && [ "$(cat "{data}/engine.pid" 2>/dev/null)" = "$(cat "{t}/d0")" ]; do /bin/sleep 0.05; i=$((i+1)); done\nfi\nexec /bin/sleep 0.05\n')
    b.joinpath("sleep").chmod(0o755)
    sr=t/"sr"; tmsg=sr/"sys/class/thermal/thermal_message"; tmsg.mkdir(parents=True)
    vote=sr/"dev/a/b/business-votable/curr_max"; vote.mkdir(parents=True)
    (tmsg/"cpu_nolimit_temp").write_text("51000\n"); (tmsg/"dynamic_tj").write_text("105000\n"); (vote/"force_active").write_text("1\n")
    (data/"state.txt").write_text("layer=active\n")
    (t/"ignore_term").write_text("")
    if concurrent: (t/"hook").write_text("")
    if mode=="orphan": (t/"ohook").write_text("")
    def alive():
      out=[]
      for q in Path("/proc").iterdir():
        if q.name.isdigit():
          try: c=(q/"cmdline").read_bytes().replace(b"\0", b" ").decode()
          except OSError: continue
          if f"{m}/run.sh" in c: out.append(int(q.name))
      return out
    d0=subprocess.Popen(["sh", str(m/"run.sh")], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
    for _ in range(100):
      if (data/"engine.pid").exists() and (data/"engine.pid").read_text().strip()==str(d0.pid): break
      time.sleep(0.05)
    (t/"d0").write_text(f"{d0.pid}\n")
    env=dict(os.environ, PATH=f"{b}:{os.environ['PATH']}", XTC_DATA=str(data), XTC_MODDIR=str(m), XTC_SYSROOT=str(sr))
    if mode=="stuck": (t/"stuck").write_text(f"{d0.pid}\n"); env["XTC_TEST_STUCK"]=str(t/"stuck")
    orphan=lambda: int((t/"orphan.pid").read_text()) if (t/"orphan.pid").exists() and (t/"orphan.pid").read_text().strip() else None
    try:
      r=subprocess.run([os.environ.get("TEST_SHELL","sh"), str(m/"ctl.sh"), "restart"], env=env, text=True, capture_output=True, timeout=170)   # 手机上 4 个场景各约 45–105 秒
      d0.wait(timeout=5)
      time.sleep(0.5)
      pids=[q for q in alive() if q!=orphan()]; lp=(data/"daemon.lock/pid").read_text().strip() if (data/"daemon.lock/pid").exists() else ""
      res=(f"rc={r.returncode} alive={len(pids)} lock_ok={'y' if pids and lp==str(pids[0]) else 'n'} "
           f"nl={(tmsg/'cpu_nolimit_temp').read_text().strip()} dtj={(tmsg/'dynamic_tj').read_text().strip()} fa={(vote/'force_active').read_text().strip()} "
           f"restored={'y' if '已撤销' in r.stdout else 'n'} started={'y' if 'restarted' in r.stdout else 'n'}"
           +(f" orphan_alive={'y' if orphan() in alive() else 'n'}" if mode=="orphan" else ""))
      return res, r.stdout.strip().replace("\n", " / ")
    finally:
      for q in alive(): os.kill(q, 9)
for name, conc, exp in (("restart 强杀后另一次重启已起守护：不撤销、不并存", "concurrent", "rc=0 alive=1 lock_ok=y nl=51000 dtj=105000 fa=1 restored=n started=y"),
                        ("对照：restart 强杀后撤销放宽并接管陈旧锁", "plain", "rc=0 alive=1 lock_ok=y nl=0 dtj=95000 fa=0 restored=y started=y"),
                        ("restart 强杀后旧守护仍未结束：照样撤销放宽、不起新实例", "stuck", "rc=1 alive=0 lock_ok=n nl=0 dtj=95000 fa=0 restored=y started=n"),
                        ("restart 强杀后只剩不持锁的同名进程：按无新守护撤销并启动", "orphan", "rc=0 alive=1 lock_ok=y nl=0 dtj=95000 fa=0 restored=y started=y orphan_alive=y")):
  res, out = restart_race(conc)
  ok = res==exp
  failures += int(not ok)
  print(f"{name}: {'PASS' if ok else 'FAIL'}\n  expected: {exp}\n  actual:   {res}\n  ctl: {out}")
print(f"SUMMARY: {len(cases)+7-failures} PASS, {failures} FAIL")
raise SystemExit(1 if failures else 0)
