#!/usr/bin/env bash
# One part of the Go tests with -race, so that several machines share them:
#   test-part.sh rest     every package but internal/runtime, whose tests take longer than all others
#   test-part.sh 2 5      each fifth test of internal/runtime, from the second on
set -euo pipefail
export LC_ALL=C
if [ "$1" = rest ]; then
  go list ./... | grep -v '/internal/runtime$' | xargs go test -race -count=1 -timeout 25m
else
  all=$(go test -race -list '.*' ./internal/runtime | grep -E '^(Test|Example|Fuzz)' | sort)
  mine=$(awk -v n="$1" -v m="$2" 'NR % m == n % m' <<< "$all")
  echo "$(wc -l <<< "$mine") of $(wc -l <<< "$all") tests"
  go test -race -count=1 -timeout 25m -run "^($(paste -sd'|' <<< "$mine"))\$" ./internal/runtime
fi
