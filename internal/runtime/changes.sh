# What changed in the git repository around this folder. It runs in the agent's place and with
# the agent's rights (changes.go), and changes nothing there.
#
# An agent writes the settings of its repository, and git starts programs that settings name:
# a filter, a textconv, a watcher, another diff. So these settings are not in force here. The
# repository itself is only asked where things lie and which commit is which. All comparing is
# done with a git folder of its own, which reads the same commits and has a copy of the index.
#
# $1 is "all"; "one" for what changed in the file whose name comes in, or "whole" for all of
# its lines; "take" for that file itself, or for all files when no name comes in; "show" for one
# file by the name that the agent uses, from where it works, from the top or whole; "work" for
# what was done since the time that comes in, as "touch -t" wants it, in UTC; "pushed" for
# whether a commit was pushed from here, and one file of it: three lines come in, the commit,
# the branch at the Git server and the name of the file. For each
# answer a line goes out, "name bytes-that-follow bytes-there-were", and then the bytes. After
# "tar 0 0" an archive follows, as long as it is.
#
# $2 is the folder that Agenity made for the agent, "" when it works in another one. A repository
# above that is not the agent's. When there is none in it either, the answer is what lies there.

set -u
umask 077
ulimit -f 2097152 2>/dev/null # no file that it writes gets over 1 GB
for name in $(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$name"; done
unset CDPATH TAR_OPTIONS
# No question, no network: git would fetch a commit that is missing, with a program that the
# settings name.
export LC_ALL=C GIT_TERMINAL_PROMPT=0 GIT_ALLOW_PROTOCOL=none GIT_NO_LAZY_FETCH=1
export GIT_OPTIONAL_LOCKS=0 GIT_LITERAL_PATHSPECS=1 GIT_PAGER=cat

# A signal to end can come while the script ends by itself. The shell would leave the
# clean-up then, so the signal does all of it too, and from there on no other one counts.
own=
clean() {
	trap '' HUP INT TERM PIPE
	[ -z "$own" ] || rm -rf "$own"
}
trap clean EXIT
trap 'clean; exit 1' HUP INT TERM PIPE
own=$(mktemp -d) || exit 1
: >"$own/error"

give() {
	size=$(($(wc -c <"$own/$1")))
	sent=$size
	[ "$sent" -le "$2" ] || sent=$2
	printf '%s %d %d\n' "$1" "$sent" "$size"
	[ "$sent" -eq 0 ] || head -c "$sent" "$own/$1"
}
fail() {
	[ -s "$own/error" ] || echo "git gave no reason" >"$own/error"
	give error 500
	exit 0
}
say() { printf '%s\n' "$*" >>"$own/facts"; }
count() { echo $(($(tr -cd '\000' <"$own/$1" | wc -c))); }

theirs() {
	git --no-pager --git-dir="$top/.git" --work-tree="$top" -c core.fsmonitor=false -c core.hooksPath=/dev/null "$@"
}
ours() {
	HOME=$own XDG_CONFIG_HOME=$own GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 \
		git --no-pager --git-dir="$own/git" --work-tree="$top" -c core.excludesFile="$hides" "$@"
}
differs() {
	ours diff --no-color --no-ext-diff --no-textconv --no-renames --ignore-submodules=dirty "$@"
}

command -v git >/dev/null || { echo "git is not installed" >"$own/error" && fail; }
place=$(pwd -P) up=0 plain=
top=$place
until [ -e "$top/.git" ] || [ -L "$top/.git" ]; do
	if [ -n "$top" ] && [ "$top" = "${2:-}" ] && [ "$1" != work ]; then
		plain=yes
		break
	fi
	if [ -z "$top" ] || [ "$top" = / ] || [ "$top" = "${2:-}" ]; then
		say none
		give facts 9
		exit 0
	fi
	top=${top%/*} up=$((up + 1))
done
top=${top:-/}
cd "$top" 2>"$own/error" || fail

dir='' common='' branch='' head=''
if [ -z "$plain" ]; then
	dir=$(theirs rev-parse --absolute-git-dir 2>"$own/error") || fail
	common=$(theirs rev-parse --git-common-dir 2>"$own/error") || fail
	common=$(cd "$common" 2>"$own/error" && pwd -P) || fail
	branch=$(theirs symbolic-ref -q --short HEAD 2>/dev/null) || branch=
	head=$(theirs rev-parse --verify -q HEAD 2>"$own/error") || head=
	[ -n "$branch$head" ] || fail
fi

mkdir -p "$own/git/refs" "$own/git/objects/info" "$own/git/info" || exit 1
if [ -z "$plain" ]; then
	ln -s "$common/objects" "$own/git/theirs"
	echo ../theirs >"$own/git/objects/info/alternates"
fi
echo "${head:-ref: refs/heads/none}" >"$own/git/HEAD"
{
	printf '[core]\n\trepositoryformatversion = 1\n\tbare = false\n\tbigFileThreshold = 1m\n'
	# How this machine keeps files, and how lines end here. Without them all could look changed.
	for name in filemode symlinks ignorecase precomposeunicode autocrlf eol; do
		[ -z "$plain" ] || break
		value=$(theirs config --get "core.$name" 2>/dev/null)
		case $value in true | false | input | lf | crlf | native) printf '\t%s = %s\n' "$name" "$value" ;; esac
	done
	[ -n "$plain" ] || [ "$(theirs rev-parse --show-object-format 2>/dev/null)" != sha256 ] || printf '[extensions]\n\tobjectFormat = sha256\n'
} >"$own/git/config"
# With its time: git looks again into a file that is as new as the index.
[ -n "$plain" ] || [ ! -f "$dir/index" ] || cp -p "$dir/index" "$own/git/index" 2>"$own/error" || fail
for file in "$dir"/sharedindex.*; do
	[ -n "$plain" ] || [ ! -f "$file" ] || cp -p "$file" "$own/git/" 2>"$own/error" || fail
done
# What Agenity itself puts into the folder of an agent is no change of the agent (notToCommit).
echo graphify-out/ >"$own/git/info/exclude"
for at in "$top" "$place"; do
	[ ! -L "$at/.mcp.json" ] || printf '%s\n' "${at#"$top"}/.mcp.json" | sed 's/[][*?\\]/\\&/g' >>"$own/git/info/exclude"
done
for file in shallow info/exclude info/attributes; do
	[ -n "$plain" ] || [ ! -f "$common/$file" ] || cat "$common/$file" >>"$own/git/$file" 2>"$own/error" || fail
done
hides=$([ -z "$plain" ] && theirs config --type=path --get core.excludesFile 2>/dev/null) || hides=${XDG_CONFIG_HOME:-${HOME-}/.config}/git/ignore
base=${head:-$(ours hash-object -t tree /dev/null)}

if [ "$1" = pushed ]; then
	{ read -r commit && read -r of && read -r file; } || exit 1
	case $commit in '' | *[!0-9a-f]*) exit 1 ;; esac
	: >"$own/facts"
	if ours cat-file -e "$commit^{commit}" 2>/dev/null; then
		[ "$commit" != "$head" ] || say newest
		[ "$branch" != "$of" ] || say on
		# Git notes here how each branch of the server came to be where it is: by a push from
		# here, or by a fetch.
		for note in "$common"/logs/refs/remotes/*/"$of"; do
			[ -f "$note" ] || continue
			tail -n 100 "$note" | cut -c 1-400 | grep "^[0-9a-f]* $commit " >"$own/notes" || continue
			if grep -q 'update by push$' "$own/notes"; then say pushed; else say fetched; fi
		done
		ours show "$commit:$file" >"$own/file" 2>/dev/null || : >"$own/file"
		give file 200000
	fi
	give facts 9000
	exit 0
fi

if [ "$1" = take ] || [ "$1" = show ]; then
	command -v tar >/dev/null || { echo "tar is not installed" >"$own/error" && fail; }
	file=$(cat && echo x) file=${file%x}
	if [ "$1" = show ]; then
		called=${file##*/}
		for from in "$place" "$top"; do
			at=$(cd "$from" && cd -- "$(dirname -- "$file")" 2>/dev/null && pwd -P) && [ -f "${at%/}/$called" ] && break
			at=
		done
		file=${at%/}/$called
		case $file in
			*/.git/*) : >"$own/names" ;;
			"${top%/}"/*) printf '%s\0' "${file#"${top%/}"/}" >"$own/names" ;;
			*) : >"$own/names" ;;
		esac
	elif [ -n "$file" ]; then
		printf '%s\0' "$file" >"$own/names"
	else
		ours ls-files --cached --others --exclude-standard -z >"$own/names" 2>"$own/error" || fail
	fi
	# Only what is there. With "./" in front no name is an option for tar, or another archive.
	xargs -0 sh -c 'for f do if [ -e "$f" ] || [ -L "$f" ]; then printf "./%s\0" "$f"; fi; done' sh \
		<"$own/names" >"$own/there" 2>"$own/error" || fail
	echo "tar 0 0"
	COPYFILE_DISABLE=1 tar --no-recursion --null -cf - -T "$own/there"
	exit
fi

if [ "$1" = one ] || [ "$1" = whole ]; then
	[ "$1" = one ] || base=$(ours hash-object -t tree /dev/null)
	file=$(cat && echo x) file=${file%x} # the shell drops the line ends at the end of a name
	if [ -n "$(ours ls-files --others --exclude-standard -- "$file" 2>/dev/null)" ]; then
		ours add -N -- "$file" 2>"$own/error" || fail
	fi
	differs "$base" -- "$file" >"$own/text" 2>"$own/error" || fail
	give text 400000
	exit 0
fi

if [ -n "$plain" ]; then
	ours ls-files --others --exclude-standard -z >"$own/lying" 2>"$own/error" || fail
	# git names a repository in it with a "/" at the end, and does not look into it.
	xargs -0 sh -c 'for f do case $f in */) printf "%s\0" "$f" ;; esac; done' sh <"$own/lying" >"$own/new" 2>"$own/error" || fail
	: >"$own/changed"
	say "own"
	say "up $up"
	say "new $(count new)"
	say "lying $(count lying)"
	give facts 9000
	give changed 0
	give new 1000000
	give lying 1000000
	exit 0
fi

say "up $up"
say "branch $branch"
[ -n "$head" ] || say "no-commit"

differs --name-status -z "$base" -- >"$own/changed" 2>"$own/error" || fail
ours ls-files --others --exclude-standard -z >"$own/new" 2>"$own/error" || fail
say "changed $(($(count changed) / 2))"
say "new $(count new)"
if [ "$1" = work ]; then
	TZ=UTC0 touch -t "$(cat)" "$own/since" 2>"$own/error" || fail
	differs --name-only -z "$base" -- >"$own/names" 2>"$own/error" || fail
	# For a file that is gone its folder says when. The notes of Agenity are no work.
	cat "$own/names" "$own/new" | xargs -0 sh -c 'since=$1 && shift
		for f do
			case /$f in */.agenity/*) continue ;; esac
			echo left
			while [ ! -e "$f" ] && [ ! -L "$f" ]; do f=$(dirname "./$f"); done
			if [ "$f" -nt "$since" ]; then echo touched; fi
		done' sh "$own/since" >"$own/there" 2>"$own/error" || fail
	say "left $(grep -c left "$own/there")"
	say "touched $(grep -c touched "$own/there")"
	case $dir in */worktrees/*) say copy ;; esac
	# Git notes each move of the branch here, and when: what was committed and what only fetched.
	tail -n 200 "$dir/logs/HEAD" 2>/dev/null | cut -c 1-400 >"$own/moves"
else
	ours ls-files --cached --others --exclude-standard -z >"$own/lying" 2>"$own/error" || fail
	say "lying $(count lying)"
fi

if [ -n "$(theirs remote 2>/dev/null)" ]; then
	say "remote"
	# A copy of one branch does not note what was sent on another.
	theirs config --get-regexp '^remote\..*\.fetch$' 2>/dev/null >"$own/notes"
	[ -n "$branch" ] || say "noted"
	while [ -n "$branch" ] && read -r line; do
		case $line in *refs/heads/\*:refs/remotes/* | *"refs/heads/$branch:refs/remotes/"*) say "noted" ;; esac
	done <"$own/notes"
	if [ -n "$head" ]; then
		theirs for-each-ref --format='^%(objectname)' refs/remotes >"$own/sent" 2>/dev/null &&
			unsent=$(ours rev-list --count --max-count=1001 --ignore-missing --stdin "$head" <"$own/sent" 2>/dev/null) &&
			ours log -z --format='%h%x09%ct%x09%s' --max-count=50 --ignore-missing --stdin "$head" <"$own/sent" >"$own/commits" 2>/dev/null &&
			say "unsent $unsent" && give commits 60000
	fi
fi
give facts 9000
give changed 1000000
give new 1000000
if [ "$1" = work ]; then give moves 100000; else give lying 1000000; fi
