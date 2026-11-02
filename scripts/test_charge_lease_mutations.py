# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
from pathlib import Path
import json, subprocess, tempfile
root=Path(__file__).resolve().parent.parent
source=(root/'scripts/charge_permission_lease.py').read_text()
tests=(root/'scripts/test_charge_permission_lease.py').read_text()
mutations=[
 ('expiry disabled','now_ms >= self.lease.deadline_ms','False'),
 ('cutoff inclusive off by one',"sample.value_deci_c >= getattr(p, name+'_cutoff_deci_c')","sample.value_deci_c > getattr(p, name+'_cutoff_deci_c')"),
 ('stale sample admitted','now_ms-self.at_ms <= max_age','True'),
 ('acquire while stop pending','if self.fault or self.stop_pending or self.lease is not None:','if self.fault or self.lease is not None:'),
 ('failed stop not faulted',"self.fault='stop unconfirmed'","self.fault=None"),
]
results=[]
for name,old,new in mutations:
 if source.count(old)!=1: raise RuntimeError((name,'ambiguous mutation'))
 with tempfile.TemporaryDirectory(prefix='charge-lease-mutation-') as d:
  p=Path(d);(p/'charge_permission_lease.py').write_text(source.replace(old,new,1))
  (p/'test_charge_permission_lease.py').write_text(tests)
  run=subprocess.run(['python3','-B',str(p/'test_charge_permission_lease.py')],capture_output=True,text=True)
  if run.returncode==0: raise AssertionError(('undetected mutation',name))
  signals=[s for s in run.stderr.splitlines() if s.startswith(('FAIL:','ERROR:','FAILED ('))]
  if not signals: raise AssertionError(('not a test-level failure',name,run.stderr))
  results.append({'name':name,'detected':True,'exit_code':run.returncode,'signals':signals})
import argparse
ap=argparse.ArgumentParser();ap.add_argument('output');args=ap.parse_args()
out=Path(args.output)
if out.exists():raise RuntimeError('refuse existing evidence')
out.write_text(json.dumps({'scope':'Temporary copies; repository implementation unmodified. Test strength check, not hardware proof.','cases':results},indent=2)+'\n')
print('MUTATIONS:',len(results),'DETECTED')
