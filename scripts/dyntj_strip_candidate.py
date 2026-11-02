#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Build an OFFLINE thermal profile set that removes only the dynamic_ttj monitors.

Reads the stock /odm/etc thermal*.conf files, decodes them with the pinned-ELF
codec, deletes every section whose device field is exactly dynamic_ttj
(section names differ per scene: MONITOR-DYNAMIC-TTJ, CAMERA-MONITOR-DYNAMIC-TTJ,
GL-PHONE-DYNAMIC-TTJ ...; header through the byte before the next header) and
fails on any other section that mentions dynamic_ttj. Keeps every other byte, re-encodes with the source's
own codec kind and verifies decode(encode(x)) == x. Files without that section
are copied byte-for-byte. Control/map files are copied unchanged.

Writes only to a NEW output directory: encrypted files plus manifest.json
(source/output SHA-256, codec kind, removed section summary). Never installs,
mounts, restarts mi_thermald or writes a device node. Derived material is not
printed or stored.

With --strip-gpu the dedicated GPU monitors (algo_type monitor, device gpu,
sensor VIRTUAL-SENSOR-FORMULA) are removed as well, using the schema-checked
patch() of gpu_profile_candidate.py; mixed safety sections that also name gpu
(BCL and similar) are kept byte-for-byte.

With --strip-charge the wired-charge throttles are removed as well (monitor/device=battery
and sic/device=thermal_fcc_override, schema-checked by charge_profile_candidate.py);
wireless, BCL and other mixed sections are kept byte-for-byte.

Usage: dyntj_strip_candidate.py MI_THERMALD_ELF ODM_ETC_DIR NEW_OUTPUT_DIR [--strip-gpu] [--strip-charge]
"""
import argparse, hashlib, json, pathlib, re, sys
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from xiaomi_thermal_codec import ThermalCodec, CodecError  # noqa: E402
import gpu_profile_candidate  # noqa: E402
import charge_profile_candidate  # noqa: E402

DEVICE = 'dynamic_ttj'
CONTROL = re.compile(r"thermal-(?:map(?:-[a-z]+)?|region-map)\.conf")


def strip(plain):
    headers = list(re.finditer(rb'(?m)^\[([^\]\r\n]+)\][ \t]*\r?$', plain))
    out = bytearray(); last = 0; removed = []
    for i, h in enumerate(headers):
        end = headers[i + 1].start() if i + 1 < len(headers) else len(plain)
        body = plain[h.start():end]
        if DEVICE.encode() not in body:
            continue
        fields = {}; dup = False
        for line in body.decode().splitlines()[1:]:
            parts = line.split('#', 1)[0].split()
            if parts:
                dup |= parts[0] in fields
                fields[parts[0]] = parts[1:]
        if dup or fields.get('device') != [DEVICE] or fields.get('algo_type') != ['monitor']:
            raise CodecError('dynamic_ttj appears in an unsupported section: ' + h[1].decode())
        rec = {'section': h[1].decode()}
        rec.update({k: fields.get(k) for k in ('sensor', 'trig', 'clr', 'target')})
        removed.append(rec)
        out += plain[last:h.start()]; last = end
    out += plain[last:]
    return bytes(out), removed


def strip_gpu(new_plain, name, rec, removed):
    try:
        new_plain, grec = gpu_profile_candidate.patch(new_plain)
    except gpu_profile_candidate.ProfileError as e:
        raise CodecError('gpu strip failed in %s: %s' % (name, e))
    rec['removed_gpu'] = [g['section'] for g in grec['removed']]
    rec['retained_mixed_gpu'] = [g['section'] for g in grec['retained_mixed_gpu_sections']]
    removed = removed + [{'section': x, 'device': 'gpu'} for x in rec['removed_gpu']]
    return new_plain, removed


def strip_charge(new_plain, name, rec, removed):
    try:
        new_plain, crec = charge_profile_candidate.patch(new_plain)
    except charge_profile_candidate.ProfileError as e:
        raise CodecError('charge strip failed in %s: %s' % (name, e))
    rec['removed_charge'] = [c['section'] for c in crec['removed']]
    rec['retained_other_charge'] = crec['retained_other_charge_sections']
    removed = removed + [{'section': c['section'], 'device': c['device']} for c in crec['removed']]
    return new_plain, removed


def check_stripped(new_plain, name, a):
    if DEVICE.encode() in new_plain:
        raise CodecError('dynamic_ttj still present after strip: ' + name)
    if a.strip_gpu and any(gpu_profile_candidate.devices(b) == ['gpu'] for b in gpu_profile_candidate.blocks(new_plain)):
        raise CodecError('dedicated gpu monitor still present: ' + name)
    if a.strip_charge and any(d in ('battery', 'thermal_fcc_override') for b in gpu_profile_candidate.blocks(new_plain) for d in gpu_profile_candidate.devices(b)):
        raise CodecError('charge throttle still present: ' + name)


def reencode(codec, new_plain, kind, name):
    out = codec.encrypt(new_plain, kind)
    back, kind2 = codec.decode(out)
    if back != new_plain or kind2 != kind:
        raise CodecError('re-encode round-trip failed: ' + name)
    return out


def patch_profile(codec, b, name, rec, a):
    """Decode one scene profile, strip the selected sections and re-encode when anything was removed."""
    plain, kind = codec.decode(b)
    new_plain, removed = strip(plain)
    rec.update(codec=kind, removed=removed)
    if a.strip_gpu:
        new_plain, removed = strip_gpu(new_plain, name, rec, removed)
    if a.strip_charge:
        new_plain, removed = strip_charge(new_plain, name, rec, removed)
    if not removed:
        return b
    check_stripped(new_plain, name, a)
    out = reencode(codec, new_plain, kind, name)
    rec['plain_removed_bytes'] = len(plain) - len(new_plain)
    return out


def process_file(codec, path, a):
    if path.is_symlink():
        raise CodecError('symlink source refused')
    b = path.read_bytes(); rec = {'name': path.name, 'source_sha256': hashlib.sha256(b).hexdigest()}
    if CONTROL.fullmatch(path.name):
        out = b; rec.update(codec='control-passthrough', removed=[])
    else:
        out = patch_profile(codec, b, path.name, rec, a)
    rec['output_sha256'] = hashlib.sha256(out).hexdigest()
    rec['changed'] = out != b
    return path.name, out, rec


def build_manifest(codec, a, recs):
    return {
        'scope': 'Offline candidate: remove MONITOR-DYNAMIC-TTJ only; all other bytes kept; not installed',
        'elf_sha256': codec.elf_sha256,
        'file_count': len(recs),
        'changed_count': sum(r['changed'] for r in recs),
        'removed_targets': sorted({t for r in recs for s in r['removed'] if s.get('device') not in ('gpu', 'battery', 'thermal_fcc_override') for t in (s.get('target') or [])}),
        'strip_gpu': a.strip_gpu,
        'removed_gpu_sections': sum(len(r.get('removed_gpu', [])) for r in recs),
        'retained_mixed_gpu_sections': sum(len(r.get('retained_mixed_gpu', [])) for r in recs),
        'strip_charge': a.strip_charge,
        'removed_charge_sections': sum(len(r.get('removed_charge', [])) for r in recs),
        'retained_other_charge_sections': sum(len(r.get('retained_other_charge', [])) for r in recs),
        'files': recs,
    }


def main():
    p = argparse.ArgumentParser(); p.add_argument('elf'); p.add_argument('source_directory'); p.add_argument('new_output_directory')
    p.add_argument('--strip-gpu', action='store_true')
    p.add_argument('--strip-charge', action='store_true')
    a = p.parse_args()
    codec = ThermalCodec(a.elf)
    src = pathlib.Path(a.source_directory).resolve(); dst = pathlib.Path(a.new_output_directory).resolve()
    if dst.exists() or dst == src or src in dst.parents:
        raise CodecError('new output must be a separate, non-existing directory')
    files = [process_file(codec, path, a) for path in sorted(src.glob('thermal*.conf'))]
    if not files:
        raise CodecError('no source config files')
    dst.mkdir(parents=True)
    for name, out, _ in files:
        (dst / name).write_bytes(out)
    manifest = build_manifest(codec, a, [r for _, _, r in files])
    (dst / 'manifest.json').write_text(json.dumps(manifest, ensure_ascii=False, indent=1) + '\n')
    print('DYNTJ_STRIP_PASS:', manifest['file_count'], 'files,', manifest['changed_count'], 'changed, targets', manifest['removed_targets'],
          '| gpu removed', manifest['removed_gpu_sections'], 'mixed kept', manifest['retained_mixed_gpu_sections'],
          '| charge removed', manifest['removed_charge_sections'], 'other charge kept', manifest['retained_other_charge_sections'])


if __name__ == '__main__':
    main()
