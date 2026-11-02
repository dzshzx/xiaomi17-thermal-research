#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Decode the saved live FDT and map thermal sensor references. No live MMIO."""
import argparse, struct, json
from pathlib import Path
p=argparse.ArgumentParser();p.add_argument('dtb',type=Path);p.add_argument('output',type=Path);a=p.parse_args()
b=a.dtb.read_bytes();h=struct.unpack_from('>10I',b);assert h[0]==0xd00dfeed
i=h[2]; strings=h[3]; stack=[];nodes={}
while True:
 t=struct.unpack_from('>I',b,i)[0];i+=4
 if t==1:
  e=b.index(0,i);stack.append(b[i:e].decode());i=(e+4)&~3;nodes['/'+'/'.join(stack[1:])]={}
 elif t==2:stack.pop()
 elif t==3:
  n,o=struct.unpack_from('>II',b,i);i+=8;e=b.index(0,strings+o);name=b[strings+o:e].decode();nodes['/'+'/'.join(stack[1:])][name]=b[i:i+n];i=(i+n+3)&~3
 elif t==9:break
 elif t!=4:raise ValueError(t)
def cells(v):return list(struct.unpack('>'+str(len(v)//4)+'I',v))
ph={cells(v['phandle'])[0]:k for k,v in nodes.items() if 'phandle' in v}
providers={}
for k,v in nodes.items():
 if b'qcom,tsens' in v.get('compatible',b''):
  providers[k]={'reg_cells':cells(v.get('reg',b'')),'sensor_count':cells(v.get('#qcom,sensors',b''))}
zones=[]
for k,v in nodes.items():
 if 'thermal-sensors' not in v:continue
 ref=cells(v['thermal-sensors']);target=ph.get(ref[0]);
 if target in providers:zones.append({'zone':k.rsplit('/',1)[-1],'provider':target,'sensor_id':ref[1:]})
a.output.parent.mkdir(parents=True,exist_ok=True)
a.output.write_text(json.dumps({'providers':providers,'zones':zones},indent=2)+'\n')
for k,v in providers.items():
 if any(x in [0xc222000,0xc223000,0xc224000,0xc225000] for x in v['reg_cells']):
  print(k,v);print('  '+', '.join(z['zone']+':'+str(z['sensor_id']) for z in zones if z['provider']==k))
