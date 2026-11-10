#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""Stdlib offline regression for GPU profile scoping and thermal codec.
No device nodes, daemons, mounts, properties or partitions are changed.
"""
import hashlib, pathlib, subprocess, tempfile, unittest
from gpu_profile_candidate import patch, blocks, ProfileError
from xiaomi_thermal_codec import ThermalCodec, CodecError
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
if __name__=='__main__':unittest.main(verbosity=2)
