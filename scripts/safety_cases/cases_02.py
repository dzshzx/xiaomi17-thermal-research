"""用例第二段：CPU 上限写入（F4）、保险丝与清理（M-2）、强杀残留（M-3）、恢复条件（W4）、读数与配置细节、ctl 命令、充电器投票（C1）、R6 轮 ctl 修正、WebUI 合同与芯片温度曲线。"""
import re
from .fixture import between, function, charge, state, runtime, fuse, CTL, CTLSRC
cases=[]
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
