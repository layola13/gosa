#!/bin/sh
# Build sagrep gsa: gosla emit + sa build-exe.
# Pins verified 2026-12-12 (49743 segment): gosla-scan is the
# scan-opt build (gosa main 4af9fc56);
# SA_STD_DIR = sci dd853f20 sa_std; SLA_STD_DIR = parent of the
# complete sla_std (imports are "sla_std/str.sla").
set -eu
cd "$(dirname "$0")"
export PATH=/tools/zig:$PATH
export SA_PLUGIN_DEV=1
export SA_STD_DIR=/media/vdb/xiaohuoche/clxxi-landing-review/sci-dd853f20/sa_std
export SLA_STD_DIR=/home/ctyun/sa_all/sa_plugin_sla
GOSLA=${GOSLA:-/media/vdb/xiaohuoche/gosla-scan-opt/gosla-scan}
SA=${SA:-/media/vdb/xiaohuoche/clxxi-landing-review/sci-dd853f20/zig-out/bin/sa}
"$GOSLA" emit main.go -o main.sla
"$SA" build-exe main.sla -o sagrep-gsa
