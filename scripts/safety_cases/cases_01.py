"""用例第一段：基础充电/GPU 分支、配置加载与安装器（F1、R2）、CPU 交还（R4、N1）、零值末档（N5）、ctl fuse（N4）与 set_kv。"""
import re
from .fixture import charge, state, gpu, runtime, fuse, install, CTL, CTLSRC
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
cases += [
("ctl fuse 无配置文件返回失败", CTL+'o=$(sh "$MODSRC/ctl.sh" fuse 500 900 2>&1); echo "rc=$? conf=$([ -f "$XTC_DATA/config.conf" ] && echo y || echo n) ok=$(echo "$o" | grep -c ^OK)"', "rc=1 conf=n ok=0"),
("ctl fuse 正常写入", CTL+'printf "FUSE_TEMP=480\\nTDIE_FUSE=850\\n" > "$XTC_DATA/config.conf"; sh "$MODSRC/ctl.sh" fuse 500 900 >/dev/null; r=$?; echo "rc=$r" $(grep -E "^(FUSE_TEMP|TDIE_FUSE)=" "$XTC_DATA/config.conf")', "rc=0 FUSE_TEMP=500 TDIE_FUSE=900"),
("ctl fuse 非数字拒绝", CTL+'printf "FUSE_TEMP=480\\n" > "$XTC_DATA/config.conf"; sh "$MODSRC/ctl.sh" fuse 50x 900 >/dev/null 2>&1; echo "rc=$? $(cat "$XTC_DATA/config.conf")"', "rc=1 FUSE_TEMP=480"),
]
# 复审文字项：set_kv 临时文件建不出（文件名超长）时返回 1，不让 dash 直接退出
SETKV=(re.search(r"^_ws=.*\n", CTLSRC, re.M).group(0)+re.search(r"^line_key\(\).*?^}\n", CTLSRC, re.M|re.S).group(0)
       +re.search(r"^set_kv\(\).*?^}\n", CTLSRC, re.M|re.S).group(0))
LONG="c"*248
cases += [
("set_kv 临时文件失败返回 1", 'mkdir -p "$WTR.k"; CONF="$WTR.k/'+LONG+'"; echo K=1 > "$CONF"\n'+SETKV+'set_kv K 2; echo "rc=$? $(cat "$CONF") tmp=$(ls "$WTR.k" | wc -l | tr -d \' \')"', "rc=1 K=1 tmp=1"),
]
