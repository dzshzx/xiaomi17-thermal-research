#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Turn residue-preview.json into a tiered cleanup preview. Read-only; deletes nothing.

Tier 1: byte-identical to a tracked file (or to evidence being committed) with no device-path
        reference in the repo, generated shell-test exports, bytecode cache.
Tier 2: one-off session scaffolding and superseded drafts; not referenced by device path.
Tier 3: provenance unclear or intentionally kept observation tools; default keep.
Everything else: keep (raw evidence, backups, packages, referenced directories).
"""
import json, re, subprocess, sys
REPO, SRC, OUT = sys.argv[1:4]
pre = json.load(open(SRC))
by = {e["name"]: e for e in pre["entries"]}

def path_refs(name):
    pat = r"(/workspace/|tmp/eta/|eta/)" + re.escape(name) + r"([^A-Za-z0-9_.-]|$)"
    r = subprocess.run(["git", "-C", REPO, "grep", "-c", "-E", pat, "--", "."], capture_output=True, text=True)
    return sum(int(l.rsplit(":", 1)[1]) for l in r.stdout.splitlines() if ":" in l)

tier1 = {
 "identical to tracked file, no device-path reference": ["charge_only_observe.sh", "real_load_observe.sh", "stale_observe.sh", "lmh_matrix.sh", "trip_guard_observe.sh"],
 "identical to data/charge-soc/20261010 capture.sh / summarize.py (valid once that directory is committed)": ["charge_soc_readonly_20261010.sh", "summarize_charge_soc_20261010.py"],
 "generated phone-shell test exports, regenerable from the test scripts at the recorded commits; .out results kept": ["r6_export_bb.sh", "r6_export_safety.sh", "r6_export_tb.sh", "r7_export.sh", "r7_export_bb.sh", "r7_export_tb.sh", "xtc_export_test.sh"],
 "Python bytecode cache": ["__pycache__"],
}
tier2 = {
 "one-off patch / archive / closeout helpers from 10-06..10-08; results are in Git history": ["patch_ctl.py", "patch_ctl2.py", "patch_docs2.py", "patch_docs3.py", "patch_run.py", "patch_run2.py", "patch_run3.py", "patch_strip.py", "patch_ui2.py", "ctl_cand.sh", "archive_community_research.py", "archive_control_paths.py", "archive_strategy_engineering.py", "finalize-knowledge-evidence.py", "finalize-repository-prose-review.py", "finalize_gpu_encoder.py", "prepare-repository-prose-review.py", "repository-surface-audit.py", "sync-knowledge-closeout.py", "verify-knowledge-closeout.py", "verify-charge-lease-mutations.py", "capture-knowledge-closeout.py", "fetch-charge-lifetime-sources.py", "build_observation_evidence.py", "update_observation_docs.py", "add_perf_candidate_tests.py"],
 "older drafts of scripts whose current versions are tracked under scripts/ (contents differ)": ["xiaomi_thermal_codec.py", "gpu_profile_candidate.py", "perf_config_audit.py", "perf_ui_cap_candidate.py", "replay_quickcharge_baa.py", "replay_quickcharge_gate.py", "test_strategy_engineering.py", "module_incident_detect.py"],
 "draft Markdown superseded by tracked docs": ["community-research.md", "control-paths-findings.md", "strategy-engineering.md", "module-runtime-observation.md", "module-runtime-data-README.md", "module-observation-followup-1415.md", "handoff-xiaomi17-thermal-20261006-161533.md"],
 "same-day earlier power sampling attempt (11:04-11:14), superseded by power-analysis-20261020-1127; contains Scene database copies": ["power-analysis-20261020-1110"],
}
tier3 = {
 "2026-10-03 early reconnaissance dumps, provenance not recorded": ["a.txt", "b.txt", "bs.txt", "c1", "c2", "err.txt", "ext_dirs.txt", "f2.txt", "ge.txt", "installed.txt", "k1", "k2", "m1", "m2", "pkglist.txt", "r.txt", "s0.txt", "s1.txt", "s2.txt", "sc.txt", "sp.txt", "sr.txt", "t1", "t2", "uidmap.tsv", "w1", "w2", "x1", "x2", "y1", "y2", "ring_sorted.txt"],
 "observation tools intentionally left on device (memory/docs say not archived in scripts/)": ["cap_observe.sh", "cap_observe_fast.sh", "cpu_clamp_observe.sh", "charge_gate_observe.sh", "control_path_service_probe.sh", "cpu.sh", "dyntj_state_observe.sh", "module-monitor.sh"],
 "zero-byte timestamp reference files": ["ref2025", "ref2026"],
 "old release ZIP copy (GitHub Release is the distribution source)": ["xiaomi17_charge_thermal_v2.0.11.zip"],
}
out = {"generated": pre["generated"], "repo_head": pre["repo_head"], "deleted": [], "tiers": {}}
listed = set()
for tname, groups in (("tier1_recommended", tier1), ("tier2_optional", tier2), ("tier3_default_keep", tier3)):
    tt = {"groups": [], "alloc_bytes": 0, "entries": 0}
    for reason, names in groups.items():
        items = []
        for n in names:
            e = by.get(n)
            if not e:
                sys.exit(f"missing entry {n}")
            refs = path_refs(n)
            if tname == "tier1_recommended" and refs:
                sys.exit(f"tier1 entry {n} has {refs} device-path references")
            items.append({"name": n, "files": e["files"], "alloc_bytes": e["alloc_bytes"], "identical_to_tracked": e["identical_to_tracked"], "device_path_refs": refs, "newest_mtime": e["newest_mtime"]})
            tt["alloc_bytes"] += e["alloc_bytes"]; tt["entries"] += 1; listed.add(n)
        tt["groups"].append({"reason": reason, "items": items})
    out["tiers"][tname] = tt
keep = [e for e in pre["entries"] if e["name"] not in listed]
out["keep"] = {"entries": len(keep), "alloc_bytes": sum(e["alloc_bytes"] for e in keep), "names": [e["name"] for e in keep]}
json.dump(out, open(OUT, "w"), ensure_ascii=False, indent=1)
for k, v in out["tiers"].items():
    print(f"{k}: {v['entries']} entries, {v['alloc_bytes']/1048576:.1f} MiB")
print(f"keep: {out['keep']['entries']} entries, {out['keep']['alloc_bytes']/1048576:.1f} MiB")
