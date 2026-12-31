#!/usr/bin/env bash
# Takes away the branches that point 14 of scripts/real-cluster.sh has made in this run, and no others. It needs gh
# with a GH_TOKEN that may do that, GITHUB_REPOSITORY and GITHUB_RUN_ID.
set -euo pipefail
[[ ${GITHUB_RUN_ID:-} =~ ^[0-9]+$ ]] || { echo "GITHUB_RUN_ID is not the number of a run, so nothing is taken away"; exit 1; }
ours="heads/try/own-cluster-$GITHUB_RUN_ID-"

left=0
there=$(gh api "repos/$GITHUB_REPOSITORY/git/matching-refs/$ours" --jq '.[].ref')
while read -r ref; do
  [[ $ref == "refs/$ours"* ]] || continue
  if gh api --method DELETE "repos/$GITHUB_REPOSITORY/git/$ref"; then
    echo "taken away: ${ref#refs/heads/}"
  else
    echo "still there: ${ref#refs/heads/}"
    left=1
  fi
done <<< "$there"
exit "$left"
