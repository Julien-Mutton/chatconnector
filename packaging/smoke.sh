#!/usr/bin/env bash
# Starts the built program and checks that it runs, survives a crash and runs only once.
set -eu
app=$1
out=$(mktemp)
waitlink() { for _ in $(seq 30); do "$app" --link >/dev/null 2>&1 && return; sleep 1; done; echo "the app did not start"; cat "$out"; exit 1; }
killserver() {
  if [ "${RUNNER_OS:-}" = Windows ]; then
    powershell -Command 'Get-NetTCPConnection -LocalPort 47321 -State Listen | ForEach-Object { Stop-Process -Force $_.OwningProcess }'
  else
    kill -9 "$(lsof -t -iTCP:47321 -sTCP:LISTEN)"
  fi
}
"$app" --background >"$out" 2>&1 & supervisor=$!
waitlink; echo "started"
"$app" --background >/dev/null 2>&1; echo "a second copy stepped aside"
killserver; sleep 2; waitlink; echo "it came back after a crash"
kill -9 $supervisor; killserver
