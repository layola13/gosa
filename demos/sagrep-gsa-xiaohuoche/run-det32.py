#!/usr/bin/env python3
import subprocess, statistics, os, time, json
SEG = "/media/vdb/xiaohuoche/sagrep-gsa-58924"
SRC = "/media/vdb/beacon-work/sci/src"
SAG = f"{SEG}/work/bin/sagrep"
DET = f"{SEG}/work/bin/det32"
base = dict(os.environ, LC_ALL="C")
allow = dict(base, SA_POLICY_ALLOW_ALL="1")
audit = dict(base, SA_POLICY_JSON=json.dumps({"permissions":{"fs":{"mode":"audit"}}}))
scoped = dict(base, SA_POLICY_JSON=json.dumps({"permissions":{"fs":{"read":["/media/vdb/beacon-work"]}}}))
# (argv, env)
CELLS = {
 "sagrep-files": ([SAG, "--files", "--", SRC], allow),
 "sagrep-l": ([SAG, "-r", "-l", "--", "allocator", SRC], allow),
 "sagrep-c": ([SAG, "-r", "-c", "--", "allocator", SRC], allow),
 "sagrep-r": ([SAG, "-r", "--", "allocator", SRC], allow),
 "sagrep-r-nomatch": ([SAG, "-r", "--", "needle-xyz-none", SRC], allow),
 "sagrep-l-audit": ([SAG, "-r", "-l", "--", "allocator", SRC], audit),
 "sagrep-r-audit": ([SAG, "-r", "--", "allocator", SRC], audit),
 "sagrep-l-scoped": ([SAG, "-r", "-l", "--", "allocator", SRC], scoped),
 "sagrep-r-scoped": ([SAG, "-r", "--", "allocator", SRC], scoped),
 "rg-r-j1": (["rg", "-F", "--hidden", "--no-ignore", "-j1", "--", "allocator", SRC], base),
 "rg-r-j8": (["rg", "-F", "--hidden", "--no-ignore", "-j8", "--", "allocator", SRC], base),
 "rg-l-j8": (["rg", "-F", "--hidden", "--no-ignore", "-j8", "-l", "--", "allocator", SRC], base),
 "grep-r": (["grep", "-rF", "--", "allocator", SRC], base),
 "grep-l": (["grep", "-rlF", "--", "allocator", SRC], base),
 "c-walk": ([DET, "walk", SRC, "allocator"], base),
 "c-open": ([DET, "open", SRC, "allocator"], base),
 "c-stat": ([DET, "stat", SRC, "allocator"], base),
 "c-read": ([DET, "read", SRC, "allocator"], base),
 "c-read2": ([DET, "read2", SRC, "allocator"], base),
 "c-l": ([DET, "l", SRC, "allocator"], base),
 "c-r": ([DET, "r", SRC, "allocator"], base),
 "c-par8l": ([DET, "par8l", SRC, "allocator"], base),
 "c-par8r": ([DET, "par8r", SRC, "allocator"], base),
}
for k in ("sagrep-r", "sagrep-l-scoped", "c-r", "c-l"):
    argv, env = CELLS[k]
    r = subprocess.run(argv, env=env, capture_output=True)
    print(k, "rc", r.returncode, "lines", r.stdout.count(b"\n"), r.stderr.decode().strip()[:100], flush=True)
print("load", open("/proc/loadavg").read().split()[:3], flush=True)
times = {k: [] for k in CELLS}
names = list(CELLS)
for rnd in range(16):
    order = names[rnd % len(names):] + names[:rnd % len(names)]
    for k in order:
        argv, env = CELLS[k]
        t = time.perf_counter_ns()
        subprocess.run(argv, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if rnd > 0:
            times[k].append((time.perf_counter_ns() - t) / 1e6)
for k in names:
    v = sorted(times[k])
    print(f"{k:18s} median {statistics.median(v):8.2f} ms  min {v[0]:8.2f}")
print("load", open("/proc/loadavg").read().split()[:3])
