# What changed in the git repository around this folder. It runs in the agent's place and with
# the agent's rights (changes.go), and changes nothing there.
#
# An agent writes the settings of its repository, and git starts programs that settings name:
# a filter, a textconv, a watcher, another diff. So these settings are not in force here. The
# repository itself is only asked where things lie and which commit is which. All comparing is
# done with a git folder of its own, which reads the same commits and has a copy of the index.
#
# $1 is "all"; "one" for what changed in the file whose name comes in, or "whole" for all of
# its lines; "made" for the names of what lies here since a time and has one of the endings that come in; "there" for one such file
# that lies beside the work; "take" for that file itself, or for all files when no name comes in; "show" for one
# file by the name that the agent uses, from where it works, from the top or whole; "work" for
# what was done since the time that comes in, as "touch -t" wants it, in UTC; "pushed" for
# whether a commit was pushed from here, and one file of it: three lines come in, the commit,
# the branch at the Git server and the name of the file. For each
# answer a line goes out, "name bytes-that-follow bytes-there-were", and then the bytes. After
# "tar 0 0" an archive follows, as long as it is.
#
# $2 is the folder that Agenity made for the agent, "" when it works in another one. A repository
# above that is not the agent's. When there is none in it either, the answer is what lies there.
#
# "pack" and "save" are for an agent that goes on in another place (luggage.go), and change nothing here
# either. "pack" gives out what no server has: the files that are in no commit, and what else is nowhere
# but here. In come, each in a line, "ends" when this place is gone after that, or "look" to hear only which
# files are in no commit, or "stood" when the agent does not run and its folder stays: then the large ones stay there. "alone" when nobody else
# works in this folder, how many KB may go, and the folder of the notes of Claude Code. $3 is the home
# when it is the agent's alone. "folder" is the same for an agent of a container that works in no repository
# which Agenity knows: all that lies there goes along. "files" is "pack" without git: for a folder in which git is in the middle of something
# that only the agent could finish, and it does not run. "try" gives out what lies here now, for a box that runs a
# command on it (try.go): how many KB may go comes in, and then the commits that Agenity has. "put" lays down a file that
# the person gives to the agent: its name comes in as the first line, and then the bytes. "save" sends the last commit of the agent, and nothing else, to a branch
# at the Git server. In come the address, the user, the password, whether nobody else works in this folder,
# the branches that others have, and then the names of the branches to try.

# The folders that the tools of connectors leave in a repository (changes.go puts them in here). They are nobody's work.
left_by_tools='@LEFT@'

set -u
umask 077
ulimit -f 2097152 2>/dev/null # no file that it writes gets over 1 GB
for name in $(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p'); do
	[ "$1 $name" = "save GIT_SSL_CAINFO" ] || unset "$name"
done
unset CDPATH TAR_OPTIONS
# This one runs beside Agenity, in a folder that an agent has left. The home is not the agent's there, and a link in the folder can lead
# to what the agent may not read.
beside=${AGENITY_BESIDE:-}
# No question, no network: git would fetch a commit that is missing, with a program that the
# settings name.
export LC_ALL=C GIT_TERMINAL_PROMPT=0 GIT_ALLOW_PROTOCOL=none GIT_NO_LAZY_FETCH=1
[ -z "$beside" ] || export GIT_CONFIG_GLOBAL=/dev/null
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
# stays ends it with a reason that does not go away by itself.
stays() {
	printf '%s' "$1" >"$own/stays"
	give stays 2000
	exit 0
}
size() { xargs -0 sh -c '[ $# = 0 ] || du -sk -- "$@"' sh 2>/dev/null; }
# too_much <KB> <what the agent can do> <a sentence about the biggest one>
too_much() {
	stays "what no server has comes to $(($1 / 1024)) MB there, and Agenity takes along $((most / 1024)) MB at most.${3:-} The agent has to $2 what nobody needs"
}
biggest() { echo " The most is in $(sort -rn "$own/sizes" | head -n 1 | cut -f 2- | sed 's/^\.\///')."; }
# A program that still runs can write into a file while it is packed. Then tar ends with 1, and has all that was there.
packs() { COPYFILE_DISABLE=1 tar "$@" 2>"$own/error" || [ "$? $ends" = "1 ends" ]; }

# What programs make again never goes along.
again='again() {
	case ${1##*/} in
	node_modules | bower_components | .venv | venv | __pycache__ | .*_cache | .cache | .tox | .gradle | .next | .nuxt | .svelte-kit | .turbo | .parcel-cache | .terraform) return 0 ;;
	esac
	[ -f "$1/CACHEDIR.TAG" ]
}
'
# An agent that does not run cannot make room. So what is small goes along, and what is large stays where it is. A large folder is opened for
# that. One of so many files that nobody wants to read their names stays whole, but for the first one: there are the notes of Agenity.
makes_room() {
	eval "$again"
	: >"$own/whole"
	: >"$own/kept"
	: >"$own/stayed"
	for of in loose extra; do
		xargs -0 sh -c 'for f do printf "%s\0" "${f%/}"; done' sh <"$own/$of" >"$own/open" 2>"$own/error" || fail
		: >"$own/$of"
		for deep in 1 2 3 4 5 6; do
			[ -s "$own/open" ] || break
			# A name of two lines cannot be read below.
			xargs -0 sh -c 'own=$1 && shift && for f do case $f in *"
"*) printf "%s\0" "$f" >>"$own/left" ;; *) printf "%s\0" "$f" ;; esac; done' sh "$own" <"$own/open" | size >"$own/sizes"
			: >"$own/open"
			while IFS= read -r line; do
				f=${line#*	} kb=${line%%	*}
				if [ "$kb" -le $((most / 16)) ] || [ "$deep" = 6 ] || [ -L "$f" ] || [ ! -d "$f" ]; then
					printf '%s\t%s\t%s\n' "$kb" "$of" "$f" >>"$own/whole"
				elif again "$f"; then
					printf '%s/\0' "$f" >>"$own/made"
				elif [ ! -r "$f" ] || [ ! -x "$f" ]; then
					printf '%s/\0' "$f" >>"$own/left"
				else
					set -- "$f"/* "$f"/.[!.]* "$f"/..?*
					if [ "$deep" != 1 ] && [ $# -gt 300 ]; then
						printf '%s\t%s\t%s\n' "$kb" "$of" "$f" >>"$own/whole"
						continue
					fi
					for one do
						[ ! -e "$one" ] && [ ! -L "$one" ] || printf '%s\0' "$one" >>"$own/open"
					done
				fi
			done <"$own/sizes"
		done
	done
	sum=0
	sort -n "$own/whole" >"$own/sizes"
	while IFS= read -r line; do
		kb=${line%%	*} line=${line#*	}
		of=${line%%	*} f=${line#*	}
		sum=$((sum + kb))
		if [ "$sum" -le "$most" ]; then
			printf '%s\0' "$f" >>"$own/$of"
			printf '%s\n' "$f" >>"$own/kept"
		else
			[ ! -d "$f" ] || [ -L "$f" ] || f=$f/
			printf '%s\t%s\n' "$kb" "$f" >>"$own/stayed"
		fi
	done <"$own/sizes"
	# The largest first, and a folder of which nothing goes along by its own name.
	awk 'FILENAME == ARGV[1] { at = $0; while (sub(/\/[^\/]*$/, "", at)) has[at] = 1; next }
		{
			kb = $0; sub(/\t.*/, "", kb); name = $0; sub(/^[^\t]*\t/, "", name)
			at = name; sub(/\/$/, "", at)
			while (sub(/\/[^\/]*$/, "", at) && !(at in has) && at ~ /(^|\/)\.agenity(\/|$)/) name = at "/"
			all[name] += kb
		}
		END { for (name in all) printf "%d\t%s\n", all[name], name }' "$own/kept" "$own/stayed" | sort -k 1,1rn -k 2 | cut -f 2- | tr '\n' '\000' >>"$own/left"
}
# What lies beside the work in the home of an agent that is alone there. What begins with a dot is of its
# programs, but for the .env files.
beside() {
	: >"$own/home"
	[ -n "$home" ] || return 0
	home=$(cd "$home" 2>"$own/error" && pwd -P) || fail
	(
		cd "$home" && eval "$again" && for one in * .env .env.*; do
			[ -e "$one" ] || [ -L "$one" ] || continue
			case $home/$one in "$top" | "$home/go" | "$home/*") continue ;; esac
			if again "$one"; then printf '%s\0' "~/$one/" >>"$own/made"; else printf './%s\0' "$one"; fi
		done
	) >"$own/home" 2>"$own/error" || fail
	xargs -0 sh -c 'for f do printf "~/%s\0" "${f#./}"; done' sh <"$own/home" >>"$own/files" 2>"$own/error" || fail
	[ -n "$notes" ] || notes=$home/.claude/projects/$(printf %s "$place" | sed 's/[^A-Za-z0-9]/-/g')/memory
}
packs_beside() {
	[ ! -s "$own/home" ] || (cd "$home" && packs --null -cf "$own/pack/home.tar" -T "$own/home") || fail
	[ -z "$notes" ] || [ ! -d "$notes" ] || (cd "$notes" && packs -cf "$own/pack/notes.tar" .) || fail
}

# A folder that stays keeps what looks like a key, and what is large. Of one that goes away all goes along.
# For "files" the caller has looked into them already.
sort_out='own=$1 ends=$2 of=$3 to=$4 && shift 4
	for f do
		into=$to
		case $f in
		*/) into=extra; [ "$ends" = ends ] || into=left ;;
		*)
			if [ -f "$f" ] && [ ! -L "$f" ]; then
				if [ ! -r "$f" ]; then
					into=closed
					[ "$ends" = ends ] || into=left
				elif [ "$ends" = ends ]; then
					:
				elif [ "$of" != files ] && [ "$(($(wc -c <"$f")))" -gt 50000000 ]; then
					into=left
				elif [ "$of" != changed ]; then
					case ${f##*/} in
					.env.example | .env.sample | .env.template | .env.dist) ;;
					.env | .env.* | *.env | .envrc | .netrc | .npmrc | .pypirc | .git-credentials | .pgpass | .htpasswd | id_rsa | id_dsa | id_ecdsa | id_ed25519 | \
						*.pem | *.key | *.p8 | *.p12 | *.pfx | *.ppk | *.jks | *.keystore | *.kdbx | *.ovpn | *.tfstate | *.tfstate.* | *.tfvars | *.kubeconfig | kubeconfig | \
						credentials | credentials.json | .credentials.json | service-account*.json | secrets.y*ml | secrets.json) into=left ;;
					esac
					[ "$of" = files ] || ! head -c 200 "$f" | grep -q "PRIVATE KEY-----" || into=left
				fi
			fi ;;
		esac
		printf "%s\0" "$f" >>"$own/$into"
		[ "$of $into" != "staged left" ] || printf "%s\0" "$f" >>"$own/unstage"
	done'

if [ "$1" = put ]; then
	IFS= read -r name && [ -n "$name" ] || exit 1
	for at in .agenity .agenity/files; do
		[ -z "$beside" ] || [ ! -L "$at" ] || { echo "$at in its folder is a link" >"$own/error" && fail; }
	done
	mkdir -p .agenity/files 2>"$own/error" || fail
	at=$name n=1
	while [ -e ".agenity/files/$at" ] || [ -L ".agenity/files/$at" ]; do n=$((n + 1)) at=$n-$name; done
	cat 2>"$own/error" >".agenity/files/$at" || fail
	printf '%s' "$at" >"$own/put"
	give put 2000
	exit 0
fi

if [ "$1" = folder ]; then
	IFS= read -r ends && IFS= read -r alone && IFS= read -r most && IFS= read -r notes || exit 1
	place=$(pwd -P) home=${3:-}
	top=$place
	mkdir "$own/pack"
	: >"$own/pack/what"
	: >"$own/made"
	find . -mindepth 1 -type d \( -name node_modules -o -name bower_components -o -name .venv -o -name venv -o -name __pycache__ -o -name '.*_cache' -o -name .cache -o -name .tox -o -name .gradle \
		-o -name .next -o -name .nuxt -o -name .svelte-kit -o -name .turbo -o -name .parcel-cache -o -name .terraform \) -prune -print0 -o -type f -name CACHEDIR.TAG -print0 >"$own/marks" 2>"$own/error" || fail
	xargs -0 sh -c 'own=$1 && shift
		for f do
			f=${f%/CACHEDIR.TAG}
			[ "$f" = . ] || { printf "%s\n" "$f" >&3 && printf "%s/\0" "${f#./}"; }
		done' sh "$own" <"$own/marks" >"$own/made" 3>"$own/not" 2>"$own/error" || fail
	find . -mindepth 1 \( -name .agenity -o -name .git \) -prune -o ! -type d -print >"$own/all" 2>"$own/error" || fail
	awk 'FILENAME == ARGV[1] { not[$0] = 1; next } { at = $0; while (sub(/\/[^\/]*$/, "", at)) if (at in not) next; print substr($0, 3) }' "$own/not" "$own/all" >"$own/its"
	head -n 200 "$own/its" | tr '\n' '\000' >"$own/files"
	say "unfinished"
	if [ "$ends" = look ]; then
		give facts 9000
		give files 20000
		exit 0
	fi
	beside
	kb=$(($(du -sk . 2>/dev/null | cut -f 1) - $(xargs -0 sh -c '[ $# = 0 ] || du -sk "$@"' sh <"$own/made" 2>/dev/null | awk '{ s += $1 } END { printf "%d", s }')))
	[ -z "$home" ] || kb=$((kb + $(cd "$home" && size <"$own/home" | awk '{ s += $1 } END { printf "%d", s }')))
	if [ "$kb" -gt "$most" ]; then
		tr '\n' '\000' <"$own/its" | size >"$own/sizes"
		too_much "$kb" "delete" "$(biggest)"
	fi
	packs --anchored --no-wildcards --exclude-from="$own/not" -cf "$own/pack/files.tar" . || fail
	packs_beside
	give facts 9000
	give made 20000
	give files 20000
	echo "tar 0 0"
	tar -cf - -C "$own/pack" .
	exit
fi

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

# In this folder no git of Agenity's runs (from_before_git.go). What lies there goes along as files, without what git keeps.
if [ -n "${AGENITY_NO_GIT:-}" ] || [ "$1" = files ]; then
	[ "$1" = pack ] || [ "$1" = files ] || exit 1
	IFS= read -r ends && IFS= read -r alone && IFS= read -r most && IFS= read -r notes || exit 1
	mkdir "$own/pack"
	for name in left made extra its keys; do : >"$own/$name"; done
	printf 'what git keeps there, with each commit that was sent nowhere\0' >"$own/left"
	[ -r . ] || printf 'all files: nobody may look into the folder\0' >>"$own/left"
	# What is closed stays, and so does what is no file. What programs make again is not looked into.
	leaves=
	for name in $left_by_tools; do leaves="$leaves -o -name $name"; done
	find . -mindepth 1 \( -name .git $leaves -o -type l -name .mcp.json \) -prune \
		-o -type d \( -name node_modules -o -name bower_components -o -name .venv -o -name venv -o -name __pycache__ -o -name '.*_cache' -o -name .cache -o -name .tox -o -name .gradle \
		-o -name .next -o -name .nuxt -o -name .svelte-kit -o -name .turbo -o -name .parcel-cache -o -name .terraform \) -prune -fprintf "$own/made" '%P/\0' \
		-o -type d ! \( -readable -executable \) -prune -fprintf "$own/shut" '%P/\0' \
		-o -type d \( -name target -o -name dist -o -name build -o -name out -o -name obj -o -name bin -o -name vendor -o -name .build -o -name .output -o -name coverage \
		-o -name DerivedData -o -name Pods \) -exec sh -c '[ "$(($(du -sk "$1" 2>/dev/null | cut -f 1)))" -ge 20480 ]' sh {} \; -prune -fprintf "$own/made" '%P/\0' \
		-o -type l -fprintf "$own/extra" '%P\0' \
		-o -type f -readable -size -50000000c -fprintf "$own/its" '%P\0' \
		-o ! -type d -fprintf "$own/shut" '%P\0' 2>"$own/error" || [ ! -r . ] || fail
	cat "$own/shut" >>"$own/left"
	# A key has its own way: one look for all of them, and then only those are read again.
	xargs -0 -r grep -laZ "PRIVATE KEY-----" -- <"$own/its" 2>/dev/null | sort -z >"$own/keys"
	sort -z "$own/its" | comm -z -23 - "$own/keys" >"$own/others"
	xargs -0 sh -c "$sort_out" sh "$own" stays files extra <"$own/others" 2>"$own/error" || fail
	xargs -0 sh -c "$sort_out" sh "$own" stays others extra <"$own/keys" 2>"$own/error" || fail
	# Nobody works there any more who could make room, so the largest ones stay.
	xargs -0 -r du -0kl -- <"$own/extra" 2>"$own/error" | sort -zn >"$own/sizes" || fail
	: >"$own/extra"
	echo 0 >"$own/kb"
	xargs -0 sh -c 'own=$1 most=$2 && shift 2 && read -r kb <"$own/kb"
		for f do
			kb=$((kb + ${f%%	*})) into=extra
			[ "$kb" -le "$most" ] || into=left
			printf "%s\0" "${f#*	}" >>"$own/$into"
		done
		echo "$kb" >"$own/kb"' sh "$own" "$most" <"$own/sizes" 2>"$own/error" || fail
	echo over >"$own/pack/what"
	say "files-only"
	[ ! -s "$own/extra" ] || say "unfinished"
	give facts 9000
	give left 20000
	give made 20000
	cp "$own/extra" "$own/files"
	give files 20000
	[ "$ends" != look ] || exit 0
	# The folders above them first: in the newest state of the repository a file can have such a name.
	xargs -0 -r sh -c 'for f do
			while [ "${f%/*}" != "$f" ]; do f=${f%/*} && printf "./%s\0" "$f"; done
		done' sh <"$own/extra" | LC_ALL=C sort -zu >"$own/there"
	xargs -0 -r printf './%s\0' <"$own/extra" >>"$own/there"
	packs --no-recursion --null -cf "$own/pack/files.tar" -T "$own/there" || fail
	home=
	packs_beside
	echo "tar 0 0"
	tar -cf - -C "$own/pack" .
	exit
fi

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
for name in $left_by_tools; do echo "$name/"; done >"$own/git/info/exclude"
for at in "$top" "$place"; do
	[ ! -L "$at/.mcp.json" ] || printf '%s\n' "${at#"$top"}/.mcp.json" | sed 's/[][*?\\]/\\&/g' >>"$own/git/info/exclude"
done
for file in shallow info/exclude info/attributes; do
	[ -n "$plain" ] || [ ! -f "$common/$file" ] || cat "$common/$file" >>"$own/git/$file" 2>"$own/error" || fail
done
hides=$([ -z "$plain" ] && theirs config --type=path --get core.excludesFile 2>/dev/null) || hides=${XDG_CONFIG_HOME:-${HOME-}/.config}/git/ignore
base=${head:-$(ours hash-object -t tree /dev/null)}

# What lies here now goes out as one commit, for a box that runs a command on it.
if [ "$1" = try ]; then
	[ -z "$plain" ] || { say none && give facts 9 && exit 0; }
	IFS= read -r most || exit 1
	cat >"$own/known"
	: >"$own/left"
	: >"$own/loose"
	: >"$own/tracked"
	: >"$own/unstage"
	# What programs make again is made in the box, also where nobody has told git to leave it out.
	printf '%s\n' node_modules/ bower_components/ .venv/ venv/ __pycache__/ .tox/ .gradle/ .terraform/ >>"$own/git/info/exclude"
	differs --name-only -z >"$own/changed" 2>"$own/error" || fail
	differs --name-only -z --diff-filter=A "$base" -- >"$own/staged" 2>"$own/error" || fail
	ours ls-files --others --exclude-standard -z >"$own/others" 2>"$own/error" || fail
	xargs -0 sh -c "$sort_out" sh "$own" stays staged tracked <"$own/staged" 2>"$own/error" || fail
	xargs -0 sh -c "$sort_out" sh "$own" stays others loose <"$own/others" 2>"$own/error" || fail
	# The copy of the index becomes what lies in the folder. A conflict that nobody has solved goes as it lies there.
	ours update-index --add --remove --replace -z --stdin <"$own/changed" 2>"$own/error" || fail
	ours update-index --add --replace -z --stdin <"$own/loose" 2>"$own/error" || fail
	ours update-index --force-remove -z --stdin <"$own/unstage" 2>"$own/error" || fail
	tree=$(ours write-tree 2>"$own/error") || fail
	id=$head
	if [ -z "$head" ] || [ "$tree" != "$(ours rev-parse "$head^{tree}" 2>/dev/null)" ]; then
		# With the time of the last commit: the same files are the same commit, whenever somebody asks.
		when=$([ -z "$head" ] || ours show -s --format=%ct "$head" 2>/dev/null)
		GIT_AUTHOR_DATE="@${when:-0} +0000" GIT_COMMITTER_DATE="@${when:-0} +0000"
		export GIT_AUTHOR_DATE GIT_COMMITTER_DATE
		id=$(ours -c user.name=Agenity -c user.email=agenity@localhost commit-tree "$tree" ${head:+-p "$head"} -m "What is in no commit yet" 2>"$own/error" </dev/null) || fail
	fi
	# Of the commits that Agenity has, those that are here too. What they have is not sent.
	ours cat-file --batch-check='%(objectname) %(objecttype)' <"$own/known" 2>/dev/null | sed -n 's/ commit$//p' >"$own/there"
	{
		echo "$id"
		sed 's/^/^/' "$own/there"
	} >"$own/from"
	ours rev-list --boundary --stdin <"$own/from" >"$own/commits" 2>"$own/error" || fail
	say "try $id"
	say "head $head"
	if grep -q '^[^-]' "$own/commits"; then
		sed -n 's/^-/onto /p' "$own/commits" >>"$own/facts"
		# Here the history of this copy begins, and not where the project does.
		[ ! -s "$own/git/shallow" ] || grep -Fx -f "$own/git/shallow" "$own/commits" | sed 's/^/root /' >>"$own/facts"
		ours pack-objects --revs --thin --stdout -q --delta-base-offset <"$own/from" >"$own/objects" 2>"$own/error" || fail
	else
		say "onto $id"
		: >"$own/objects"
	fi
	kb=$(($(wc -c <"$own/objects") / 1024))
	say "kb $kb"
	give facts 900000
	give left 20000
	printf '%s' "${place#"${top%/}"}" >"$own/at"
	give at 4096
	[ "$kb" -le "$most" ] || exit 0
	echo "tar 0 0"
	cat "$own/objects"
	exit
fi

if [ "$1" = pack ]; then
	[ -z "$plain" ] || { say none && give facts 9 && exit 0; }
	IFS= read -r ends && IFS= read -r alone && IFS= read -r most && IFS= read -r notes || exit 1
	# A git that was ended in the middle leaves its lock, and nobody takes that away.
	works() {
		[ -d /proc/self ] && [ -n "$(find "$dir/index.lock" -mmin +1 2>/dev/null)" ] || return 0
		for one in /proc/[0-9]*; do
			[ "$(cat "$one/comm" 2>/dev/null)" = git ] || continue
			case $(readlink "$one/cwd" 2>/dev/null) in "$top" | "$top"/* | "$dir"*) return 0 ;; esac
		done
		return 1
	}
	[ ! -e "$dir/index.lock" ] || ! works || { echo "git is at work in its folder" >"$own/error" && fail; }
	for one in rebase-merge rebase-apply MERGE_HEAD CHERRY_PICK_HEAD REVERT_HEAD; do
		[ ! -e "$dir/$one" ] || stays "a merge or a rebase is open in its folder, and only the agent can finish it"
	done
	[ -z "$(ours ls-files --unmerged | head -c 1)" ] || stays "files in its folder have conflicts that nobody has solved"
	mkdir "$own/pack"
	: >"$own/pack/what"
	: >"$own/left"
	: >"$own/made"
	: >"$own/extra"
	: >"$own/unstage"
	: >"$own/tracked"
	: >"$own/loose"

	differs --name-only -z --diff-filter=a "$base" -- >"$own/changed" 2>"$own/error" || fail
	differs --name-only -z --diff-filter=A "$base" -- >"$own/staged" 2>"$own/error" || fail
	ours ls-files --others --exclude-standard -z >"$own/others" 2>"$own/error" || fail
	home=
	[ "$ends" != ends ] || home=${3:-}
	xargs -0 sh -c "$sort_out" sh "$own" "$ends" changed tracked <"$own/changed" 2>"$own/error" || fail
	xargs -0 sh -c "$sort_out" sh "$own" "$ends" staged tracked <"$own/staged" 2>"$own/error" || fail
	xargs -0 sh -c "$sort_out" sh "$own" "$ends" others loose <"$own/others" 2>"$own/error" || fail
	[ ! -s "$own/closed" ] || stays "nobody may read this file in its folder: $(tr '\000' '\n' <"$own/closed" | head -n 1)"

	# What git leaves out: the notes of Agenity always go along, and what programs make again never does. What a build
	# has made can be small and part of the work. When it is large it is made again too.
	ours ls-files --others --ignored --exclude-standard --directory -z >"$own/ignored" 2>"$own/error" || fail
	left_by_tools=$left_by_tools xargs -0 sh -c "$again"'own=$1 ends=$2 && shift 2
		for f do
			for name in $left_by_tools; do
				case ${f%/} in "$name" | */"$name") continue 2 ;; esac
			done
			into=left
			[ "$ends" != ends ] || into=extra
			case ${f%/} in
			.agenity | */.agenity) into=extra ;;
			.mcp.json | */.mcp.json) [ ! -L "$f" ] || continue ;;
			esac
			case ${f%/} in
			target | dist | build | out | obj | bin | vendor | .build | .output | coverage | DerivedData | Pods | */target | */dist | */build | */out | */obj | */bin | */vendor | */.build | */.output | */coverage | */DerivedData | */Pods)
				[ ! -d "$f" ] || [ "$(($(du -sk "$f" | cut -f 1)))" -lt 20480 ] || into=made ;;
			esac
			! again "${f%/}" || into=made
			printf "%s\0" "$f" >>"$own/$into"
		done' sh "$own" "$ends" <"$own/ignored" 2>"$own/error" || fail

	cat "$own/tracked" "$own/loose" >"$own/files"
	if [ "$ends" = look ]; then
		say "head $head"
		give facts 9000
		give files 20000
		exit
	fi
	# Of a container that ends the person reads also what git leaves out, but for the notes of Agenity.
	xargs -0 sh -c 'for f do case $f in .agenity/ | */.agenity/) ;; *) printf "%s\0" "$f" ;; esac; done' sh <"$own/extra" >>"$own/files" 2>"$own/error" || fail

	# Of a repository in this one git knows here only at which commit it is.
	ours ls-files --stage 2>"$own/error" >"$own/stage" || fail
	sed -n 's/^160000 [^	]*	//p' "$own/stage" >"$own/modules"
	while IFS= read -r one; do
		if [ ! -e "$one/.git" ]; then
			continue
		elif [ "$ends" != ends ]; then
			printf '%s\0' "$one/" >>"$own/left" # nobody looks into it: its settings can name programs
			continue
		fi
		{
			git -C "$one" --no-pager -c core.fsmonitor=false -c core.hooksPath=/dev/null status --porcelain || echo unknown
			git -C "$one" --no-pager rev-list --max-count=1 HEAD --branches --tags --glob=refs/stash --not --remotes || echo unknown
		} >"$own/in-it" 2>/dev/null </dev/null
		[ ! -s "$own/in-it" ] || stays "$one is a repository of its own there, with work that no server has. The agent has to commit and push it first"
	done <"$own/modules"

	beside

	# The other branches, the tags and the stashes of a repository that is the agent's alone.
	refs=
	if [ "$alone" = alone ] && [ "$(cd "$dir" && pwd -P)" = "$common" ]; then
		theirs rev-list --branches --tags --not --remotes ${head:+"$head"} >"$own/only" 2>"$own/error" || fail
		theirs for-each-ref --format='%(objectname) %(refname) %(*objectname)' refs/heads refs/tags >"$own/refs" 2>"$own/error" || fail
		theirs stash list --format='%H %gs' >"$own/stashes" 2>"$own/error" || fail
		[ ! -s "$own/only" ] || awk 'FILENAME == ARGV[1] { only[$1] = 1; next } ($1 in only) || ($3 in only) { print "ref", $1, $2 }' "$own/only" "$own/refs" >>"$own/pack/what"
		awk '{ all[NR] = $0 } END { for (n = NR; n; n--) print "stash " all[n] }' "$own/stashes" >>"$own/pack/what"
		[ ! -s "$own/pack/what" ] || refs=yes
		[ "$ends" != ends ] || awk '$1 == "stash" { put = put "a stash of git\n"; next } { sub(/^refs\/heads\//, "the branch ", $3); sub(/^refs\/tags\//, "the tag ", $3); print $3 } END { printf "%s", put }' \
			"$own/pack/what" | tr '\n' '\000' >>"$own/files"
	fi

	# So much may go along. A folder that stays only gives what git knows, and its notes.
	{
		size <"$own/extra"
		size <"$own/loose"
		[ -z "$home" ] || (cd "$home" && size <"$own/home")
	} >"$own/sizes"
	kb=$(awk '{ s += $1 } END { printf "%d", s }' "$own/sizes")
	if [ "$kb" -gt "$most" ]; then
		[ "$ends" = stood ] || too_much "$kb" "commit and push it, or delete" "$(biggest)"
		makes_room
		cat "$own/tracked" "$own/loose" >"$own/files"
	fi

	# Without a commit there is nothing to lay a difference on. Then the files go as they are.
	commit() { ours -c user.name=Agenity -c user.email=agenity@localhost commit-tree "$@" 2>"$own/error" </dev/null; }
	unfinished=
	[ ! -s "$own/tracked" ] && [ ! -s "$own/loose" ] || unfinished=yes
	if [ -z "$head" ]; then
		cat "$own/tracked" "$own/loose" >>"$own/extra"
	elif [ -n "$unfinished" ]; then
		# As "git stash" writes it: what was staged, what lies in the folder, and the files that git does not know.
		ours update-index --force-remove -z --stdin <"$own/unstage" 2>"$own/error" || fail
		tree=$(ours write-tree 2>"$own/error") && index=$(commit "$tree" -p "$head" -m "index") || fail
		ours update-index --add --remove --replace -z --stdin <"$own/tracked" 2>"$own/error" || fail
		tree=$(ours write-tree 2>"$own/error") || fail
		loose=
		if [ -s "$own/loose" ]; then
			loose=$(
				GIT_INDEX_FILE=$own/git/loose
				export GIT_INDEX_FILE
				ours update-index --add --replace -z --stdin <"$own/loose" 2>"$own/error" && ours write-tree 2>"$own/error"
			) && loose=$(commit "$loose" -m "untracked files") || fail
		fi
		id=$(commit "$tree" -p "$head" -p "$index" ${loose:+-p "$loose"} -m "What was in no commit yet") || fail
		echo "unfinished $id $head" >>"$own/pack/what"
	fi

	if [ -s "$own/pack/what" ]; then
		awk '{ print "create refs/agenity/" NR, $2 }' "$own/pack/what" >"$own/create"
		ours update-ref --stdin <"$own/create" 2>"$own/error" || fail
		ours bundle create "$own/pack/bundle" --all ${head:+"^$head"} >/dev/null 2>"$own/error" || fail
		kb=$(($(wc -c <"$own/pack/bundle") / 1024))
		[ "$kb" -le "$most" ] || too_much "$kb" "commit and push it, or delete"
	fi
	if [ -s "$own/extra" ]; then
		: >"$own/there"
		xargs -0 sh -c 'for f do if [ -e "$f" ] || [ -L "$f" ]; then printf "./%s\0" "$f"; fi; done' sh <"$own/extra" >"$own/there" 2>"$own/error" || fail
		packs --null -cf "$own/pack/files.tar" -T "$own/there" || fail
	fi
	packs_beside

	say "head $head"
	[ -z "$unfinished" ] || say "unfinished"
	[ -z "$refs" ] || say "refs"
	give facts 9000
	give left 20000
	give made 20000
	give files 20000
	if [ -s "$own/pack/what" ] || [ -s "$own/extra" ] || [ -f "$own/pack/home.tar" ] || [ -f "$own/pack/notes.tar" ]; then
		echo "tar 0 0"
		tar -cf - -C "$own/pack" .
	fi
	exit
fi

if [ "$1" = save ]; then
	[ -z "$plain" ] || { say none && give facts 9 && exit 0; }
	IFS= read -r address && IFS= read -r user && IFS= read -r password && IFS= read -r alone && IFS= read -r taken || exit 1
	cat >"$own/branches"
	say "head $head"
	push() (
		AGENITY_SAVE_USER=$user AGENITY_SAVE_PASSWORD=$password
		export AGENITY_SAVE_USER AGENITY_SAVE_PASSWORD GIT_ALLOW_PROTOCOL=https:http
		ours -c credential.helper= -c credential.helper='!f() { test "$1" = get && test -n "$AGENITY_SAVE_PASSWORD" && printf "username=%s\npassword=%s\n" "$AGENITY_SAVE_USER" "$AGENITY_SAVE_PASSWORD"; }; f' \
			push --porcelain --no-progress --no-verify "$address" "$head:refs/heads/$1"
	)
	# The branch in the folder is the agent's when nobody else works there, it is not the one of all, and it
	# is not at the server already: from there others may have it too. Those of Agenity have one agent each.
	main=$(theirs symbolic-ref -q --short refs/remotes/origin/HEAD 2>/dev/null) main=${main#origin/}
	case " main master ${main:-main} $taken " in *" $branch "*) alone=false ;; esac
	case $branch in agenity/*) ;; *) [ -z "$(theirs rev-parse -q --verify "refs/remotes/origin/$branch" 2>/dev/null)" ] || alone=false ;; esac
	{
		[ "$alone" != true ] || [ -z "$branch" ] || printf '%s\n' "$branch"
		cat "$own/branches"
	} >"$own/tries"
	: >"$own/said"
	while IFS= read -r to; do
		if [ -z "$head" ] || push "$to" >"$own/said" 2>"$own/words" </dev/null; then
			say "sent $to"
			give facts 9000
			exit 0
		fi
		# Other work is on a branch of that name. Nothing is ever forced.
		grep -q 'rejected\] (\(non-fast-forward\|fetch first\|needs force\|stale info\))' "$own/said" || break
	done <"$own/tries"
	{
		sed -n 's/^!.*\[/[/p' "$own/said"
		cat "$own/words"
	} >"$own/error" 2>/dev/null
	fail
fi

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

# stays says whether no link on the way to a file leads out of the folder.
stays() {
	[ -n "$beside" ] || return 0
	stays=$(cd "$1" 2>/dev/null && cd -- "$(dirname -- "./$2")" 2>/dev/null && pwd -P) || return 1
	case $stays/ in "$(cd "$1" && pwd -P)"/*) return 0 ;; esac
	return 1
}
# laid runs a command in each folder beside the work in which agents lay what a person shall have.
laid() {
	for laid in "${3:-${HOME:-/nowhere}}/artifacts" "${3:-${HOME:-/nowhere}}/outputs" /mnt/user-data/outputs; do
		[ -z "$beside" ] || [ ! -L "$laid" ] || continue
		laid=$(cd "$laid" 2>/dev/null && pwd -P) || continue
		case "$laid/" in "${top%/}"/*) continue ;; esac
		[ -L "$laid" ] || "$1" "$2"
	done
}
if [ "$1" = made ]; then
	read -r since at && IFS= read -r ends && IFS= read -r alone || exit 1
	TZ=UTC0 touch -t "$since" "$own/since" 2>"$own/error" || fail
	: >"$own/names"
	[ -n "$plain" ] || differs --name-only --diff-filter=AM -z "$base" -- >"$own/names" 2>"$own/error" || fail
	# What it has committed since then stands in the diary of this folder, and what it only fetched does not.
	[ -z "$head" ] || [ ! -f "$dir/logs/HEAD" ] || tail -n 500 "$dir/logs/HEAD" |
		awk -F '\t' -v at="$at" '$2 ~ /^commit/ { n = split($1, w, " "); if (w[n - 1] + 0 >= at + 0) print w[2] }' | tail -n 100 |
		ours diff-tree --stdin -r --root --no-commit-id --name-only --diff-filter=AM --no-renames --no-ext-diff --no-textconv -z >>"$own/names" 2>/dev/null
	ours ls-files --others --exclude-standard -z >"$own/new" 2>"$own/error" || fail
	# One goes out in each line. A name with a line end in it is none that somebody gives to a thing to read.
	touched() {
		tr '\000' '\n' <"$own/$1" | grep -Ei "\\.($ends)\$" | awk '!was[$0]++' | head -n 5000 | while IFS= read -r file; do
			if [ -f "$file" ] && [ ! -L "$file" ] && [ "$file" -nt "$own/since" ]; then printf '%s %s\n' "$2" "$file"; fi
		done
	}
	touched names commit >"$own/made"
	touched new new >>"$own/made"
	lies() { (cd "$laid" && find . -type f -newer "$own/since" 2>/dev/null) | grep -Ei "\\.($1)\$" | head -n 200 | sed 's/^\.\//beside /'; }
	[ "$alone" != alone ] || laid lies "$ends" "${3:-}" >>"$own/made"
	give made 200000
	exit 0
fi

if [ "$1" = there ]; then
	file=$(cat && echo x) file=${file%x}
	case /$file/ in */../* | */.*/*) file= ;; esac
	goes() {
		[ -n "$1" ] && [ -z "${went:-}" ] && [ -f "$laid/$1" ] && [ ! -L "$laid/$1" ] && stays "$laid" "$1" || return 0
		went=yes && echo "tar 0 0" && COPYFILE_DISABLE=1 tar --no-recursion -cf - -C "$laid" "./$1"
	}
	laid goes "$file" "${3:-}"
	exit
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
		: >"$own/names"
		! stays "$top" "$file" || printf '%s\0' "$file" >"$own/names"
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
