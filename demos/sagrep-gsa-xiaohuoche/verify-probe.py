#!/usr/bin/env python3
"""Per-case verify enumeration (mirror of sala demos/grep verify.py queries,
but report every case instead of asserting on first failure)."""
import os, subprocess, sys, tempfile
from pathlib import Path
BIN = Path(sys.argv[1]).resolve()
ENV = dict(os.environ, LC_ALL='C')
def run(cmd, cwd, data=None):
    try:
        return subprocess.run(cmd, input=data if data is not None else b'', cwd=cwd, env=ENV, timeout=30, capture_output=True)
    except subprocess.TimeoutExpired as e:
        class R: pass
        r=R(); r.returncode=-99; r.stdout=e.stdout or b''; r.stderr=b'TIMEOUT'
        return r
with tempfile.TemporaryDirectory() as td:
    s = Path(td)
    (s/'tree/sub').mkdir(parents=True)
    cases = {
        'text': b'needle\nNeEdLe\nnot it\nneedle needle\n\nlast needle',
        'empty': b'', 'binary': b'needle\x00data\nneedle\n',
        'binary-miss': b'data\x00\n',
        'late-nul': b'needle\n' + b'x'*200000 + b'\x00needle\n',
        'long': b'x'*65534 + b'needle' + b'y'*190000 + b'\nNEEDLE',
        'literal': b'a.b\naxb\n-leading\n',
        'tree/sub/text': b'needle\n', 'tree/.hidden': b'needle\n',
        'tree/miss': b'not it\n',
    }
    large = b'x'*(2*1024*1024) + b'needle needle\n'
    cases['large'] = large*5 + b'last needle'
    cases['large-binary'] = cases['large'] + b'\x00needle'
    for n, d in cases.items(): (s/n).write_bytes(d)
    (s/'tree/link').symlink_to('sub', target_is_directory=True)
    (s/'link-root').symlink_to('tree', target_is_directory=True)
    queries = [
        (['needle','text'],None),(['-ni','needle','text'],None),
        (['-Fnc','needle','text','long','empty'],None),
        (['-n','needle','long'],None),(['-in','needle','long'],None),
        (['needle','empty'],None),(['x','text'],None),
        (['a.b','literal'],None),(['--','-leading','literal'],None),
        (['needle','binary'],None),(['needle','binary-miss'],None),
        (['-c','needle','binary'],None),
        (['-n','needle'],cases['text']),(['-inc','NEEDLE','-'],cases['text']),
        (['needle'],cases['binary']),(['needle','text','-'],cases['text']),
        (['-r','needle','tree'],None),(['-r','needle','link-root/'],None),
        (['needle','absent'],None),(['needle','text','absent'],None),
        (['needle','tree'],None),
    ]
    npass = 0
    for i,(args,data) in enumerate(queries):
        e = run(['grep','-F',*args], s, data)
        a = run([str(BIN),*args], s, data)
        lo, ro = a.stdout, e.stdout
        if '-r' in args: lo, ro = sorted(lo.splitlines()), sorted(ro.splitlines())
        se = a.stderr.replace(b'sagrep:', b'grep:', 1)
        if se.startswith(b'Binary file ') and se.endswith(b' matches\n'):
            se = b'grep: ' + se[len(b'Binary file '):-len(b' matches\n')] + b': binary file matches\n'
        ok = a.returncode==e.returncode and lo==ro and se==e.stderr
        npass += ok
        print(f"Q{i+1:02d} {'PASS' if ok else 'FAIL'} {args} rc {a.returncode}/{e.returncode} "
              f"out {len(a.stdout)}/{len(e.stdout)}B err {a.stderr[:80]!r}/{e.stderr[:80]!r}")
        if not ok and lo!=ro and len(a.stdout)<300 and len(e.stdout)<300:
            print(f"     got-out={a.stdout!r} exp-out={e.stdout!r}")
    for j,(args,data,status,err) in enumerate([
        (['','text'],None,2,b'empty pattern'),
        (['-q','needle'],None,2,b'unsupported option'),
        ([],None,2,b'usage:'),
        (['needle','late-nul'],None,0,b'Binary file late-nul matches\n'),
        (['needle'],cases['late-nul'],0,b'Binary file (standard input) matches\n'),
    ]):
        a = run([str(BIN),*args], s, data)
        ok = a.returncode==status and not a.stdout and err in a.stderr
        npass += ok
        print(f"S{j+1} {'PASS' if ok else 'FAIL'} {args} rc {a.returncode}/{status} out={a.stdout[:80]!r} err={a.stderr[:80]!r}")
    print(f"TOTAL {npass}/26")
