#!/usr/bin/env bash
# Manual-install host. Nix packages provide an equivalent host with an absolute
# executable path. BASE16_THEME_FILE overrides the per-machine snapshot path.
set -euo pipefail
exec "${BASE16CHANGER_BIN:-base16changer}" -browser-host
