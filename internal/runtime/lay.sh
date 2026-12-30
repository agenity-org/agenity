# What an agent had in no commit, or in one that no server has, is laid into this folder, a fresh clone
# in the place where the agent goes on. $1 is the archive that "pack" of changes.sh gave out.
#
# When the branch has moved on since then, nothing is laid over the newer work: it goes to the stash.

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
head=$(g rev-parse -q --verify HEAD) || head=
while read -r kind id rest; do
	case $kind in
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
g for-each-ref --format='delete %(refname)' refs/agenity | g update-ref --stdin || fail "git does not end it"
[ ! -f "$own/files.tar" ] || tar -xpf "$own/files.tar" --skip-old-files || fail "its files do not fit"
exit 0
