"""从真实守护源码与安装器、ctl.sh 截取被测片段；只读源码，不碰 sysfs。"""
from pathlib import Path
import runpy
SCRIPTS=Path(__file__).resolve().parents[1]
TJL=runpy.run_path(str(SCRIPTS/"test_tj_layer.py"))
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
MOD=SCRIPTS.parent.joinpath("module/v2")
CUSTOMIZE=MOD.joinpath("customize.sh").read_text()
CDATA="DATA=/data/adb/xiaomi_charge_thermal\n"
assert CDATA in CUSTOMIZE
def install(pre): return pre+'MODPATH="$MODSRC"; INST="$WTR.inst"\n'+CUSTOMIZE.replace(CDATA, 'DATA="$INST"\n')+"\n"
gpu="  RT_ALLOW=1"+between("  RT_ALLOW=1", "  RT_RESULT=")+gpu[gpu.index("\n  if "):]
# XTC_MODDIR 一律指向测试副本：Eta 的 Debian 环境与手机共用 /proc，留默认路径时 restart/alive 会按真实模块路径找到并结束真实守护
CTL='XTC_DATA="$WTR.d"; XTC_MODDIR="$MODSRC"; export XTC_DATA XTC_MODDIR; mkdir -p "$XTC_DATA"; '
CTLSRC=MOD.joinpath("ctl.sh").read_text()
