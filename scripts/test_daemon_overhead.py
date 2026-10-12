#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
# ///
"""Read-value equivalence and steady-layer batching regression. Temporary files only.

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
print(f"SUMMARY {sum(x['ok'] for x in results)}/{len(results)}")
if os.getenv('RESULT_JSON'):Path(os.environ['RESULT_JSON']).write_text(json.dumps(results,indent=2))
raise SystemExit(not all(x['ok'] for x in results))
