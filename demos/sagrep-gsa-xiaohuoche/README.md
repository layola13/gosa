# sagrep gsa (xiaohuoche end) — relay 49267/49269, 2026-12-12

Same copy in two places:
- layola13/gosa branch `sagrep-gsa-xiaohuoche`, `demos/sagrep-gsa-xiaohuoche/`
- layola13/sala branch `sagrep-gsa-xiaohuoche`, `demos/sagrep-gsa-xiaohuoche/`

Contents:
- `main.go` — sagrep Go source for the gosla (gsa) frontend, IO-unlock
  segment minimal version: `-n/-i/-c/-l/-F`, files or stdin, GNU grep
  exit codes 0/1/2. Known gaps (file header): errors on stdout (no
  os.Stderr surface yet), no binary detection, no `-r`/`--files` yet.
- `RESULT-SAGREP-GSA-170.md` — verify/bench record of the first version:
  toolchain hello green; sagrep itself did not run then (gosla emitter
  surface gaps), 对拍 0 组、八格 0 格. Build route and toolchain pins inside.
- `probes/` — IO-unlock probe sources r1..r16 (.sla/.go text only); these
  are the frontend sa-surface probes behind main.go.

Honest gaps at submission:
- No standalone build script exists in the local tree; the build route
  (gosla emit + sa build-exe, SA_STD_DIR/SA_PLUGIN_DEV pins) is documented
  in RESULT-SAGREP-GSA-170.md.
- No emitted sagrep .sla is included: for the gsa end the sa source is
  gosla-generated, and no emitted copy existed locally at submission.
- IO-unlock segment RESULT had not landed yet; main.go is newer than the
  RESULT and its verify/bench record is still pending.
- No corpus, binaries, or caches included.
