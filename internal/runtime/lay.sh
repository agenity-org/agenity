# What an agent had in no commit, or in one that no server has, is laid into this folder, a fresh clone
# in the place where the agent goes on. $1 is the archive that "pack" of changes.sh gave out, $2 the folder
# for what lay in its home, and $3 that of the notes of Claude Code.
#
# When the branch has moved on since then, nothing is laid over the newer work: it goes to the stash. No
# branch and no file that is there already is changed.

set -u
umask 077
for name in $(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p'); do
	unset "$name"
done
unset CDPATH TAR_OPTIONS
export LC_ALL=C GIT_TERMINAL_PROMPT=0

own=
trap '[ -z "$own" ] || rm -rf "$own"' EXIT
trap 'exit 1' HUP INT TERM
fail() {
	echo "What it had in no commit could not be laid into its folder: $1" >&2
	exit 1
}
own=$(mktemp -d) || fail "there is no room for it"
# No program that a setting names runs, and none is asked for who writes the note of a stash.
g() { git --no-pager -c core.hooksPath=/dev/null -c core.fsmonitor=false -c gc.auto=0 -c user.name=Agenity -c user.email=agenity@localhost "$@"; }

tar -xf "$1" -C "$own" || fail "it did not arrive as a whole"
if [ -f "$own/bundle" ]; then
	g fetch -q --no-tags --no-write-fetch-head "$own/bundle" '+refs/agenity/*:refs/agenity/*' || fail "git does not take it"
fi
head=$(g rev-parse -q --verify HEAD 2>/dev/null) || head= # there can be no repository
over=--skip-old-files
while read -r kind id rest; do
	case $kind in
	over) over=--recursive-unlink ;; # these files are its work, and not only what git leaves out
	ref)
		g update-ref "$rest" "$id" "" 2>/dev/null || [ "$(g rev-parse -q --verify "$rest")" = "$id" ] ||
			g update-ref "refs/heads/kept/$(printf %.8s "$id")" "$id" || fail "git does not take $rest" ;;
	stash)
		g stash store -q -m "${rest:-from another place}" "$id" || fail "git does not keep a stash" ;;
	unfinished)
		if [ "$head" = "$rest" ] && g stash apply -q --index "$id"; then
			continue
		elif [ "$head" = "$rest" ]; then # nothing but this has been in the folder
			g reset -q --hard && g clean -fdq || fail "git does not lay it"
		fi
		g stash store -q -m "What was in no commit, from another place" "$id" || fail "git does not keep it"
		echo "What was in no commit is in the stash: git stash list" ;;
	esac
done <"$own/what"
if [ -f "$own/bundle" ]; then
	g for-each-ref --format='delete %(refname)' refs/agenity | g update-ref --stdin || fail "git does not end it"
fi
lay() { [ ! -f "$own/$1" ] || { mkdir -p "$2" && tar -xpf "$own/$1" -C "$2" "${3:---skip-old-files}"; } || fail "its files do not fit"; }
lay files.tar . "$over"
lay home.tar "$2"
lay notes.tar "$3"
exit 0
