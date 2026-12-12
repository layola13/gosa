# sagrep gsa (xiaohuoche end) — relay 49267/49269 + 49311 + 49605 + 49743, 2026-12-12

Same copy in two places:
- layola13/gosa branch `sagrep-gsa-xiaohuoche`, `demos/sagrep-gsa-xiaohuoche/`
- layola13/sala branch `sagrep-gsa-xiaohuoche`, `demos/sagrep-gsa-xiaohuoche/`

Contents:
- `main.go` — sagrep Go source for the gosla (gsa) frontend:
  `-r/-n/-i/-c/-l/-F`, `--files`, `--`, files or stdin (`-` = stdin),
  binary detection, GNU grep exit codes 0/1/2, errors and the
  binary-match message on stderr, recursion via an explicit
  os.ReadDir stack, strings.Index (Horspool) scan jumping past
  matched line ends, -i via one strings.ToLower pass, binary
  detection via bytes.IndexByte. Requires the scan-opt emitter
  (gosa main 4af9fc56; bulk ReadFile/ToLower/concat, array skip
  tables) on top of the ReadDir/stderr/Contains unlock.
- `build.sh` — verified build route (gosla emit + sa build-exe, pins
  inside; box paths).
- `RESULT-SAGREP-GSA-170.md` — verify/bench record: first version
  (toolchain hello green, emitter-surface blockers, 0 groups / 0
  cells), the 49311 segment (enumerated verify 26/39 PASS, 8-grid
  readings, remaining emitter-surface gaps), and the 49605 segment
  (verify 43/44 enumerated incl. sci sections, 8-grid rerun), and
  the 49743 segment (bottleneck profile, main.go + emitter
  speedups, verify 43/44, 8-grid 18–179× rg).
- `verify-probe.py` / `verify-probe2.py` / `verify-probe3.py` —
  per-case enumeration probes mirroring sala demos/grep verify.py
  (21+5 cases; three-way+large 13; sci -Frn/-l/--files 5).
- `probes/` — IO-unlock probe sources r1..r16 (.sla/.go text only).

Honest gaps (detail in RESULT):
- Empty argv string is dropped by the sci args surface, so the
  empty-pattern guard is unreachable via argv (verify S1).
- In-tree file symlinks are searched/listed (grep -r / rg --files
  skip them; DirEntry exposes no kind, os.Stat is lstat, and
  os.Readlink is not wired). Unreadable in-tree files are skipped
  silently in recursion.
- -i line printing assumes ASCII (strings.ToLower is Unicode).
- No emitted sagrep .sla included: for the gsa end the sa source is
  gosla-generated.
- No corpus, binaries, or caches included.
