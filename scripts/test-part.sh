#!/usr/bin/env bash
# One part of the Go tests with -race, so that several machines share them:
#   test-part.sh rest            every package but internal/runtime and internal/delivery, whose tests take longer than all others
#   test-part.sh 2 5             each fifth test of internal/runtime, from the second on
#   test-part.sh 1 2 delivery    each second test of internal/delivery, from the first on
set -euo pipefail
export LC_ALL=C
if [ "$1" = rest ]; then
  go list ./... | grep -v '/internal/runtime$\|/internal/delivery$' | xargs go test -race -count=1 -timeout 25m
else
  package=./internal/${3:-runtime}
  all=$(go test -race -list '.*' "$package" | grep -E '^(Test|Example|Fuzz)' | sort)
  mine=$(awk -v n="$1" -v m="$2" 'NR % m == n % m' <<< "$all")
  echo "$(wc -l <<< "$mine") of $(wc -l <<< "$all") tests"
  go test -race -count=1 -timeout 25m -run "^($(paste -sd'|' <<< "$mine"))\$" "$package"
fi
