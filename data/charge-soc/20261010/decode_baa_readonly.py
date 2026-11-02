#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Offline decode of the pinned device's BAA config; no active control writes.
Only original built-in config material is used. It is not printed or saved.
This script intentionally has no configuration-edit or deployment mode.
"""
import argparse, base64, hashlib, json, pathlib, subprocess
PIN = '91726ff1d31b844d575831bf437f4edd3d475dd870b4f0216373fa9300d531f9'
p = argparse.ArgumentParser()
p.add_argument('library')
p.add_argument('config_dir')
p.add_argument('output_dir')
a = p.parse_args()
lib = pathlib.Path(a.library).read_bytes()
assert hashlib.sha256(lib).hexdigest() == PIN, 'Uninspected library'
src = pathlib.Path(a.config_dir).resolve()
dst = pathlib.Path(a.output_dir).resolve()
assert not dst.exists() and dst != src and src not in dst.parents
# Symbol AESEncryption::KEY is a libc++ short string at VA/file offset 0x30000.
# Checked LOAD mappings for this exact ELF. Decrypt code 0x10b44 uses the
# first 16 decoded bytes as IV, the remainder as AES-CBC ciphertext.
obj = lib[0x30000:0x30018]
assert not(obj[0] & 1) and obj[0] >> 1 == 16
material = obj[1:17]
prepared = []
for name in ['BAA_config_common.json', 'BAA_config_pudding.json']:
    raw = (src/name).read_bytes()
    assert raw.startswith(b'BAA_ENC:')
    b = base64.b64decode(raw[8:].strip(), validate=True)
    iv, cipher = b[:16], b[16:]
    assert len(iv) == 16 and cipher and len(cipher) % 16 == 0
    cmd = ['openssl', 'enc', '-aes-128-cbc', '-nopad', '-K', material.hex(), '-iv', iv.hex()]
    proc = subprocess.run(cmd+['-d'], input=cipher, capture_output=True)
    assert proc.returncode == 0, 'Decryption failed'
    padded = proc.stdout
    n = padded[-1]
    assert 1 <= n <= 16 and padded[-n:] == bytes([n])*n
    plain = padded[:-n]
    json.loads(plain)
    enc = subprocess.run(cmd, input=padded, capture_output=True)
    assert enc.returncode == 0 and enc.stdout == cipher, 'Ciphertext roundtrip failed'
    prepared.append((name, plain, {'name': name, 'source_sha256': hashlib.sha256(raw).hexdigest(), 'plain_sha256': hashlib.sha256(plain).hexdigest(), 'exact_cipher_roundtrip': True}))
dst.mkdir(parents=True)
for name, plain, record in prepared:
    (dst/name).write_bytes(plain)
(dst/'manifest.json').write_text(json.dumps({'library_sha256': PIN, 'scope': 'offline source decode, no live RAM extraction and no deployment', 'files': [r for _,_,r in prepared]}, indent=2)+'\n')
print('Validated and decoded', len(prepared), 'source files; no live settings changed.')
