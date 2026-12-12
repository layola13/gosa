#!/usr/bin/env python3
"""Extended verify enumeration: verify.py three-way + large sections,
per-case PASS/FAIL instead of assert-on-first-failure."""
import os, subprocess, sys, tempfile
from pathlib import Path
BIN = Path(sys.argv[1]).resolve()
ENV = dict(os.environ, LC_ALL='C')
ENV.pop('RIPGREP_CONFIG_PATH', None)
RG = ['rg', '-F', '--color=never', '--no-heading', '--no-unicode']
def run(cmd, cwd, data=None):
    try:
        return subprocess.run(cmd, input=data if data is not None else b'', cwd=cwd, env=ENV, timeout=60, capture_output=True)
    except subprocess.TimeoutExpired as e:
        class R: pass
        r = R(); r.returncode = -99; r.stdout = e.stdout or b''; r.stderr = b'TIMEOUT'
        return r
with tempfile.TemporaryDirectory() as td:
    s = Path(td)
    cases = {
        'text': b'needle\nNeEdLe\nnot it\nneedle needle\n\nlast needle',
        'empty': b'',
        'long': b'x' * 65534 + b'needle' + b'y' * 190000 + b'\nNEEDLE',
        'literal': b'a.b\naxb\n-leading\n',
    }
    large = b'x' * (2 * 1024 * 1024) + b'needle needle\n'
    cases['large'] = large * 5 + b'last needle'
    cases['large-binary'] = cases['large'] + b'\x00needle'
    for n, d in cases.items():
        (s / n).write_bytes(d)
    npass = 0
    total = 0
    for options, pattern, paths, data in [
        (['-n'], 'needle', ['text'], None),
        (['-ni'], 'needle', ['text', 'long'], None),
        (['-c'], 'needle', ['text', 'long'], None),
        (['-n'], 'needle', [], cases['text']),
        (['-n'], 'needle', ['empty'], None),
        (['-n'], 'a.b', ['literal'], None),
        (['-n'], '-leading', ['literal'], None),
    ]:
        total += 1
        commands = [[str(BIN)], ['grep', '-F'], RG]
        if len(paths) > 1:
            commands[-1] = [*RG, '-j1']
        outputs = [run([*cmd, *options, '--', pattern, *paths], s, data) for cmd in commands]
        ok = len({(r.returncode, r.stdout, r.stderr) for r in outputs}) == 1
        npass += ok
        print(f"T{total} {'PASS' if ok else 'FAIL'} {options} {pattern!r} {paths} rc {[r.returncode for r in outputs]} out {[len(r.stdout) for r in outputs]}")
    for options in ([], ['-c'], ['-n'], ['-i'], ['-l']):
        total += 1
        args = [*options, '--', 'needle', 'large']
        e = run(['grep', '-F', *args], s)
        a = run([str(BIN), *args], s)
        ok = (a.stdout, a.stderr, a.returncode) == (e.stdout, e.stderr, e.returncode)
        npass += ok
        print(f"L{options} {'PASS' if ok else 'FAIL'} rc {a.returncode}/{e.returncode} out {len(a.stdout)}/{len(e.stdout)}B err {a.stderr[:60]!r}")
    total += 1
    a = run([str(BIN), '--', 'needle', 'large-binary'], s)
    ok = not a.stdout and a.stderr == b'Binary file large-binary matches\n'
    npass += ok
    print(f"LB {'PASS' if ok else 'FAIL'} rc {a.returncode} out {a.stdout[:60]!r} err {a.stderr[:60]!r}")
    print(f"TOTAL {npass}/{total}")
