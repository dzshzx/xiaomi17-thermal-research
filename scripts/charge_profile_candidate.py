#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""Build an OFFLINE profile candidate that removes mi_thermald's wired-charge throttles.

Removes only two kinds of validated sections:
  - algo_type monitor, device battery, sensor VIRTUAL-SENSOR-FORMULA
      (MONITOR-BAT and scene-prefixed variants: drives cooling_device "battery" =
       wired_ctrl_limit, the 15-level per-path current table)
  - algo_type sic, device thermal_fcc_override, sensor VIRTUAL-SENSOR-FORMULA
      (SIC-BAT and variants: PID on body temperature writing wired_chg_curr;
       300-1000 mA above 45.5 C in the normal scene)
Sections naming other charge devices (wireless_charge, wls_*, charger temp,
BCL, TEMP_AWARE) are kept byte-for-byte. Unknown schemas fail.
Never mounts, installs, reloads mi_thermald or writes a control node.
"""
import re

from gpu_profile_candidate import ProfileError, blocks, devices

ALLOWED_MON = {'algo_type', 'sensor', 'device', 'polling', 'trig', 'clr', 'target', 'reverse'}
ALLOWED_SIC = {'algo_type', 'sensor', 'device', 'polling', 'proportion', 'trig', 'clr', 'target', 'ks', 'ki', 'kc', 'max', 'min'}


def _ints(b, key):
    try:
        return [int(x) for x in b.fields[key]]
    except (ValueError, KeyError) as e:
        raise ProfileError(f'invalid {key} in {b.name}') from e


def validate_bat_monitor(b):
    f = b.fields
    if b.duplicate_keys:
        raise ProfileError('duplicate field in battery monitor ' + b.name)
    if f.get('algo_type') != ['monitor'] or f.get('sensor') != ['VIRTUAL-SENSOR-FORMULA']:
        raise ProfileError('unsupported battery monitor ' + b.name)
    if set(f) - ALLOWED_MON:
        raise ProfileError('unknown battery monitor fields ' + b.name)
    trig, clr, target = (_ints(b, k) for k in ('trig', 'clr', 'target'))
    if not trig or not len(trig) == len(clr) == len(target):
        raise ProfileError('battery monitor threshold/target length mismatch ' + b.name)
    # targets are wired_ctrl_limit levels * 100 (+ optional 1-digit sub-level): 500..1515 observed
    if any(v < 0 or v > 1600 for v in target):
        raise ProfileError('battery monitor target outside inspected 0..1600 ' + b.name)


def validate_sic_fcc(b):
    f = b.fields
    if b.duplicate_keys:
        raise ProfileError('duplicate field in sic section ' + b.name)
    if f.get('algo_type') != ['sic'] or f.get('sensor') != ['VIRTUAL-SENSOR-FORMULA']:
        raise ProfileError('unsupported sic controller ' + b.name)
    if set(f) - ALLOWED_SIC:
        raise ProfileError('unknown sic fields ' + b.name)
    trig, clr, target, mx, mn = (_ints(b, k) for k in ('trig', 'clr', 'target', 'max', 'min'))
    if not trig or not len(trig) == len(clr) == len(target) == len(mx) == len(mn):
        raise ProfileError('sic length mismatch ' + b.name)
    if any(a < 0 or a > 30000 for a in mx + mn):
        raise ProfileError('sic current bound outside 0..30000 mA ' + b.name)


WIRED = ('battery', 'thermal_fcc_override')


def classify(src):
    """Validated wired-charge sections to remove, and sections naming other charge devices."""
    remove = []
    kept_other_charge = []
    for b in src:
        dev = devices(b)
        if dev == ['battery']:
            validate_bat_monitor(b); remove.append(b)
        elif dev == ['thermal_fcc_override']:
            validate_sic_fcc(b); remove.append(b)
        elif any(d in WIRED for d in dev):
            raise ProfileError('charge device in mixed section: ' + b.name)
        elif any(re.search(r'charg|wls|wireless', d) for d in dev):
            kept_other_charge.append(b)
    return remove, kept_other_charge


def cut(blob, remove):
    """blob without the byte ranges of the given sections."""
    result = bytearray(); cursor = 0
    for b in remove:
        result.extend(blob[cursor:b.start]); cursor = b.end
    result.extend(blob[cursor:])
    return bytes(result)


def patch(blob):
    remove, kept_other_charge = classify(blocks(blob))
    out = cut(blob, remove)
    for b in blocks(out) if remove else []:
        if any(d in WIRED for d in devices(b)):
            raise ProfileError('charge section survived patch: ' + b.name)
    return out, {'removed': [{'section': b.name, 'device': devices(b)[0], 'algo': b.fields['algo_type'][0]} for b in remove],
                 'retained_other_charge_sections': [b.name for b in kept_other_charge]}
