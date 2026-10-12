from pathlib import Path
import runpy,shutil,shlex,sys
D=Path(__file__).parent;A=Path('/data/local/tmp/eta/daemon-overhead-20261012-1218');R=Path('/workspace/daemon-overhead-sandbox-20261012')
old=Path('/workspace/mounts/data/local/tmp/eta/daemon-overhead-20261012-1153')
# Read-only input fixture copy; modifications stay in this copied directory.
F=D/'layer-fixture';shutil.copytree(old/'layer-fixture',F,dirs_exist_ok=True)
base=(old/'layer-bench.sh').read_text();header=base.split('# ============ 配置层',1)[0];tail=base[base.index('\nthermald_restart() { echo UNEXPECTED_RESTART'):]
for v,s in [('baseline',(old/'baseline.run.sh').read_text()),('candidate',(R/'module/v2/run.sh').read_text())]:
 layer='# ============ 配置层'+s.split('# ============ 配置层',1)[1].split('# ============ 芯片温度阈值',1)[0]
 (D/f'layer-{v}.sh').write_text(header+layer+tail)
t=runpy.run_path(str(R/'scripts/test_tj_layer.py'))
tag=sys.argv[1];assert tag.replace('-','').isalnum()
N=D/('native-cases-'+tag);N.mkdir(exist_ok=False);lst=[]
for i,(name,body,expect,_) in enumerate(t['CASES']):
 d=N/str(i);d.mkdir(exist_ok=True);t['fixture'](d)
 script=t['prelude'](d)+t['FUNCS']+t['tail'](d)+body+'\n'
 script=script.replace(str(D),str(A))
 (d/'case.sh').write_text(script);(d/'expect').write_text(expect+'\n');(d/'name').write_text(name+'\n');lst.append(str(i))
(N/'cases').write_text('\n'.join(lst)+'\n')
(D/'bbash').write_text('#!/system/bin/sh\nexec /data/adb/ksu/bin/busybox ash "$@"\n')
(D/'run-native.sh').write_text('''#!/system/bin/sh
O=/data/local/tmp/eta/daemon-overhead-20261012-1218
SH=$1; TAG=$2; fail=0; pass=0
while IFS= read -r id; do
 d="$O/native-cases-$TAG/$id"
 "$SH" "$d/case.sh" > "$d/$TAG.out" 2> "$d/$TAG.err"; rc=$?
 tail -n1 "$d/$TAG.out" > "$d/$TAG.last"
 if [ "$rc" = 0 ] && cmp -s "$d/$TAG.last" "$d/expect"; then pass=$((pass+1)); else
  fail=$((fail+1)); echo "FAIL $id rc=$rc $(cat "$d/name")"; cat "$d/expect" "$d/$TAG.last" "$d/$TAG.err"
 fi
done < "$O/native-cases-$TAG/cases"
echo "NATIVE $TAG PASS=$pass FAIL=$fail"
[ "$fail" = 0 ]
''')
print('Exported',len(lst),'native TJ cases')
