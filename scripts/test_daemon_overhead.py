#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
# ///
"""Read-value equivalence, hot-path no-subshell readers and steady-layer batching regression.
Temporary files only.

The steady-path gate limits hash process invocations, not CPU seconds. CPU timing
is device-specific and belongs in the recorded native replay. TEST_SHELL selects
a Linux-compatible shell; Android exports are separately executed in phone paths.
"""
from pathlib import Path
import runpy,subprocess,tempfile,os,json,sys
ROOT=Path(sys.argv[1]) if len(sys.argv)>1 else Path(__file__).resolve().parents[1];t=runpy.run_path(str(ROOT/'scripts/test_tj_layer.py'))
CASES=[]
def case(name,body,expect):CASES.append((name,body,expect))
INIT='layer_sync 1 nogpu-nochg; '
WRAP='''sha256sum() { echo x >> "$D/hash-calls"; case "$1" in -c) echo x >> "$D/batch-calls";; esac; command sha256sum "$@"; }; : > "$D/hash-calls"; : > "$D/batch-calls"; '''
case('steady bounded hashing',INIT+WRAP+'layer_sync 1 nogpu-nochg; n=$(wc -l < "$D/hash-calls"); b=$(wc -l < "$D/batch-calls"); [ "$n" -le 8 ] && [ "$b" = 3 ] && echo bounded', 'bounded')
case('no unnecessary restart',INIT+'r=$(wc -l < "$D/restarts"); layer_sync 1 nogpu-nochg; echo "$LAYER/$LAYER_SET $(( $(wc -l < "$D/restarts")-r ))"','active/nogpu-nochg 0')
case('ROM changed same invocation',INIT+'echo changed > "$D/odm/thermal-normal.conf"; layer_sync 1 nogpu-nochg; echo "$LAYER $(ls "$D/dst" | wc -l)"','skip:odm_mismatch 0')
case('payload corrupt',INIT+'echo changed > "$D/mod/thermal-nogpu-nochg/thermal-normal.conf"; layer_sync 1 nogpu-nochg; echo "$LAYER $(ls "$D/dst" | wc -l)"','skip:payload_corrupt 0')
case('foreign replacement preserved',INIT+'echo outsider > "$D/dst/thermal-normal.conf"; layer_sync 1 nogpu-nochg; echo "$LAYER $(cat "$D/dst/thermal-normal.conf")"','skip:foreign_config outsider')
case('extra foreign file preserved',INIT+'echo outsider > "$D/dst/extra.conf"; layer_sync 1 nogpu-nochg; echo "$LAYER $(cat "$D/dst/extra.conf")"','skip:foreign_config outsider')
case('foreign directory preserved',INIT+'mkdir "$D/dst/extra-dir"; layer_sync 1 nogpu-nochg; echo "$LAYER $([ -d "$D/dst/extra-dir" ] && echo kept)"','skip:foreign_config kept')
case('missing installed file restored',INIT+'rm "$D/dst/thermal-normal.conf"; layer_sync 1 nogpu-nochg; echo "$LAYER $(cat "$D/dst/thermal-normal.conf")"','active layer-normal-nogpu-nochg')
case('batch tool failure falls back',INIT+'sha256sum() { [ "$1" = -c ] && return 1; command sha256sum "$@"; }; layer_sync 1 nogpu-nochg; echo "$LAYER"','active')
case('batch failure must not hide corruption',INIT+'sha256sum() { [ "$1" = -c ] && return 1; command sha256sum "$@"; }; echo changed > "$D/odm/thermal-normal.conf"; layer_sync 1 nogpu-nochg; echo "$LAYER"','skip:odm_mismatch')
case('record write fails on steady path',INIT+'rm "$D/data/layer.manifest"; mkdir "$D/data/layer.manifest"; layer_sync 1 nogpu-nochg; echo "$LAYER"','skip:record_failed')
case('record rename fails on steady path',INIT+'mv() { case "$*" in *layer.manifest*) return 1;; *) command mv "$@";; esac; }; layer_sync 1 nogpu-nochg; echo "$LAYER"','skip:record_failed')
case('old recorded unowned entries pruned',INIT+'echo "gone.conf oldhash oldout" >> "$D/data/layer.manifest"; layer_sync 1 nogpu-nochg; echo "$LAYER $(grep -c gone.conf "$D/data/layer.manifest")"','active 0')
case('historical owned extra preserved in record',INIT+'echo historical > "$D/dst/legacy.conf"; h=$(sha_of "$D/dst/legacy.conf"); echo "legacy.conf oldsrc $h" >> "$D/data/layer.manifest"; layer_sync 1 nogpu-nochg; echo "$LAYER $(grep -c legacy.conf "$D/data/layer.manifest")"','active 1')
case('batch validation not cached across calls',INIT+'layer_sync 1 nogpu-nochg; echo changed > "$D/odm/thermal-camera.conf"; layer_sync 1 nogpu-nochg; echo "$LAYER"','skip:odm_mismatch')
case('pending restart still retried',INIT+'LAYER_RS_TD=1; r=$(wc -l < "$D/restarts"); layer_sync 1 nogpu-nochg; echo "$LAYER $LAYER_RS_TD $(( $(wc -l < "$D/restarts")-r ))"','active 0 1')
case('pending restart failure remains pending',INIT+'LAYER_RS_TD=1; setprop() { :; }; layer_sync 1 nogpu-nochg; echo "$LAYER $LAYER_RS_TD"','active 1')
case('peer conflict checked before batch',INIT+'mkdir "$D/peer"; layer_sync 1 nogpu-nochg; echo "$LAYER"','skip:conflict_eclipse')
case('missing record reconstructed',INIT+'rm "$D/data/layer.manifest"; layer_sync 1 nogpu-nochg; echo "$LAYER $([ -s "$D/data/layer.manifest" ] && echo yes)"','active yes')
case('owned temporary file removed',INIT+'touch "$D/dst/.xtc.test.tmp"; layer_sync 1 nogpu-nochg; echo "$LAYER $([ -e "$D/dst/.xtc.test.tmp" ] && echo bad || echo clean)"','active clean')
case('zero exit without output falls back and detects corruption',INIT+'sha256sum() { [ "$1" = -c ] && return 0; command sha256sum "$@"; }; echo changed > "$D/odm/thermal-normal.conf"; layer_sync 1 nogpu-nochg; echo "$LAYER"','skip:odm_mismatch')
case('partial OK output cannot pass',INIT+'sha256sum() { if [ "$1" = -c ]; then echo "thermal-normal.conf: OK"; return 0; fi; command sha256sum "$@"; }; echo changed > "$D/odm/thermal-camera.conf"; layer_sync 1 nogpu-nochg; echo "$LAYER"','skip:odm_mismatch')
results=[];exports=[]
for name,body,expect in CASES:
 with tempfile.TemporaryDirectory(prefix='xtc_batch_') as d:
  t['fixture'](d);script=t['prelude'](d)+t['FUNCS']+t['tail'](d)+body+'\n'
  r=subprocess.run([os.getenv('TEST_SHELL','sh')],input=script,text=True,capture_output=True,timeout=25)
  actual=r.stdout.strip().splitlines()[-1] if r.stdout.strip() else '';ok=r.returncode==0 and actual==expect
  results.append({'name':name,'ok':ok,'actual':actual,'expected':expect,'stderr':r.stderr[:500]})
  print(('PASS ' if ok else 'FAIL ')+name+': '+repr(actual))
# Use these strict gates to catch skipping all hashes or never reaching the batch path.
# Compare the actual read_value function with cat on fixed regular-file inputs.
values=[b'0', b'1', b'-1', b'35000\n', b'-40000', b'200000', b'', b' ', b'\t123',
        b'a\nb\n', b'123\n456', b'\n123\n\n', b'12\r\n', b'-n', b'-e', b'-E',
        b'--', b'12\\34', b'a\\c', b'000001', b'-0', b'+123', b'name=value',
        b'name=value\nnext=value', b'\r\n', b'18446744073709551616', b'\n',
        b'a\x00b', b'-40000\n', b' 123 \r\n', b'123\n\n456\n', b'0123', b'a\tb',
        '汉字'.encode()]
with tempfile.TemporaryDirectory(prefix='xtc_values_') as temp:
 d=Path(temp); (d/'directory').mkdir()
 import shlex
 for i,v in enumerate(values): (d/str(i)).write_bytes(v)
 for i,name in enumerate([str(x) for x in range(len(values))]+['missing','directory','']):
  p=str(d/name) if name else ''
  script=t['fn']('read_value')+'\nf='+shlex.quote(p)+'''

a=$(cat "$f" 2>/dev/null); ar=$?
b=$(read_value "$f" 2>/dev/null); br=$?
[ "$a:$ar" = "$b:$br" ]
'''
  r=subprocess.run([os.getenv('TEST_SHELL','sh')],input=script,text=True,capture_output=True,timeout=5)
  ok=r.returncode==0; results.append({'name':'read_value '+str(i),'ok':ok,'stderr':r.stderr[:500]})
  print(('PASS ' if ok else 'FAIL ')+'read_value '+str(i))
# ---- 2026-10-20：热路径变量版读取（不经命令替换）与原写法逐例对照 ----
# 旧写法作为参照原样内嵌（它们已从 run.sh 移除）；新函数从 run.sh 截取。全部只用临时文件。
# XTC_EXPORT_DIR/XTC_EXPORT_AS：另把这些对照导出为手机可直接执行的脚本（路径按 AS 改写）。
import re, shlex, random, shutil
SRC=(ROOT/'module/v2/run.sh').read_text(encoding='utf-8')
SH=os.getenv('TEST_SHELL','sh')
EXPORT_DIR=os.getenv('XTC_EXPORT_DIR'); EXPORT_AS=os.getenv('XTC_EXPORT_AS')
exported=[]
def fnsrc(name):
    m=re.search(r'^'+name+r'\(\)[^\n]*\n',SRC,re.M); assert m,name
    if m.group(0).rstrip().endswith('}'): return m.group(0)
    m=re.search(r'^'+name+r'\(\).*?^}\n',SRC,re.M|re.S); assert m,name
    return m.group(0)
def record(name,ok,detail=''):
    results.append({'name':name,'ok':ok,'detail':detail[:800]})
    print(('PASS ' if ok else 'FAIL ')+name+('' if ok else ': '+detail[:400]))
def run_shell(name,script,d,timeout=60):
    r=subprocess.run([SH],input=script,text=True,capture_output=True,timeout=timeout)
    ok=r.returncode==0 and r.stdout.strip().endswith('OK')
    record(name,ok,r.stdout[-400:]+r.stderr[-400:])
    if EXPORT_DIR:
        exported.append((name,script.replace(str(d),EXPORT_AS+'/'+Path(d).name)))
    return ok
OLD_READ_TEMP=r'''old_read_temp() {
  [ -n "$1" ] || return 1
  v=""
  {
    while IFS= read -r _rt_line || [ -n "$_rt_line" ]; do
      v="$v$_rt_line"
    done < "$1"
  } 2>/dev/null || return 1
  case "$v" in *[!0-9-]*) v=$(printf '%s' "$v" | tr -d ' \r\n') ;; esac
  case "$v" in ''|-|*[!0-9-]*|?*-*) return 1 ;; esac
  [ "$v" -lt -40000 ] && return 1
  [ "$v" -gt 200000 ] && return 1
  echo "$v"
}
'''
OLD_ADAPTER=r'''old_adapter_vote() {
  _al=$(grep -m1 '^curr_max: adapter:' "$VOTE/status" 2>/dev/null)
  _ae=$(echo "$_al" | sed -n 's/.*en=\([0-9]*\).*/\1/p')
  _av=$(echo "$_al" | sed -n 's/.*v=\([0-9]*\).*/\1/p')
  [ "$_ae" = 1 ] || return 0
  case "$_av" in ''|*[!0-9]*) return 0 ;; esac
  echo "$_av"
}
'''
OLD_SOF=r'''old_state_of_freq() {
  first=${2%% *}
  [ "$1" -ge "$first" ] && { echo 0; return 0; }
  i=0
  for f in $2; do
    [ "$f" -le "$1" ] && { echo $i; return 0; }
    i=$((i+1))
  done
  echo $((i-1))
}
'''
work=tempfile.TemporaryDirectory(prefix='xtc_hot_'); W=Path(work.name)
if EXPORT_DIR:
    W=Path(EXPORT_DIR)/'fixtures'; shutil.rmtree(W,ignore_errors=True); W.mkdir(parents=True)
# 1. rval / rclean / rtemp / read_temp 与原写法逐个文件对照
TEMPS=values+[b'-40001',b'-40000',b'200000',b'200001',b'1-2',b'-',b'4-',b'-5',b' 450 \r\n',b'45\n0\n',b'450',b'00450',
              b'\t-5\t',b'2147483648',b'99999999999',b'-99999999999',b'35000',b'51623\n']
V=W/'values'; V.mkdir(); (V/'directory').mkdir()
for i,v in enumerate(TEMPS): (V/str(i)).write_bytes(v)
names=' '.join(shlex.quote(str(V/str(i))) for i in range(len(TEMPS)))+' '+shlex.quote(str(V/'missing'))+' '+shlex.quote(str(V/'directory'))+" ''"
script=fnsrc('rtemp')+fnsrc('read_temp')+fnsrc('rval')+fnsrc('rclean')+OLD_READ_TEMP+'n=0\nfor f in '+names+'''; do
 n=$((n+1))
 a=$(cat "$f" 2>/dev/null); ar=$?
 rval "$f" 2>/dev/null; br=$?; b=$RVAL
 [ "$a:$ar" = "$b:$br" ] || { echo "rval $f <$a>:$ar <$b>:$br"; exit 1; }
 a=$(cat "$f" 2>/dev/null | tr -d ' \\r\\n')
 rclean "$f" 2>/dev/null; b=$RVAL
 [ "$a" = "$b" ] || { echo "rclean $f <$a> <$b>"; exit 1; }
 a=$(old_read_temp "$f" 2>/dev/null); ar=$?
 rtemp "$f" 2>/dev/null; br=$?; b=$RTEMP
 [ "$a:$ar" = "$b:$br" ] || { echo "rtemp $f <$a>:$ar <$b>:$br"; exit 1; }
 c=$(read_temp "$f" 2>/dev/null); cr=$?
 [ "$a:$ar" = "$c:$cr" ] || { echo "read_temp $f <$a>:$ar <$c>:$cr"; exit 1; }
done
echo "files=$n OK"
'''
run_shell('hot readers rval/rclean/rtemp equal original',script,W)
# 2. 充电器投票与 effective 解析：内建解析与原 grep/sed/head 对照（含本机实测 status）
REAL=(b'curr_max: anti_disconn:\t\t\ten=0 v=0\ncurr_max: third-party:\t\t\ten=0 v=0\ncurr_max: non_mi_pps:\t\t\ten=0 v=0\n'
      b'curr_max: thermal:\t\t\ten=0 v=0\ncurr_max: channel:\t\t\ten=1 v=18400\ncurr_max: adapter:\t\t\ten=1 v=13000\n'
      b'curr_max: jeita:\t\t\ten=1 v=8136\ncurr_max: sw_ocp:\t\t\ten=0 v=0\ncurr_max: effective=jeita type=Min v=8136')
STATUSES=[REAL, REAL.replace(b'effective=jeita type=Min v=8136', b'effective=DEBUG_FORCE_CLIENT type=Min v=6000')+b'\n',
  b'curr_max: adapter:\t\t\ten=1 v=6000\n', b'curr_max: jeita:\t\t\ten=1 v=8136\ncurr_max: adapter:\t\t\ten=1 v=6000\n',
  b'curr_max: adapter:\t\t\ten=0 v=3000\n', b'curr_max: adapter:\t\t\ten=1 v=0\n', b'curr_max: channel:\t\t\ten=1 v=18400\n',
  b'curr_max: adapter: en=0 v=1\ncurr_max: adapter: en=1 v=2\n', b'curr_max: adapter: en=1 v=6000 rv=7\n',
  b'curr_max: adapter: en=1 v=\n', b'curr_max: adapter: en=12 v=5\n', b'curr_max: adapter: en=1 v=abc\n',
  b'curr_max: adapter: en=1 v=6000\r\n', b' curr_max: adapter: en=1 v=6000\n', b'curr_max: adapter: en=1v=5\n',
  b'curr_max: adapter: en=1 v=6000', b'', b'x effective=a effective=b\ny effective=c\n', b'effective=\n',
  b'curr_max: effective=jeita v=1\r\n', b'curr_max: adapter: en=1 v=6000 \\t\n', b'no votes here\n']
S=W/'status'; S.mkdir()
for i,c in enumerate(STATUSES): (S/str(i)).mkdir(); (S/str(i)/'status').write_bytes(c)
(S/'nostatus').mkdir()
vdirs=' '.join(shlex.quote(str(S/str(i))) for i in range(len(STATUSES)))+' '+shlex.quote(str(S/'nostatus'))+" ''"
script=fnsrc('adapter_vote_v')+fnsrc('vote_effective')+OLD_ADAPTER+'n=0\nfor VOTE in '+vdirs+'''; do
 n=$((n+1))
 a=$(old_adapter_vote)
 adapter_vote_v; b=$ADPV
 [ "$a" = "$b" ] || { echo "adapter $VOTE <$a> <$b>"; exit 1; }
 a=$(sed -n 's/.*effective=\\(.*\\)/\\1/p' "$VOTE/status" 2>/dev/null | head -1)
 vote_effective; b=$S_EFF
 [ "$a" = "$b" ] || { echo "effective $VOTE <$a> <$b>"; exit 1; }
done
echo "status=$n OK"
'''
run_shell('vote parsers equal grep/sed/head',script,W)
# 3. 频率表查档：sof_v 与原 state_of_freq 对照
MOD=ROOT/'module/v2'
tables=[]
for f,k in (('freq_table.conf','F0='),('freq_table.conf','F6='),('gpu_freq_table.conf','G0=')):
    line=[l for l in (MOD/f).read_text().splitlines() if l.startswith(k)][0]; tables.append(line[len(k):].strip())
tables+=['100','300 200 100','']
lines=[]
for tb in tables:
    vals=[int(x) for x in tb.split()]
    targets=sorted({t for v in vals for t in (v-1,v,v+1)}|{0,1,10**10,(vals[0]+1) if vals else 5})
    lines.append('T='+shlex.quote(tb)+'; for x in '+' '.join(str(t) for t in targets)+'; do a=$(old_state_of_freq "$x" "$T" 2>/dev/null); sof_v "$x" "$T" 2>/dev/null; [ "$a" = "$SOF" ] || { echo "sof $x <$a> <$SOF> [$T]"; exit 1; }; n=$((n+1)); done')
script=fnsrc('sof_v')+OLD_SOF+'n=0\nf=keep; i=keep\n'+'\n'.join(lines)+'\n[ "$f:$i" = keep:keep ] || { echo "globals clobbered $f $i"; exit 1; }\necho "targets=$n OK"\n'
run_shell('sof_v equals state_of_freq and keeps globals',script,W)
# 4. 开机秒数：与 cut -d. -f1 /proc/uptime 一致（跨秒最多差 1）
script=fnsrc('uptime_v')+'''for k in 1 2 3 4 5; do
 a=$(cut -d. -f1 /proc/uptime); uptime_v
 [ "$UPS" = "$a" ] || [ "$UPS" = $((a+1)) ] || { echo "uptime <$a> <$UPS>"; exit 1; }
done
echo OK
'''
run_shell('uptime_v equals cut',script,W)
# 5. 配置变更检测：随机事件序列下，新写法的重载判断与原“每轮 stat 比较”逐轮一致
C=W/'conf'; C.mkdir()
base=1_700_000_000
for name,sec,ns in (('ta',base,0),('tb',base+100,0),('tb2',base+100,300_000_000),('tc',base+200,0),('told',base-100_000,0)):
    p=C/name; p.write_text(name); os.utime(p,ns=(sec*10**9+ns,sec*10**9+ns))
EVENTS={'noop':':','set_a':'touch -r "$D/ta" "$CONF"','set_b':'touch -r "$D/tb" "$CONF"','set_b2':'touch -r "$D/tb2" "$CONF"',
  'set_c':'touch -r "$D/tc" "$CONF"','set_old':'touch -r "$D/told" "$CONF"',
  'rewrite_keep_mtime':'m=$(stat -c %Y "$CONF" 2>/dev/null); echo x >> "$CONF" 2>/dev/null; [ -n "$m" ] && touch -r "$D/tb" "$CONF" 2>/dev/null; :',
  'rm_ref':'rm -f "$CONF_REF"','rm_conf':'rm -f "$CONF"','new_conf':'echo n > "$CONF"; touch -r "$D/tc" "$CONF"',
  'rm_lock':'rm -rf "$LOCK"','mk_lock':'mkdir -p "$LOCK"'}
seqs=[]
for seed in (1,2,3,4):
    rnd=random.Random(seed); seqs.append([rnd.choice(sorted(EVENTS)) for _ in range(80)])
body='D='+shlex.quote(str(C))+'\nLOCK="$D/lock"; CONF="$D/conf.conf"; '+fnsrc('conf_dirty')+fnsrc('conf_mark')
body+='CONF_REF="$LOCK/conf.ref"\n'
for k,seq in enumerate(seqs):
    body+=f'rm -rf "$LOCK" "$CONF"; mkdir -p "$LOCK"; echo base > "$CONF"; touch -r "$D/ta" "$CONF"\n'
    body+='conf_mark; OLD_MT=$(stat -c %Y "$CONF" 2>/dev/null || echo 0); o=""; w=""\n'
    for e in seq:
        body+=EVENTS[e]+'\n'
        body+='nm=$(stat -c %Y "$CONF" 2>/dev/null || echo 0); if [ "$nm" != "$OLD_MT" ]; then OLD_MT=$nm; o="${o}R"; else o="${o}."; fi\n'
        body+='if conf_dirty; then _cm=$CONF_MT; conf_mark; if [ "$CONF_MT" != "$_cm" ]; then w="${w}R"; else w="${w}."; fi; else w="${w}."; fi\n'
    body+=f'[ "$o" = "$w" ] || {{ echo "seq{k} old=$o new=$w"; exit 1; }}\n'
body+='[ -d "$LOCK" ] || mkdir -p "$LOCK"; touch -r "$D/ta" "$CONF" 2>/dev/null || { echo base > "$CONF"; touch -r "$D/ta" "$CONF"; }; conf_mark\n'
body+='conf_dirty && { echo "steady state should not be dirty"; exit 1; }\n'
body+='touch -r "$D/tc" "$CONF"; conf_dirty || { echo "newer mtime not detected"; exit 1; }; conf_mark\n'
body+='touch -r "$D/told" "$CONF"; conf_dirty || { echo "older mtime not detected"; exit 1; }\n'
body+='echo OK\n'
run_shell('config reload decisions equal per-round stat',body,W)
# 6. 热路径静态门槛：主循环与每轮调用的函数里不得新增命令替换
loop=SRC.split('\nwhile :; do\n',1)[1].rsplit('\ndone',1)[0]
found=[ln.strip() for ln in loop.splitlines() if re.search(r'\$\((?!\()',ln) and not ln.strip().startswith('#')]
ALLOWED=['load_conf; CONF_SHA=$(sha_of "$CONF")','sz=$(wc -c < "$LOG"','VOTE=$(find_vote)','S_NOW=$(date ',"NL_BIND=$(grep -c "]
bad=[ln for ln in found if not any(a in ln for a in ALLOWED)]
missing=[a for a in ALLOWED if sum(a in ln for ln in found)!=1]
record('main loop command substitutions limited to allowlist',not bad and not missing and len(found)==len(ALLOWED),f'bad={bad} missing={missing} found={found}')
HOT=['calc_body','rtemp','rval','rclean','sof_v','set_cpu_state','nolimit_on','nolimit_off','charge_limit','charge_bypass',
     'charge_original','adapter_vote_v','vote_effective','curve_lookup','curve_lookup_rt','curve_band','band_value','layer_tick',
     'tj_step','tj_max_v','tj_cpu_max_v','trip_check','uptime_v','dyntj_write','tj_curve_eval','conf_dirty','boost_apply','boost_restore']
FALLBACK={'rtemp':"_rt_v=$(printf '%s' \"$_rt_v\" | tr -d",'rval':'RVAL=$(cat "$1"','rclean':"RVAL=$(printf '%s' \"$RVAL\" | tr -d"}
hot_bad=[]
for name in HOT:
    for ln in fnsrc(name).splitlines():
        if re.search(r'\$\((?!\()',ln) and not ln.strip().startswith('#') and not (name in FALLBACK and FALLBACK[name] in ln):
            hot_bad.append(f'{name}: {ln.strip()}')
record('per-round functions free of command substitution (except abnormal-input fallbacks)',not hot_bad,str(hot_bad))
# 7. 状态文件键名与顺序不变（WebUI 合同）
STATE_KEYS=('ts ts_epoch mode body dirs sensors rt_enable rt_active rt_desc trip_src nolimit cdev0 cdev1 gpu_enable gpu_active gpu_desc '
 'gpu_cdev gpu_max p0_max p0_min p6_max p6_min ch_enable ch_mode ch_band batt tdie usb ch_effective usb_uv usb_ua bat_ua cp_vbus cp_ibus '
 'wtr wctrl conf_sha boost_enable boost sconfig trip layer layer_set layer_reload gpu_stock_off chg_stock_off fuse_cpu_keep tj_cpu tjc_th '
 'tj_layer tj_target tj_state tj_sensor tj_max tj_guard dyntj hwtrip gpu_trip nolimit_bind trip_bad trip_fixes').split()
blk=SRC.split('# ---- ④ 状态文件',1)[1].split('# ---- ⑤ 状态机',1)[0]
keys=re.findall(r'echo "([a-z0-9_]+)=',blk)
record('state.txt keys and order unchanged',keys==STATE_KEYS,f'{len(keys)} {keys}')
if EXPORT_DIR:
    out='#!/system/bin/sh\nSH=${1:-/system/bin/sh}; pass=0; fail=0\n'
    for i,(name,script) in enumerate(exported):
        f=Path(EXPORT_DIR)/f'case{i}.sh'; f.write_text(script)
        out+=f'r=$("$SH" "{EXPORT_AS}/case{i}.sh" 2>&1); case "$r" in *OK) pass=$((pass+1));; *) fail=$((fail+1)); echo "FAIL {name}: $r";; esac\n'
    out+='echo "HOT_NATIVE PASS=$pass FAIL=$fail"\n[ "$fail" = 0 ]\n'
    (Path(EXPORT_DIR)/'run-hot.sh').write_text(out)
print(f"SUMMARY {sum(x['ok'] for x in results)}/{len(results)}")
if os.getenv('RESULT_JSON'):Path(os.environ['RESULT_JSON']).write_text(json.dumps(results,indent=2))
raise SystemExit(not all(x['ok'] for x in results))
