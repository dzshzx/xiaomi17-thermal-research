#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""Stdlib offline regression for GPU/charge profile scoping, the module payload
variants, Perf XML resource parsing, the BAA updater replay and the thermal codec.
No device nodes, daemons, mounts, properties or partitions are changed.
"""
import contextlib
import io
import json
import pathlib
import re
import shutil
import sys
import tempfile
import unittest

import charge_profile_candidate
import perf_config_audit
import replay_quickcharge_baa
from gpu_profile_candidate import ProfileError, blocks, patch
from xiaomi_thermal_codec import CodecError, ThermalCodec

ROOT=pathlib.Path(__file__).resolve().parent.parent
GPU=b'[MONITOR-GPU]\nalgo_type monitor\nsensor VIRTUAL-SENSOR-FORMULA\ndevice gpu\npolling 1000\ntrig 35000 40000\nclr 33000 38000\ntarget 5 8\n\n'
OTHER=b'[SIC-BAT]\nalgo_type sic\ndevice thermal_fcc_override\ntrig 48000\ntarget 48000\n\n'
MIXED=b'[MONITOR-BCL]\nalgo_type monitor\nsensor BAT_SOC\ndevice gpu+cpu0+cpu6\ntrig 1\nclr 2\ntarget 6+1324800+1267200\nreverse 1\n\n'
class Profiles(unittest.TestCase):
    def test_only_dedicated_removed(self):
        out,r=patch(OTHER+GPU+MIXED);self.assertEqual(out,OTHER+MIXED);self.assertEqual(len(r['removed']),1);self.assertEqual(len(r['retained_mixed_gpu_sections']),1)
    def test_stock_writer_signal_and_candidate(self):
        src=OTHER+GPU+MIXED;self.assertEqual(sum(b.fields.get('device')==['gpu'] for b in blocks(src)),1);out,_=patch(src);self.assertEqual(sum(b.fields.get('device')==['gpu'] for b in blocks(out)),0)
    def test_crlf_and_unicode_non_gpu_bytes(self):
        src=('# 原厂配置\r\n'.encode()+OTHER.replace(b'\n',b'\r\n')+GPU.replace(b'\n',b'\r\n')+MIXED.replace(b'\n',b'\r\n'));out,_=patch(src);self.assertEqual(out,src.replace(GPU.replace(b'\n',b'\r\n'),b''))
    def test_no_gpu_identity(self):self.assertEqual(patch(OTHER+MIXED)[0],OTHER+MIXED)
    def test_patch_idempotent(self):out,_=patch(OTHER+GPU);self.assertEqual(patch(out)[0],out)
    def test_neighbor_reference_preserved(self):
        source=GPU+b'[OTHER]\nalgo_type monitor\ndevice cpu0\nsensor MONITOR-GPU\n';self.assertEqual(patch(source)[0],source[len(GPU):])
class Codec(unittest.TestCase):
    @classmethod
    def setUpClass(cls):cls.c=ThermalCodec(ROOT/'references/disassembly/mi_thermald')
    def test_known_cipher_matches_independent_normal(self):
        source=(ROOT/'references/scene-config/thermal-normal.conf').read_bytes();expected=(ROOT/'data/thermal-config/scenes/normal.conf').read_bytes();plain,kind=self.c.decode(source);self.assertEqual(plain,expected);self.assertEqual(kind,'wrapped-aes-cbc');self.assertEqual(self.c.encrypt(plain,kind),source)
    def test_legacy_source_roundtrip(self):
        p=b'[X]\nalgo_type monitor\ndevice gpu\n';encoded=self.c.encrypt(p,'legacy-aes-cbc');self.assertEqual(self.c.decode(encoded),(p,'legacy-aes-cbc'))
    def test_block_lengths(self):
        for n in [0,1,15,16,17,31,32,4097]:
            p=bytes((i*31)%256 for i in range(n));self.assertEqual(self.c.decrypt(self.c.encrypt(p)),p)
    def test_plain_passthrough(self):p=b'[X]\nalgo_type simulated\n';self.assertEqual(self.c.decode(p),(p,'plaintext'))
    def test_wrong_pin(self):
        with tempfile.NamedTemporaryFile() as f:
            f.write(b'not the vendor ELF');f.flush()
            with self.assertRaises(CodecError):ThermalCodec(f.name)
    def test_truncated_cipher(self):
        with self.assertRaises(CodecError):self.c.decode(b'cipher123')
    def test_binary_false_plaintext_refused(self):
        with self.assertRaises(CodecError):self.c.decode(b'[X]\n\x00'+b'a'*10)
    def test_invalid_padding(self):
        source=(ROOT/'references/scene-config/thermal-normal.conf').read_bytes()
        corrupted=source[:-16]+bytes(16)
        with self.assertRaises(CodecError):self.c.decode(corrupted)

    def test_gpu_comments_blank_lines_and_reverse(self):
        src=b'# head\n'+GPU.replace(b'polling 1000\n',b'polling 1000 # ms\n\n   \n# note\nreverse 1\n');out,r=patch(src);self.assertEqual(out,b'# head\n');self.assertEqual(r['removed'][0]['targets'],['5','8'])
    def test_block_fields_and_duplicate_keys(self):
        last=blocks(b'[A]\nk 12')[0];self.assertEqual((last.fields,last.end),({'k':['12']},8))
        b=blocks(b'# x\n[A]\nk 1 2\n\nk 3 # c\n#only\nj\n[B] \r\nz 9\r\n');self.assertEqual([(x.name,x.fields,x.duplicate_keys) for x in b],[('A',{'k':['3'],'j':[]},['k']),('B',{'z':['9']},[])]);self.assertEqual((b[0].start,b[0].end,b[1].end),(4,31,42))

BAT=b'[MONITOR-BAT]\nalgo_type monitor\nsensor VIRTUAL-SENSOR-FORMULA\ndevice battery\npolling 1000\ntrig 41000 43000\nclr 40000 42000\ntarget 1200 1515\n\n'
SIC=b'[SIC-BAT]\nalgo_type sic\nsensor VIRTUAL-SENSOR-FORMULA\ndevice thermal_fcc_override\npolling 1000\nproportion 1\ntrig 45500\nclr 44000\ntarget 45500\nks 1\nki 2\nkc 3\nmax 1000\nmin 300\n\n'
WLS=b'[MONITOR-WIRELESS]\nalgo_type monitor\nsensor VIRTUAL-SENSOR-FORMULA\ndevice wireless_charge\ntrig 40000\nclr 38000\ntarget 5\n\n'
CPU=b'[MONITOR-CPU]\nalgo_type monitor\nsensor cpu-hotspot\ndevice cpu0\ntrig 90000\nclr 85000\ntarget 1324800\n\n'
class ChargeProfiles(unittest.TestCase):
    def test_wired_removed_others_kept(self):
        src=CPU+BAT+WLS+SIC+MIXED;out,r=charge_profile_candidate.patch(src);self.assertEqual(out,CPU+WLS+MIXED)
        self.assertEqual(r,{'removed':[{'section':'MONITOR-BAT','device':'battery','algo':'monitor'},{'section':'SIC-BAT','device':'thermal_fcc_override','algo':'sic'}],'retained_other_charge_sections':['MONITOR-WIRELESS']})
    def test_charger_names_counted_as_other_charge(self):
        src=WLS.replace(b'[MONITOR-WIRELESS]',b'[A]').replace(b'wireless_charge',b'wls_tx')+WLS.replace(b'[MONITOR-WIRELESS]',b'[B]').replace(b'wireless_charge',b'cpu0+charger_temp')+CPU
        out,r=charge_profile_candidate.patch(src);self.assertEqual(out,src);self.assertEqual(r,{'removed':[],'retained_other_charge_sections':['A','B']})
    def test_crlf_and_last_section(self):
        crlf=lambda b:b.replace(b'\n',b'\r\n');src=crlf(CPU+SIC+WLS+BAT);self.assertEqual(charge_profile_candidate.patch(src)[0],crlf(CPU+WLS))
    def test_idempotent(self):out,_=charge_profile_candidate.patch(BAT+CPU);self.assertEqual(charge_profile_candidate.patch(out),(out,{'removed':[],'retained_other_charge_sections':[]}))

class ModulePayloads(unittest.TestCase):
    """The nogpu/nochg payload variants are the dynamic_ttj-only payload plus these patches."""
    def test_variants_match_patches(self):
        c=ThermalCodec(ROOT/'references/disassembly/mi_thermald');mod=ROOT/'module/v3';checked=0
        for f in sorted((mod/'thermal').glob('*.conf')):
            if re.fullmatch(r"thermal-(?:map(?:-[a-z]+)?|region-map)\.conf",f.name):continue
            base,kind=c.decode(f.read_bytes());gpu=patch(base)[0]
            expect={'thermal-nogpu':gpu,'thermal-nochg':charge_profile_candidate.patch(base)[0],'thermal-nogpu-nochg':charge_profile_candidate.patch(gpu)[0]}
            for d,want in expect.items():
                with self.subTest(variant=d,file=f.name):self.assertEqual(c.decode((mod/d/f.name).read_bytes()),(want,kind))
            checked+=1
        self.assertEqual(checked,102)

COMMON='<ResourceConfigs><PerfResources><Major OpcodeValue="0x2"/><Minor OpcodeValue="0x0" Node="/a" Supported="yes"/><Minor OpcodeValue="1" Node="/b"/><Note/><Major OpcodeValue="0x3"/><Minor OpcodeValue="0x0" Node="/c"/></PerfResources></ResourceConfigs>'
TARGET='<ResourceConfigs><PerfResources><Config MajorValue="0x2" MinorValue="0x1" Node="/b-canoe" Target="sun, canoe"/><Config MajorValue="0x2" MinorValue="0x0" Node="/a-sun" Target="sun"/><Config MajorValue="0x4" MinorValue="0x0" Node="/d" Target=" , "/><Config MajorValue="0x3" MinorValue="0x0" Supported="no"/><Other MajorValue="0x2" MinorValue="0x0" Node="/x"/></PerfResources></ResourceConfigs>'
class PerfAudit(unittest.TestCase):
    def test_scalar_and_vector_tokens(self):
        rows=perf_config_audit.parse_resources(' 0x40804100, 1324 ,0x60c00200,2,7,0x8,0x40C00000,-1,')
        self.assertEqual(rows,[{'kind':'scalar','value':1324,'opcode':'0x40804100','major':2,'minor':1,'cluster':1,'token_start':0,'token_end':2},{'kind':'vector','count':2,'payload':[7,8],'payload_semantics':'opaque','opcode':'0x60c00200','major':3,'minor':0,'cluster':2,'token_start':2,'token_end':6},{'kind':'scalar','value':-1,'opcode':'0x40c00000','major':3,'minor':0,'cluster':0,'token_start':6,'token_end':8}])
        self.assertEqual([r['kind'] for r in perf_config_audit.parse_resources('0x40000000,0,0x5fffffff,0,0x7fffffff,256,'+','.join(['1']*256))],['scalar','scalar','vector'])
        self.assertEqual(perf_config_audit.parse_resources(''),[])
    def test_bad_resource_text(self):
        for text in [',','0x40800000,,1','0x40800000, ,1','0x3fffffff,1','0x80000000,1','0x40800000,1,5,6','0x40800000','0x60800000,0','0x60800000,257','0x60800000,3,1,2','0x60800000,257,'+','.join(['1']*257),'0x40800000,1.5','0x40800000,0xg']:
            with self.subTest(text=text),self.assertRaises(perf_config_audit.AuditError):perf_config_audit.parse_resources(text)
    def test_captured_configs_reparse(self):
        """Rebuild each captured Resources string from the archived audit and parse it again."""
        audit=json.loads((ROOT/'data/strategy-engineering/20261006/perf-audit.json').read_text())
        base=('kind','value','count','payload','payload_semantics','opcode','major','minor','cluster','token_start','token_end');n=0
        for c in audit['configs']:
            tokens=[t for r in c['resources'] for t in [r['opcode']]+([r['value']] if r['kind']=='scalar' else [r['count']]+r['payload'])]
            got=perf_config_audit.parse_resources(','.join(map(str,tokens)))
            self.assertEqual(got,[{k:r[k] for k in base if k in r} for r in c['resources']]);n+=len(got)
        self.assertEqual(n,1238)
    def xml(self,d,name,text):p=pathlib.Path(d)/name;p.write_text(text);return p
    def test_resource_map(self):
        with tempfile.TemporaryDirectory() as d:
            m=perf_config_audit.resource_map(self.xml(d,'c.xml',COMMON),self.xml(d,'t.xml',TARGET),'canoe')
        self.assertEqual(m,{(2,0):{'OpcodeValue':'0x0','Node':'/a','Supported':'yes'},(2,1):{'OpcodeValue':'1','Node':'/b-canoe','MajorValue':'0x2','MinorValue':'0x1','Target':'sun, canoe'},(3,0):{'OpcodeValue':'0x0','Node':'/c','MajorValue':'0x3','MinorValue':'0x0','Supported':'no'},(4,0):{'MajorValue':'0x4','MinorValue':'0x0','Node':'/d','Target':' , '}})
    def test_resource_map_errors(self):
        good='<R><PerfResources/></R>'
        for common,target in [('<R/>',good),('<R><PerfResources><Minor OpcodeValue="0"/></PerfResources></R>',good),(good,'<R/>')]:
            with self.subTest(common=common,target=target),tempfile.TemporaryDirectory() as d,self.assertRaises(perf_config_audit.AuditError):
                perf_config_audit.resource_map(self.xml(d,'c.xml',common),self.xml(d,'t.xml',target),'canoe')

class BaaChecks(unittest.TestCase):
    def test_failed_check_raises_and_is_not_recorded(self):
        r=replay_quickcharge_baa.Replay.__new__(replay_quickcharge_baa.Replay);r.cases=[]
        with self.assertRaises(AssertionError):r.check('bad',False,{'v':1})
        r.check('good',True,{'v':2});self.assertEqual(r.cases,[{'name':'good','passed':True,'details':{'v':2}}])

@unittest.skipUnless(shutil.which('aarch64-linux-gnu-objdump'),'needs aarch64-linux-gnu-objdump to disassemble the pinned KO')
class BaaReplay(unittest.TestCase):
    def test_archived_outputs_reproduced(self):
        for table in ('local','global'):
            with self.subTest(table=table),tempfile.TemporaryDirectory() as d:
                out=pathlib.Path(d)/'out.json';argv=sys.argv
                sys.argv=['replay_quickcharge_baa.py',str(ROOT/'references/disassembly/mca_strategy_quickchg.analysis.ko'),str(ROOT/f'data/module-runtime/20261006/control-paths/{table}-batt-para-atl.raw'),str(out)]
                try:
                    with contextlib.redirect_stdout(io.StringIO()) as log:replay_quickcharge_baa.main()
                finally:sys.argv=argv
                self.assertEqual(out.read_bytes(),(ROOT/f'data/strategy-engineering/20261006/baa-{table}-replay.json').read_bytes())
                self.assertIn('BAA_GATE_REPLAY: 12 PASS',log.getvalue())


# Explicit independent negative fixtures: all must fail before any publication.
for i,(name,bad) in enumerate([
 ('unknown_controller',GPU.replace(b'monitor',b'ss',1)),
 ('unknown_sensor',GPU.replace(b'VIRTUAL-SENSOR-FORMULA',b'cpu-hotspot')),
 ('missing_target',GPU.replace(b'target 5 8\n',b'')),
 ('length_mismatch',GPU.replace(b'target 5 8',b'target 5')),
 ('state_range',GPU.replace(b'target 5 8',b'target 5 18')),
 ('duplicate_field',GPU+b'device gpu\n'),
 ('unknown_field',GPU+b'magic_controller 1\n'),
 ('duplicate_section',GPU+GPU),
 ('binary',b'\xff\xfe\x00'),
 ('invalid_poll',GPU.replace(b'polling 1000',b'polling 0')),
]):
 def test(self,src=bad):
  with self.assertRaises(ProfileError):patch(src)
 setattr(Profiles,'test_reject_'+name,test)
for name,bad in [
 ('mixed_wired_device',BAT.replace(b'device battery',b'device battery+cpu0')),
 ('mixed_fcc_device',SIC.replace(b'device thermal_fcc_override',b'device thermal_fcc_override+wls_tx')),
 ('bat_unknown_controller',BAT.replace(b'monitor',b'sic',1)),
 ('bat_unknown_sensor',BAT.replace(b'VIRTUAL-SENSOR-FORMULA',b'battery')),
 ('bat_unknown_field',BAT+b'magic 1\n'),
 ('bat_duplicate_field',BAT+b'device battery\n'),
 ('bat_length_mismatch',BAT.replace(b'target 1200 1515',b'target 1200')),
 ('bat_no_trig',BAT.replace(b'trig 41000 43000\nclr 40000 42000\ntarget 1200 1515',b'trig\nclr\ntarget')),
 ('bat_target_range',BAT.replace(b'1515',b'1601')),
 ('bat_negative_target',BAT.replace(b'1200',b'-1')),
 ('bat_bad_int',BAT.replace(b'1200',b'12x')),
 ('sic_unknown_controller',SIC.replace(b'algo_type sic',b'algo_type monitor')),
 ('sic_unknown_sensor',SIC.replace(b'VIRTUAL-SENSOR-FORMULA',b'battery')),
 ('sic_unknown_field',SIC+b'kd 1\n'),
 ('sic_duplicate_field',SIC+b'max 900\n'),
 ('sic_length_mismatch',SIC.replace(b'min 300',b'min 300 200')),
 ('sic_missing_max',SIC.replace(b'max 1000\n',b'')),
 ('sic_bound_range',SIC.replace(b'max 1000',b'max 30001')),
 ('sic_negative_bound',SIC.replace(b'min 300',b'min -1')),
]:
 def test(self,src=CPU+bad+WLS):
  with self.assertRaises(ProfileError):charge_profile_candidate.patch(src)
 setattr(ChargeProfiles,'test_reject_'+name,test)
for name,bad in [('control_char',OTHER.replace(b'trig 48000',b'trig\x0748000')+GPU),('reverse_flag',GPU+b'reverse 2\n'),('no_sections',b'algo_type monitor\n'),('non_utf8',b'[X]\n\xff\n'),('bad_trig',GPU.replace(b'trig 35000 40000',b'trig 35000 4e4')),('no_trig',GPU.replace(b'trig 35000 40000\nclr 33000 38000\ntarget 5 8',b'trig\nclr\ntarget')),('two_polls',GPU.replace(b'polling 1000',b'polling 1000 2000')),('negative_state',GPU.replace(b'target 5 8',b'target -1 8')),('missing_polling',GPU.replace(b'polling 1000\n',b''))]:
 def test(self,src=bad):
  with self.assertRaises(ProfileError):patch(src)
 setattr(Profiles,'test_reject_'+name,test)
if __name__=='__main__':unittest.main(verbosity=2)
