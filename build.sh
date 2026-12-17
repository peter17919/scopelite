#!/usr/bin/env bash
# Build the scopelite single-file binary (frontend + Go server embedded).
set -euo pipefail
cd "$(dirname "$0")"

if [ ! -d web/node_modules ]; then
  echo "==> installing frontend dependencies"
  (cd web && npm ci --no-audit --no-fund)
fi

echo "==> building frontend"
(cd web && npm run build)

echo "==> building scopelite"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o scopelite .

echo
echo "built ./scopelite"
echo "run:  ./scopelite            # http://127.0.0.1:8787  (data in ./data)"
echo "help: ./scopelite -h"
