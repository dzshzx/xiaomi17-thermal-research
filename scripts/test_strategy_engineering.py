#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Stdlib offline regression for GPU profile scoping, Perf streams and thermal codec.
No device nodes, daemons, mounts, properties or partitions are changed.
"""
import hashlib, pathlib, subprocess, tempfile, unittest
from gpu_profile_candidate import patch, blocks, ProfileError
from perf_config_audit import parse_resources, legacy_prediction, resource_map, frequencies, AuditError
from xiaomi_thermal_codec import ThermalCodec, CodecError
from perf_ui_cap_candidate import edit_tree
import xml.etree.ElementTree as ET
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
class Perf(unittest.TestCase):
    def test_scalar_and_vector_boundaries(self):
        x=parse_resources('0x40804000,2707,0x63C50000,3,0x40804200,12,99,0x40800200,1766');self.assertEqual(len(x),3);self.assertEqual(x[1]['payload'],[0x40804200,12,99]);self.assertEqual(x[2]['value'],1766)
    def test_numeric_grammar(self):self.assertEqual(parse_resources('0X40804000,02707,')[0]['value'],2707)
    def test_bits_raw_logical_cluster(self):self.assertEqual(parse_resources('0x40800200,1766')[0]['cluster'],2)
    def test_round_up_not_nearest(self):self.assertEqual(legacy_prediction(2035,[1996800,2112000])['predicted_khz'],2112000)
    def test_above_ordinary_table(self):r=legacy_prediction(0xefff,[4070400,4396800]);self.assertEqual(r['predicted_khz'],4396800);self.assertTrue(r['over_ordinary_table'])
    def test_negative_not_predicted(self):self.assertNotIn('predicted_khz',legacy_prediction(-1,[1000000]))
    def test_target_filter(self):
        with tempfile.TemporaryDirectory() as d:
            a=pathlib.Path(d)/'base';b=pathlib.Path(d)/'target';a.write_text('<Root><PerfResources><Major OpcodeValue="2"/><Minor OpcodeValue="1" Node="old"/></PerfResources></Root>');b.write_text('<Root><PerfResources><Config MajorValue="2" MinorValue="1" Target="canoe" Node="correct"/><Config MajorValue="2" MinorValue="1" Target="other" Node="wrong"/></PerfResources></Root>');self.assertEqual(resource_map(a,b,'canoe')[(2,1)]['Node'],'correct')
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


class UiCandidate(unittest.TestCase):
    def source(self):
        resources='0x40804000,2707,0x40804200,0xEFFF,0x40800000,2035,0x40800200,1766,0x63c50000,3,1,2,3,0x42804000,5'
        configs=''.join('<Config Id="0x11a0" Type="'+str(t)+'" Target="canoe" Resources="'+resources+'"/>' for t in [1,2,10,11])
        return ('<Root>'+configs+'<Config Id="0x1081" Type="1" Target="canoe" Resources="0x40804000,1200"/></Root>').encode()
    def test_only_ui_max_removed(self):
        out,changes=edit_tree(self.source());self.assertEqual(len(changes),4)
        for c in changes:
            rows=parse_resources(c['resources_after']);self.assertFalse(any((r['major'],r['minor'])==(2,1) for r in rows));self.assertTrue(any((r['major'],r['minor'])==(2,0) for r in rows));self.assertTrue(any(r['kind']=='vector' for r in rows))
        self.assertEqual(list(ET.fromstring(out))[-1].get('Resources'),'0x40804000,1200')
    def test_ambiguous_ui_shape_rejected(self):
        with self.assertRaises(AuditError):edit_tree(self.source().replace(b'0x40804200,0xEFFF,',b'',1))
    def test_other_platform_not_modified(self):
        source=self.source().replace(b'</Root>',b'<Config Id="0x11a0" Type="1" Target="other" Resources="0x40804000,1"/></Root>');out,_=edit_tree(source);self.assertEqual(list(ET.fromstring(out))[-1].get('Resources'),'0x40804000,1')
    def test_missing_profile_refused(self):
        with self.assertRaises(AuditError):edit_tree(self.source().replace(b'Type="11"',b'Type="99"'))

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
 ('truncated_scalar','0x40804000'),('truncated_vector','0x63c50000,5,1,2'),
 ('zero_length','0x63c50000,0'),('huge_length','0x63c50000,257'),
 ('misaligned_opcode','5,2'),('empty_token','0x40804000,,2707'),
 ('bad_numeric','0x40804000,infinity'),('unsupported_prefix','0x80804000,1')]:
 def test(self,text=bad):
  with self.assertRaises(AuditError):parse_resources(text)
 setattr(Perf,'test_reject_'+name,test)
if __name__=='__main__':unittest.main(verbosity=2)
