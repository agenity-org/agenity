# Lays the files of a try out in its box, over those of the try before (try_box.go). It runs inside the walls of a step.
# $1 is the box, $2 the commit, $3 the commit at which it left the main branch or "", $4 the name of that branch. In the
# folder in lie the two packs, and the commits at which the history ends. What comes out: one line that changes when a file
# changes that names tools or packages, "locked" or an empty line, and mise.toml.
set -eu
in=$1/in commit=$2 base=$3 main=$4
cd "$1/tree"
# The command of the try before can have written settings into this repository.
git() { command git -c core.hooksPath=/dev/null -c core.fsmonitor=false -c gc.auto=0 -c maintenance.auto=false -c advice.detachedHead=false "$@"; }
[ -d .git ] || command git init -q
# ... and nothing of it runs any more, so a lock is of nobody.
find .git -name '*.lock' -type f -delete
for pack in history files; do
	[ ! -s "$in/$pack.pack" ] || git index-pack --stdin --fix-thin <"$in/$pack.pack" >/dev/null
done
if [ -s "$in/shallow" ]; then cp "$in/shallow" .git/shallow; else rm -f .git/shallow; fi
printf '%s\n' node_modules/ bower_components/ .venv/ venv/ __pycache__/ .tox/ .gradle/ .terraform/ >.git/info/exclude
if [ -n "$base" ]; then
	git update-ref "refs/remotes/origin/$main" "$base"
	git symbolic-ref refs/remotes/origin/HEAD "refs/remotes/origin/$main"
fi
git checkout -q -f --detach "$commit"
git clean -q -ffd
git ls-tree -r "$commit" | grep -E '[/	](mise\.toml|mise\.lock|package\.json|package-lock\.json|npm-shrinkwrap\.json|pnpm-lock\.yaml|yarn\.lock|bun\.lock|go\.mod|go\.sum|go\.work|go\.work\.sum|uv\.lock|poetry\.lock|pyproject\.toml|Pipfile\.lock|requirements\.txt|Cargo\.lock|composer\.lock|Gemfile\.lock)$' | git hash-object --stdin
if [ -f mise.lock ]; then echo locked; else echo; fi
[ ! -f mise.toml ] || head -c 200000 mise.toml
