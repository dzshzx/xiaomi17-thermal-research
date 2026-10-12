from pathlib import Path
import json,shutil,subprocess,hashlib
D=Path(__file__).parent;R=Path('/workspace/repos/xiaomi17-thermal-research');F=D/'regression';F.mkdir(exist_ok=True)
values=['0','-0','35000','-40000','200000','200001','-40001','-','--1','1-2','+123','abc','',' ','\t35000','35 000','35000\r\n','35000\n','35000','35\n000','35\r000','\n35000\n\n','00350','08','000','  -40 000\r\n','\r\n','12\t34','999999999999999999999999999999','1.0','cpu-0-1','1\n-2']
for i,v in enumerate(values):(F/str(i)).write_bytes(v.encode())
(F/'directory').mkdir(exist_ok=True)
script='''#!/system/bin/sh
O=$1
case "$O" in /data/local/tmp/eta/daemon-overhead-*) ;; *) exit 2;; esac
. "$O/baseline.funcs.sh"
base_read_temp() { read_temp "$@"; }
'''
# Store old functions under unique names so both operate in the same shell/context.
s=(D/'baseline.funcs.sh').read_text();s=s.replace('read_temp()','base_read_temp()').replace('tj_cpu_max()','base_tj_cpu_max()')
script='#!/system/bin/sh\nO=$1\n'+s+'\n. "$O/combined.funcs.sh"\n'
script+='''pass=0; fail=0
check_temp() {
 a=$(base_read_temp "$1" 2> "$O/base.err"); ar=$?
 b=$(read_temp "$1" 2> "$O/new.err"); br=$?
 if [ "$a:$ar" = "$b:$br" ] && cmp -s "$O/base.err" "$O/new.err"; then pass=$((pass+1)); else echo "FAIL temp $1 old=<$a>:$ar new=<$b>:$br"; fail=$((fail+1)); fi
}
for f in "$O"/regression/[0-9]* "$O/regression/missing" "$O/regression/directory" ''; do check_temp "$f"; done
# Preserve 'no usable reading' and selective CPU-only max behavior.
for tcase in normal missing_temp invalid_temp missing_type no_newline_type gpu_only partial negative empty all_missing; do
 z="$O/regression/thermal_zone_test"; z2="$O/regression/thermal_zone_second"; mkdir -p "$z" "$z2"
 echo cpu-0-1-0 > "$z/type"; echo 65000 > "$z/temp"; echo cpu-1-0-0 > "$z2/type"; echo 75000 > "$z2/temp"
 TJ_ZONES="$z/temp $z2/temp"
 case "$tcase" in
 missing_temp) rm "$z/temp";; invalid_temp) echo invalid > "$z/temp";; missing_type) rm "$z/type";;
 no_newline_type) printf cpu-0-1-0 > "$z/type";; gpu_only) echo gpuss-0 > "$z/type"; echo gpuss-1 > "$z2/type";;
 partial) echo 0 > "$z/temp"; echo invalid > "$z2/temp";; negative) echo -100 > "$z/temp"; echo -200 > "$z2/temp";;
 empty) echo '' > "$z/temp"; echo '' > "$z2/temp";; all_missing) rm "$z/temp" "$z2/temp";; esac
 a=$(base_tj_cpu_max 2> "$O/base.err"); ar=$?; b=$(tj_cpu_max 2> "$O/new.err"); br=$?
 if [ "$a:$ar" = "$b:$br" ] && cmp -s "$O/base.err" "$O/new.err"; then pass=$((pass+1)); else echo "FAIL cpu $tcase old=<$a>:$ar new=<$b>:$br"; fail=$((fail+1)); fi
done
echo "DIFFERENTIAL PASS=$pass FAIL=$fail"
[ "$fail" = 0 ]
'''
(D/'differential.sh').write_text(script)
S=Path('/workspace/daemon-overhead-sandbox-20261012');S.mkdir(exist_ok=True)
for name in ('scripts','module'):
 shutil.copytree(R/name,S/name,dirs_exist_ok=True,ignore=shutil.ignore_patterns('__pycache__','release'))
(S/'module/v2/run.sh').write_bytes((D/'combined.run.sh').read_bytes())
print('SANDBOX',S)
print('CANDIDATE',hashlib.sha256((D/'combined.run.sh').read_bytes()).hexdigest())
