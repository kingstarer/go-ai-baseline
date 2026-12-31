#!/usr/bin/env bash
# Run against an initialized demo service. Supply APP_DEMO_PASSWORD in the environment.
# Usage: BASE_URL=http://localhost:8080 bash scripts/smoke.sh
set -euo pipefail

if [[ -n "${PYTHON:-}" ]]; then
  py="$PYTHON"
elif command -v python3 >/dev/null 2>&1; then
  py=python3
elif command -v python >/dev/null 2>&1; then
  py=python
else
  echo 'smoke: Python 3 is required' >&2
  exit 1
fi

exec "$py" "$(dirname -- "${BASH_SOURCE[0]}")/smoke_iot.py"
