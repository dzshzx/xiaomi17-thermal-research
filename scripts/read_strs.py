#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
import struct
d = open('/data/local/tmp/thermal_work/mi_thermald', 'rb').read()
def s(va, ml=160):
    e = d.index(b'\0', va); return d[va:min(e, va+ml)].decode('utf-8', 'replace')
targets = [0x8dc9, 0x77b6, 0x6b45, 0x6e10, 0x6e4a, 0x84cf, 0x5ca6, 0x8517, 0x6799, 0x8254, 0x4693, 0x8ae6]
for va in targets:
    print("  %#08x  %r" % (va, s(va)))
