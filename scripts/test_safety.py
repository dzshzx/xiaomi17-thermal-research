#!/usr/bin/env python3
"""Extract real shell branches and test against temporary files; never touch sysfs."""
from pathlib import Path
import subprocess,tempfile
import re, os, runpy, contextlib, io, zipfile
src=Path(__file__).resolve().parents[1].joinpath("module/v2/run.sh").read_text()
def between(a,b): return src.split(a,1)[1].split(b,1)[0]+"\n"
def function(name):
    m=re.search(r"^"+name+r"\(\).*?^}\n", src, re.M|re.S)
    assert m, name
    return m.group(0)
funcs=between("read_temp()", "# ============ 启动")
funcs="read_temp()"+funcs+function("cleanup")+function("load_conf")
charge=between("# ---- ③ 充电侧曲线 ----", "# ---- ④ 状态文件")
state=between("# ---- ⑤ 状态机 ----", "\ndone")
gpu=between("# ---- ②b GPU 上限曲线", "# ---- ③ 充电侧曲线")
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
("限流写失败", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=460; CHARGE_CURVE="450:5000"; CHARGE_CLAMP=0; VOTE_WARNED=0; rm "$VOTE/force_val"; mkdir "$VOTE/force_val"; echo 1 > "$WTR"\n'+charge+'rmdir "$VOTE/force_val"; echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=0 CH_MODE=original"),
("电池读数缺失恢复原厂", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=""; echo 1 > "$WTR"\n'+charge+'echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=0 CH_MODE=original"),
("启动武装不提前放行", 'ENABLE=1; CHARGE_ENABLE=0; state=IDLE; CH_MODE=original\n'+state+'echo "WTR=$(cat "$WTR") mode=$state"', "WTR=0 mode=ARMED"),
("台账晚挂载恢复限流", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=460; CHARGE_CURVE="450:5000"; CHARGE_CLAMP=0; VOTE_WARNED=0; NEXT_VOTE=$VOTE; VOTE=""; find_vote() { echo "$NEXT_VOTE"; }\n'+charge+'echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=0 CH_MODE=limit:5000"),
("电池跳闸撤回GPU", 'ENABLE=1; GPU_ENABLE=1; RT_ALLOW=0; state=TRIPPED; TRIP_SRC=batt; GPU_ACTIVE=1; GPU_DESC=cap; GPU_LAST=cap\n'+gpu+'echo "GPU_ACTIVE=$GPU_ACTIVE GPU_DESC=$GPU_DESC"', "GPU_ACTIVE=0 GPU_DESC=off"),
("充电绕过正向对照", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=original; T=350; CHARGE_CURVE="450:5000"\n'+charge+'echo "WTR=$(cat "$WTR") CH_MODE=$CH_MODE"', "WTR=1 CH_MODE=bypass"),
]
cases += [
("GPU删键后重载默认值", 'CONF="$WTR.conf"; echo "ENABLE=1" > "$CONF"; GPU_ENABLE=1; GPU_CURVE="550:0"; GPU_WITHDRAW=580; load_conf; echo "GPU=$GPU_ENABLE CURVE=$GPU_CURVE WITHDRAW=$GPU_WITHDRAW"', "GPU=0 CURVE= WITHDRAW=0"),
("充电回差：越过台阶后回落不立即放宽", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; CHARGE_CURVE="430:15000 440:8000"; CHARGE_CLAMP=0; CHARGE_HYST=10; VOTE_WARNED=0\n'+'T=441\n'+charge+'T=436\n'+charge+'a=$(cat "$VOTE/force_val")\nT=429\n'+charge+'echo "a=$a b=$(cat "$VOTE/force_val") MODE=$CH_MODE"', "a=8000 b=15000 MODE=limit:15000"),
("充电回差：升温立即收紧", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; CHARGE_CURVE="430:15000 440:8000"; CHARGE_CLAMP=0; CHARGE_HYST=10; VOTE_WARNED=0\n'+'T=435\n'+charge+'T=440\n'+charge+'echo "F=$(cat "$VOTE/force_val")"', "F=8000"),
("充电回差：低于首档减回差才放行", 'ENABLE=1; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; CHARGE_CURVE="430:15000"; CHARGE_CLAMP=0; CHARGE_HYST=10; VOTE_WARNED=0\n'+'T=431\n'+charge+'T=425\n'+charge+'a=$CH_MODE\nT=419\n'+charge+'echo "$a $CH_MODE WTR=$(cat "$WTR")"', "limit:15000 bypass WTR=1"),
("恢复失败不报原厂成功", 'ENABLE=0; CHARGE_ENABLE=1; state=ARMED; CH_MODE=bypass; T=350; BOOST_ACTIVE=0; rm "$WTR"; mkdir "$WTR"\n'+charge+state+'rmdir "$WTR"; echo "CH_MODE=$CH_MODE"', "CH_MODE=error"),
]
export=[]
failures=0
with tempfile.TemporaryDirectory(prefix="xtc_audit_") as d:
 for name,body,expected in cases:
  root=Path(d)
  for sub in ("vote","cpu0","cpu1","gpu"): (root/sub).mkdir(exist_ok=True)
  for f in ("wtr","nl","boost","vote/force_active","vote/force_val","vote/status","cpu0/cur_state","cpu1/cur_state","gpu/cur_state"): (root/f).write_text("0\n")
  setup=f'WTR="{d}/wtr"; NLIMIT="{d}/nl"; BOOSTF="{d}/boost"; VOTE="{d}/vote"; CD_L0="{d}/cpu0"; CD_L1="{d}/cpu1"; CD_GPU="{d}/gpu"; RT_ALLOW=1; RUNTIME_TRIGGER=51000; find_vote() {{ [ -n "$VOTE" ] && [ -r "$VOTE/status" ] && printf "%s\\n" "$VOTE"; }}; log() {{ :; }}\n'
  if os.environ.get("EXPORT_SHELL"):
   import shlex
   portable=(funcs+setup+body).replace(d, "${D}")
   fixture='D=$(mktemp -d "${TMPDIR:-/data/local/tmp}/xtc_test.XXXXXX") || exit 1\ntrap \'rm -rf "$D"\' EXIT\nmkdir "$D/vote" "$D/cpu0" "$D/cpu1" "$D/gpu"\n'
   fixture+='for f in wtr nl boost vote/status vote/force_val vote/force_active cpu0/cur_state cpu1/cur_state gpu/cur_state; do echo 0 > "$D/$f"; done\n'
   export.append('actual=$(\n'+fixture+portable+'\n)\nif [ "$actual" = '+shlex.quote(expected)+' ]; then echo '+shlex.quote('PASS '+name)+'; else echo '+shlex.quote('FAIL '+name)+': "$actual"; failed=$((failed+1)); fi\n')
  r=subprocess.run([os.environ.get("TEST_SHELL", "sh")],input=funcs+setup+body,text=True,capture_output=True)
  actual=r.stdout.strip()
  failures += int(actual != expected or r.returncode != 0)
  print(f"{name}: {'PASS' if actual==expected and r.returncode==0 else 'FAIL'}\n  expected: {expected}\n  actual:   {actual}")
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
print(f"SUMMARY: {len(cases)+1-failures} PASS, {failures} FAIL")
raise SystemExit(1 if failures else 0)
