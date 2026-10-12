from pathlib import Path
import runpy,subprocess,tempfile,os,json,sys
ROOT=Path(sys.argv[1]);t=runpy.run_path(str(ROOT/'scripts/test_tj_layer.py'))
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
print(f"SUMMARY {sum(x['ok'] for x in results)}/{len(results)}")
if os.getenv('RESULT_JSON'):Path(os.environ['RESULT_JSON']).write_text(json.dumps(results,indent=2))
raise SystemExit(not all(x['ok'] for x in results))
