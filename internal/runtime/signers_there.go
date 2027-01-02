package runtime

import (
	"strings"

	"github.com/agenity-org/agenity/internal/line"
)

// What a program that signs in itself needs in a container of its own, in words of the shell. The scripts there are the same
// for all of them: farStart for an agent, and farSignIn for the window in which somebody signs in to an account. They call
// what stands here, so the next such program brings its own words and changes no script.
//
//	program, maker  its name, and whose subscription it is, for a person
//	account         the folder of the account that Agenity has chosen, empty without one: it is in AGENITY_ACCOUNT_AT
//	file            the sign-in in it
//	none            what status says when nobody is signed in
//	ready           comes before anything of it runs, in the home of the container
//	status          ends with 0 when somebody is signed in
//	who             says who that is, for signer.reads
//	login, logout   login is the last thing in its shell
//	alone           the program goes to its maker through Agenity, and what it runs does not
const claudeThere = `
program="Claude Code" maker=Claude account=$AGENITY_ACCOUNT_AT file=.credentials.json none='"loggedIn":false'
[ -z "$account" ] || export CLAUDE_SECURESTORAGE_CONFIG_DIR=$account
ready() { mkdir -p .claude .local/bin; ln -sf "$(command -v claude)" .local/bin/claude; }
status() { claude auth status; }
who() { claude auth status 2>/dev/null; }
login() { exec claude auth login; }
logout() { claude auth logout >/dev/null 2>&1; }
alone() { mkdir -p .agenity; echo 'unset HTTPS_PROXY NO_PROXY' > .agenity/commands.sh; export CLAUDE_ENV_FILE=$HOME/.agenity/commands.sh; }
`

// Codex has one folder for all that it keeps. That one goes away with the container, and its sign-in there is a link into the
// folder of the account: Codex reads and renews it through the link. At a sign-in it removes such a link and leaves a file, so
// then the folder of the account is its folder. Without an account that is the one in a Pod that lies in memory (internal/pods).
// Only its server for programs says as whom somebody is signed in. That one goes on until nobody asks any more, and nobody
// waits for its end.
const codexThere = `
program=Codex maker=ChatGPT account=$AGENITY_ACCOUNT_AT file=auth.json none=Notloggedin
folder=${account:-$HOME/.claude}
ready() {
  mkdir -p .codex "$folder"
  [ -s .codex/config.toml ] || printf '%s' '` + codexAlways + `' > .codex/config.toml
  ln -sf "$folder/$file" .codex/
}
status() { codex login status; }
who() {
  while read -r line; do
    echo "$line"
    case $line in *'"id":2'[,}]*) break ;; esac # also where it says that it could not find out
  done < <(codex app-server 2>/dev/null < <(
    printf '%s\n' '{"id":1,"method":"initialize","params":{"clientInfo":{"name":"agenity","title":"Agenity","version":"1"}}}' \
      '{"method":"initialized"}' '{"id":2,"method":"account/read","params":{"refreshToken":false}}'
    sleep 20))
}
login() { export CODEX_HOME=$folder; exec codex -c cli_auth_credentials_store=file login --device-auth; }
logout() { CODEX_HOME=$folder codex logout >/dev/null 2>&1; }
alone() { printf '\n[shell_environment_policy]\nexclude = ["HTTPS_PROXY", "NO_PROXY"]\n' >> .codex/config.toml; }
`

// farWay finds out whether the network of the container lets the program go to its maker. Where it does, all stays as it is,
// and it can open pages of the web too. Where it does not, the program goes through Agenity, over the line that is there
// (docs/adr/0092). Nothing else of the container uses these variables: git, the tools and the other models are at $home.
const farWay = `
for host in $AGENITY_MAKER; do
  curl -sI -o /dev/null --connect-timeout 5 --max-time 10 "https://$host/" && continue
  export HTTPS_PROXY=$AGENITY_HOME NO_PROXY=127.0.0.1,localhost
  alone
  break
done
`

// asksWho asks the program of an account in a container who is signed in there. It can need its maker for that.
func asksWho(account string) line.Command {
	return line.Command{Argv: []string{"/bin/bash", "-c", signerOf(account).there + "ready\nalone() { :; }\n" + farWay + "who"}, Dir: farHome,
		Env: []string{"HOME=" + farHome, "DISABLE_AUTOUPDATER=1", "AGENITY_HOME=" + farAddress, "AGENITY_MAKER=" + theirHosts(signerOf(account)), "AGENITY_ACCOUNT_AT=" + farClaude}}
}

// theirHosts are the hosts of the maker to which a program signs in, for farWay.
func theirHosts(s *signer) string {
	_, hosts := s.hosts()
	return strings.Join(hosts, " ")
}
