#!/bin/bash
# All that can be checked of the app without a phone: its types, its build for a browser, and every test of its screens.
#   bash mobile/app/scripts/check.sh [what playwright shall run, such as -g "the board"]
# It needs Node 26 and the Chromium of Playwright. It goes on after a failure, says each result, and ends with 1 when one was red.
set -uo pipefail
cd "$(dirname "$0")/.."
red=0
says() { echo "EXIT $1 $2"; [ "$2" = 0 ] || red=1; }
if ! [ -d node_modules/expo-router ]; then npm ci --no-audit --no-fund; says install $?; fi
npm run check; says types $?
built=$(CI=1 npm run web 2>&1); web=$?
[ $web = 0 ] || tail -30 <<< "$built"
says web $web
if [ $web = 0 ]; then npx playwright test --reporter=list "$@"; says tests $?; else echo "The tests did not run: there is no build to test."; fi
exit $red
