#!/bin/sh
set -eu
cd "$(dirname "$0")"
if [ -f .env.local ]; then
    set -a
    . ./.env.local
    set +a
fi
exec go run ./cmd/dailylog serve
