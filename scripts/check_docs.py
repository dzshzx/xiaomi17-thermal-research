#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "1 day"
# ///
"""Check Markdown local links and collapsed table rows, using only stdlib.

URLs, pure anchors, fenced examples and documented GitHub release-relative
links are outside filesystem validation. Does not fetch links or change files.
"""
import argparse
import re
import sys
import tempfile
from pathlib import Path
from urllib.parse import unquote, urlsplit

HOSTED = {'../../releases', '../../releases/latest'}
SKIP = {'.git', 'node_modules', '.venv', '__pycache__'}


def audit(root):
    issues = []
    files = [p for p in sorted(root.rglob('*.md'))
             if not any(part in SKIP for part in p.relative_to(root).parts)]
    checked = 0
    for path in files:
        fence = None
        for number, line in enumerate(path.read_text(encoding='utf-8').splitlines(), 1):
            stripped = line.lstrip()
            m = re.match(r'(`{3,}|~{3,})', stripped)
            if m:
                if fence is None: fence = m[1][0]
                elif m[1][0] == fence: fence = None
                continue
            if fence: continue
            if stripped.startswith('|') and re.search(r'\|\s*:?-{3,}:?\s*\|', stripped):
                if re.search(r'[^|:\-\s]', stripped):
                    issues.append(f'{path.relative_to(root)}:{number}: table header/separator/data share one line')
            # Ignore inline code so example link syntax is not treated as a link.
            visible = re.sub(r'(`+).*?\1', '', line)
            for match in re.finditer(r'!?\[[^\]]*\]\((<[^>]*>|[^\s)]+)', visible):
                target = match[1].strip('<>')
                parsed = urlsplit(target)
                if not parsed.path or parsed.scheme or target.startswith(('/', '//')):
                    continue
                target_path = unquote(parsed.path)
                if target_path in HOSTED: continue
                checked += 1
                if not (path.parent/target_path).exists():
                    issues.append(f'{path.relative_to(root)}:{number}: missing local target {target_path}')
    return files, checked, issues


def self_test():
    with tempfile.TemporaryDirectory(prefix='doc-links-') as tmp:
        root=Path(tmp); (root/'sub').mkdir()
        (root/'target.md').write_text('# target\n')
        (root/'sub/ok.md').write_text('[ok](../target.md)\n[dir](../sub/)\n[web](https://example.invalid/a)\n[fragment](#heading)\n`[example](absent.md)`\n```md\n[example](absent.md)\n```\n| A | B |\n|---|---|\n| 1 | 2 |\n')
        assert not audit(root)[2]
        (root/'sub/broken.md').write_text('[bad](gone.md)\n')
        assert any('missing local target' in x for x in audit(root)[2])
        (root/'sub/broken.md').write_text('| A | B | |---|---| | 1 | 2 |\n')
        assert any('share one line' in x for x in audit(root)[2])
    print('PASS docs positive/negative fixtures')


def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('--root',type=Path,default=Path(__file__).resolve().parents[1])
    parser.add_argument('--self-test',action='store_true')
    args=parser.parse_args()
    if args.self_test: self_test()
    files,links,issues=audit(args.root.resolve())
    for issue in issues: print(issue)
    print(f'Markdown files={len(files)} local_links={links} failures={len(issues)}')
    return int(bool(issues))

if __name__=='__main__': sys.exit(main())
