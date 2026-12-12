# sagrep gsa (xiaohuoche end) — relay 49267/49269 + 49311, 2026-12-12

Same copy in two places:
- layola13/gosa branch `sagrep-gsa-xiaohuoche`, `demos/sagrep-gsa-xiaohuoche/`
- layola13/sala branch `sagrep-gsa-xiaohuoche`, `demos/sagrep-gsa-xiaohuoche/`

Contents:
- `main.go` — sagrep Go source for the gosla (gsa) frontend:
  `-n/-i/-c/-l/-F`, `--`, files or stdin (`-` = stdin), binary
  detection, GNU grep exit codes 0/1/2, single-pass KMP scan.
- `build.sh` — verified build route (gosla emit + sa build-exe, pins
  inside; box paths).
- `RESULT-SAGREP-GSA-170.md` — verify/bench record: first version
  (toolchain hello green, emitter-surface blockers, 0 groups / 0 cells)
  plus the 49311 segment (enumerated verify 26/39 PASS, three-way 7/7,
  large 5/5, 8-grid readings, remaining emitter-surface gaps).
- `verify-probe.py` / `verify-probe2.py` — per-case enumeration probes
  mirroring sala demos/grep verify.py (21+5 cases; three-way+large 13).
- `probes/` — IO-unlock probe sources r1..r16 (.sla/.go text only).

Honest gaps (emitter surface, detail in RESULT):
- Error/binary messages go to stdout (no os.Stderr surface yet).
- `-r`/`--files` refused loudly rc2 (no directory-listing surface).
- Directory-as-file reports "No such file or directory" (no os.Stat /
  error-text surface to distinguish).
- Empty argv string is dropped by the args surface, so the
  empty-pattern guard is unreachable via argv.
- No emitted sagrep .sla included: for the gsa end the sa source is
  gosla-generated.
- No corpus, binaries, or caches included.
