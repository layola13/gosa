#!/usr/bin/env python3
"""sci sections of verify.py correctness(), per-case enumeration."""
import os, subprocess, sys
from pathlib import Path
BIN = str(Path(sys.argv[1]).resolve())
SCI = Path('/media/vdb/beacon-work/sci/src')
WORDS = ('allocator', 'pub fn', 'error.OutOfMemory')
ENV = dict(os.environ, LC_ALL='C')
ENV.pop('RIPGREP_CONFIG_PATH', None)
RG = ['rg', '-F', '--color=never', '--no-heading', '--no-unicode']
def run(cmd, cwd):
    try:
        return subprocess.run(cmd, input=b'', cwd=cwd, env=ENV, timeout=120, capture_output=True)
    except subprocess.TimeoutExpired as e:
        class R: pass
        r = R(); r.returncode = -99; r.stdout = e.stdout or b''; r.stderr = b'TIMEOUT'
        return r
npass = 0; total = 0
for word in WORDS:
    total += 1
    base = [[BIN, '-Frn'], ['grep', '-Frn'], [*RG, '-n', '--hidden', '--no-ignore', '--with-filename'], [*RG, '-n', '--hidden', '--no-ignore', '--with-filename', '-j1']]
    outputs = [run([*cmd, '--', word, '.'], SCI) for cmd in base]
    rows = [sorted(r.stdout.split(b'\n')) for r in outputs]
    ok = all(row == rows[0] for row in rows) and all(not r.stderr for r in outputs) and all(r.returncode == 0 for r in outputs)
    npass += ok
    print(f"SCI-rn {word!r} {'PASS' if ok else 'FAIL'} lines {[len(r)-1 for r in rows]} rc {[r.returncode for r in outputs]} err {[r.stderr[:60] for r in outputs]}")
    if not ok:
        a, b = set(rows[0]), set(rows[1])
        print('  only-sagrep:', sorted(a-b)[:5])
        print('  only-grep:', sorted(b-a)[:5])
for cwd, path, word in [(SCI, '.', 'allocator')]:
    total += 1
    commands = [[BIN, '-Frl'], ['grep', '-Frl'], [*RG, '-l', '--hidden', '--no-ignore']]
    outputs = [run([*cmd, '--', word, path], cwd) for cmd in commands]
    rows = [sorted(line.removeprefix(b'./') for line in r.stdout.split(b'\n')) for r in outputs]
    ok = rows[0] == rows[1] == rows[2] and all(r.returncode == 0 for r in outputs)
    npass += ok
    print(f"SCI-l {'PASS' if ok else 'FAIL'} lines {[len(r)-1 for r in rows]} rc {[r.returncode for r in outputs]}")
    if not ok:
        print('  only-sagrep:', sorted(set(rows[0])-set(rows[1]))[:5])
        print('  only-grep:', sorted(set(rows[1])-set(rows[0]))[:5])
    total += 1
    commands = [[BIN, '--files'], ['rg', '--files', '--hidden', '--no-ignore']]
    outputs = [run([*cmd, '--', path], cwd) for cmd in commands]
    rows = [sorted(line.removeprefix(b'./') for line in r.stdout.split(b'\n')) for r in outputs]
    ok = rows[0] == rows[1] and all(r.returncode == 0 for r in outputs)
    npass += ok
    print(f"SCI-files {'PASS' if ok else 'FAIL'} lines {[len(r)-1 for r in rows]} rc {[r.returncode for r in outputs]} err {[r.stderr[:60] for r in outputs]}")
    if not ok:
        print('  only-sagrep:', sorted(set(rows[0])-set(rows[1]))[:5])
        print('  only-rg:', sorted(set(rows[1])-set(rows[0]))[:5])
print(f"TOTAL {npass}/{total}")
