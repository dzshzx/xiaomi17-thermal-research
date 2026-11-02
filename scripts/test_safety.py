#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Extract real shell branches and test against temporary files; never touch sysfs."""
from pathlib import Path
import subprocess,tempfile
import os, runpy, contextlib, io, zipfile, shutil, time
# 夹具与用例表见同目录 safety_cases/（按原顺序分两段，用例之间共用临时目录）
from safety_cases.fixture import TJL, between, funcs, MOD
from safety_cases import cases_01, cases_02
cases=cases_01.cases+cases_02.cases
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
 with contextlib.redirect_stdout(io.StringIO()): build["main"](["--module-dir", "module/v2"])   # 本测试针对冻结的 shell 回退版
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
def _restart_ctl(mode, b):
  """测试副本的 ctl.sh：stuck 时换上补报僵尸 PID 的 daemon_pids，并把 sleep 转到替身。"""
  ctl=(MOD/"ctl.sh").read_text()
  if mode=="stuck":
    assert ctl.count("\ndaemon_pids() {")==1
    ctl=ctl.replace("\ndaemon_pids() {", "\ndaemon_pids() {\n  _o=$(_dp_real); [ -n \"$_o\" ] && echo \"$_o\"\n  [ -f \"$XTC_TEST_STUCK\" ] && { _sp=$(cat \"$XTC_TEST_STUCK\"); case \" $(echo $_o) \" in *\" $_sp \"*) ;; *) echo \"$_sp\" ;; esac; }\n  return 0\n}\n_dp_real() {")
  # busybox ash 的 sleep 是内建，不查 PATH：测试副本里用函数（优先于内建）转到下面的替身
  _first, _rest = ctl.split("\n", 1)
  return _first + f'\nsleep() {{ "{b}/sleep" "$@"; }}\n' + _rest
def _write_restart_fixture(mode, t, m, data, b):
  """写 ctl.sh/run.sh 副本、替身 sleep 与 XTC_SYSROOT 下的节点；返回 (sysroot, thermal_message 目录, vote 目录)。"""
  m.joinpath("ctl.sh").write_text(_restart_ctl(mode, b))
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
  if mode=="concurrent": (t/"hook").write_text("")
  if mode=="orphan": (t/"ohook").write_text("")
  return sr, tmsg, vote
def _restart_alive(m):
  """/proc 中命令行含本次临时目录 run.sh 的 PID。"""
  out=[]
  for q in Path("/proc").iterdir():
    if q.name.isdigit():
      try: c=(q/"cmdline").read_bytes().replace(b"\0", b" ").decode()
      except OSError: continue
      if f"{m}/run.sh" in c: out.append(int(q.name))
  return out
def _restart_orphan(t):
  p=t/"orphan.pid"
  return int(p.read_text()) if p.exists() and p.read_text().strip() else None
def _start_old_daemon(m, data):
  """起被强杀的旧守护，等它写入 engine.pid。"""
  d0=subprocess.Popen(["sh", str(m/"run.sh")], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
  for _ in range(100):
    if (data/"engine.pid").exists() and (data/"engine.pid").read_text().strip()==str(d0.pid): break
    time.sleep(0.05)
  return d0
def _restart_summary(mode, r, t, m, data, tmsg, vote):
  pids=[q for q in _restart_alive(m) if q!=_restart_orphan(t)]; lp=(data/"daemon.lock/pid").read_text().strip() if (data/"daemon.lock/pid").exists() else ""
  return (f"rc={r.returncode} alive={len(pids)} lock_ok={'y' if pids and lp==str(pids[0]) else 'n'} "
          f"nl={(tmsg/'cpu_nolimit_temp').read_text().strip()} dtj={(tmsg/'dynamic_tj').read_text().strip()} fa={(vote/'force_active').read_text().strip()} "
          f"restored={'y' if '已撤销' in r.stdout else 'n'} started={'y' if 'restarted' in r.stdout else 'n'}"
          +(f" orphan_alive={'y' if _restart_orphan(t) in _restart_alive(m) else 'n'}" if mode=="orphan" else ""))
def restart_race(mode):
  with tempfile.TemporaryDirectory(prefix="xtc_restart_") as d:
    t=Path(d); m=t/"mod"; m.mkdir(); data=t/"data"; data.mkdir(); b=t/"bin"; b.mkdir()
    sr, tmsg, vote = _write_restart_fixture(mode, t, m, data, b)
    d0=_start_old_daemon(m, data)
    (t/"d0").write_text(f"{d0.pid}\n")
    env=dict(os.environ, PATH=f"{b}:{os.environ['PATH']}", XTC_DATA=str(data), XTC_MODDIR=str(m), XTC_SYSROOT=str(sr))
    if mode=="stuck": (t/"stuck").write_text(f"{d0.pid}\n"); env["XTC_TEST_STUCK"]=str(t/"stuck")
    try:
      r=subprocess.run([os.environ.get("TEST_SHELL","sh"), str(m/"ctl.sh"), "restart"], env=env, text=True, capture_output=True, timeout=170)   # 手机上 4 个场景各约 45–105 秒
      d0.wait(timeout=5)
      time.sleep(0.5)
      return _restart_summary(mode, r, t, m, data, tmsg, vote), r.stdout.strip().replace("\n", " / ")
    finally:
      for q in _restart_alive(m): os.kill(q, 9)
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
