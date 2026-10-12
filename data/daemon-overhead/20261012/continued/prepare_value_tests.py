from pathlib import Path
import re,shlex
D=Path(__file__).parent;R=Path('/workspace/daemon-overhead-sandbox-20261012');s=(R/'module/v2/run.sh').read_text();fn=re.search(r'^read_value\(\).*?^}\n',s,re.M|re.S)[0]
V=D/'value-cases';V.mkdir(exist_ok=True)
values=['0','1','-1','35000\n','-40000','200000','', ' ', '\t123','a\nb\n','123\n456','\n123\n\n','12\r\n','-n','-e','-E','--','12\\34','a\\c','000001','-0','+123','name=value','name=value\nnext=value','\r\n','18446744073709551616','\n','a\x00b','-40000\n',' 123 \r\n','123\n\n456\n','0123','a\tb','汉字']
for i,v in enumerate(values):(V/str(i)).write_bytes(v.encode())
(V/'directory').mkdir(exist_ok=True)
script='#!/system/bin/sh\nO=/data/local/tmp/eta/daemon-overhead-20261012-1218\n'+fn+'''
pass=0; fail=0
for f in "$O"/value-cases/[0-9]* "$O/value-cases/missing" "$O/value-cases/directory" ''; do
 a=$(cat "$f" 2>/dev/null); ar=$?
 b=$(read_value "$f" 2>/dev/null); br=$?
 if [ "$a:$ar" = "$b:$br" ]; then pass=$((pass+1)); else echo "FAIL value $f old=<$a>:$ar new=<$b>:$br"; fail=$((fail+1)); fi
done
echo "VALUE PASS=$pass FAIL=$fail"
[ "$fail" = 0 ]
'''
(D/'test-values-native.sh').write_text(script)
# Updated read-temp/type differential with the final candidate functions.
old=Path('/workspace/mounts/data/local/tmp/eta/daemon-overhead-20261012-1153/differential.sh').read_text()
new=old.replace('. "$O/combined.funcs.sh"','\n'+''.join(re.search(r'^'+n+r'\(\).*?^}\n',s,re.M|re.S)[0] for n in ['read_temp','tj_cpu_max']))
(D/'test-temp-native.sh').write_text(new)
