#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Reproduce bounded static evidence from the inspected PDP image; never write input."""
import argparse, hashlib, json, struct, subprocess
from pathlib import Path

EXPECTED = '44dc25da055c6f2bec7a34463a48f748fcdcc8292a2f5d99cd9a2f0d5b626360'
p = argparse.ArgumentParser()
p.add_argument('firmware', type=Path)
p.add_argument('output', type=Path)
a = p.parse_args()
b = a.firmware.read_bytes()
if hashlib.sha256(b).hexdigest() != EXPECTED:
    raise SystemExit('Different firmware: address annotations must be revalidated')
a.output.mkdir(parents=True, exist_ok=True)
code = a.output / 'code0.bin'
code.write_bytes(b[0x1000:0x11d7c])
windows = {
    'llm-init': (0x20002884, 0x200029b8),
    'llm-status': (0x20002b20, 0x20002b80),
    'llm-work': (0x20003008, 0x20003114),
    'llm-state-machine': (0x20003154, 0x20003360),
    'plm-request': (0x200078f8, 0x20007a88),
    'plm-aggregate': (0x200074a8, 0x20007618),
    'plm-selected-target': (0x20007ab8, 0x20007b14),
    'plm-work': (0x20007618, 0x20007740),
    'plm-notification-gate': (0x2000c0d0, 0x2000c0fa),
    'scmi-send': (0x20006454, 0x200065b0),
    'scmi-callback': (0x200066a4, 0x20006788),
    'level-conversion': (0x2000bdb0, 0x2000bdc0),
}
for name, (start,end) in windows.items():
    result = subprocess.run(['objdump','-D','-b','binary','-m','arm','-M','force-thumb',
        '--adjust-vma=0x20000000',f'--start-address={start}',f'--stop-address={end}',str(code)],
        check=True, text=True, capture_output=True)
    (a.output / (name+'.asm.txt')).write_text(result.stdout)
# Check exact literals used by the analyzed notification and callback registration.
assert struct.unpack_from('<I', b, 0x8a60)[0] == 0x200066a5
assert b[0x74c2:0x74c6].hex() == '4ff49e43'  # mov.w r3, #0x4f00
header = 0x4f00
result = {'image_sha256':EXPECTED,
          'notification_header':hex(header),
          'message_id':header & 255,
          'message_type':(header >> 8) & 3,
          'protocol_id':(header >> 10) & 255,
          'callback_thumb_pointer':hex(struct.unpack_from('<I', b, 0x8a60)[0]),
          'warning':'Disassembly includes literal pools; linear decoding is not a complete CFG proof.'}
(a.output/'static-checks.json').write_text(json.dumps(result,indent=2)+'\n')
code.unlink()
print(json.dumps(result,indent=2))

# Additional exact checks: LLM domain records and initial companion register.
records=[]
for off in (0xe544,0xe550):
    base,cluster,il,unknown,ol=struct.unpack_from('<I4H',b,off)
    assert il==3 and ol==2
    records.append({'offset':hex(off),'base':hex(base),'cluster':cluster,
                    'IL_index':il,'OL_index':ol,'unknown_index':unknown})
for off in (0x2180,0x266c,0x1941c,0x19940):
    assert struct.unpack_from('<I',b,off)[0]==0x03b603e8
(a.output/'llm-default-checks.json').write_text(json.dumps({
    'records':records,'companion_initial':[1000,950],
    'conditional_shift':{'old_ol':1050,'new_ol':950,'low':900,'high':850},
    'boundary':'Static initializer and arithmetic; not measured live registers or proven temperature trip points.'},indent=2)+'\n')
