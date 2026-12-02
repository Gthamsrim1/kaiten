#!/usr/bin/env bash
set -euo pipefail
args=(--system --yes)
[ "${VERSION:-latest}" != latest ] && args+=(--version "$VERSION")
curl -fsSL https://raw.githubusercontent.com/Gthamsrim1/kaiten/main/install.sh | bash -s -- "${args[@]}"
