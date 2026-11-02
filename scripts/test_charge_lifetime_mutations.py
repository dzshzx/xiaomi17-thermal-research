#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Test-strength checks on temporary copies; no source/runtime modifications."""
import argparse,json,os,subprocess,tempfile
from pathlib import Path

def main():
    ap=argparse.ArgumentParser();ap.add_argument('output');a=ap.parse_args()
    out=Path(a.output)
    if out.exists():raise ValueError('output must be new')
    root=Path(__file__).resolve().parent
    source=(root/'charge_shadow_lifetime.py').read_text()
    changes=[('retire while alias retained','or o.aliases','or False'),
             ('retire while reader active','or o.readers','or False'),
             ('allow VFC self cancellation','if executing_work_offset==248:return False','if False:return False'),
             ('allow unchecked stop readback','if cp_disabled is not True or bus_safe is not True:','if False:')]
    results=[]
    for name,old,new in changes:
        if old not in source:raise ValueError('mutation seam missing')
        with tempfile.TemporaryDirectory(prefix='charge-lifetime-mutation-') as tmp:
            p=Path(tmp);(p/'charge_shadow_lifetime.py').write_text(source.replace(old,new))
            for fn in ['test_charge_shadow_lifetime.py','audit_charge_lifetime.py']:
                (p/fn).write_bytes((root/fn).read_bytes())
            run=subprocess.run(['python3','-B',str(p/'test_charge_shadow_lifetime.py')],capture_output=True,text=True,
                                env={**os.environ,'PYTHONDONTWRITEBYTECODE':'1'})
            if run.returncode==0:raise AssertionError(('undetected mutation',name))
            signals=[s for s in run.stderr.splitlines() if s.startswith(('FAIL:','ERROR:','FAILED ('))]
            if not signals:raise AssertionError(('not a test-level failure',name,run.stderr))
            results.append({'name':name,'detected':True,'exit_code':run.returncode,'failure_signals':signals})
    out.write_text(json.dumps({'scope':'4 defects in temporary copies of the cooperative model; not real kernel faults.','cases':results},indent=2)+'\n')
    print('LIFETIME_MUTATIONS:',len(results),'DETECTED')
if __name__=='__main__':main()
