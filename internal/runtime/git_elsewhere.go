package runtime

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
)

// Git for an agent on another computer. Its container has no account of anybody: it asks the
// daemon over its line, for one repository, and the daemon adds the account on the way to the
// git server (an adapter in front of the server, with the least that the agent needs). It can
// fetch all of that repository, and push to its own branch.

// serveRepository passes the three requests of git on, and nothing else.
func (r *Runtime) serveRepository(w http.ResponseWriter, req *http.Request, run *farRun) {
	what := strings.TrimPrefix(req.URL.Path, farRepository)
	service := strings.TrimPrefix(what, "/")
	if what == "/info/refs" {
		service = req.URL.Query().Get("service")
	}
	encoded := req.Header.Get("Content-Encoding")
	switch asks := what == "/info/refs" && req.Method == http.MethodGet; {
	case run.Repo == "":
		http.Error(w, "This agent was started without a repository.", http.StatusNotFound)
		return
	case !asks && (what != "/git-upload-pack" && what != "/git-receive-pack" || req.Method != http.MethodPost),
		service != "git-upload-pack" && service != "git-receive-pack":
		http.Error(w, "On this way an agent can fetch and push, and nothing else.", http.StatusNotFound)
		return
	case encoded != "" && (encoded != "gzip" || service == "git-receive-pack"):
		http.Error(w, "Agenity cannot read this request.", http.StatusUnsupportedMediaType)
		return
	case what == "/git-receive-pack":
		body, no := readPush(req.Body, "refs/heads/"+r.pushesTo(run))
		if no != nil {
			no.answer(w, req.Body)
			return
		}
		req.Body = io.NopCloser(body)
	}
	to, err := url.Parse(dotGit(run.Repo) + what)
	if err != nil {
		http.Error(w, "The address of the repository cannot be read.", http.StatusBadGateway)
		return
	}
	if what == "/info/refs" {
		to.RawQuery = url.Values{"service": {service}}.Encode()
	}
	login, has := r.farLogin(run)
	if err := login.fresh(r.stateDir, run.Repo); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	(&httputil.ReverseProxy{
		FlushInterval: -1, // git shows how far it is
		Transport:     gitWay,
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL, p.Out.Host = to, to.Host
			sent := p.Out.Header
			p.Out.Header = http.Header{"User-Agent": {"git/agenity"}}
			for _, name := range []string{"Accept", "Content-Type", "Content-Encoding", "Git-Protocol"} {
				if v := sent.Values(name); len(v) > 0 {
					p.Out.Header[name] = v
				}
			}
			if has {
				p.Out.SetBasicAuth(login.pair())
			}
		},
		ModifyResponse: func(res *http.Response) error {
			for _, name := range []string{"Set-Cookie", "Www-Authenticate", "Location"} {
				res.Header.Del(name)
			}
			say := ""
			switch {
			case res.StatusCode/100 == 3: // to somewhere that the account is not for
				say, res.StatusCode = "The repository has another address now. Start the agent with that one.", http.StatusBadGateway
			case (res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusNotFound) && !has:
				say, res.StatusCode = "The git server wants an account for this, and Agenity has none for this agent. A person can add one under Accounts. The next agent that a person starts gets it.", http.StatusForbidden
			case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
				// Not 401: git would ask for a password, and nobody there has one.
				say, res.StatusCode = "The git server refuses the account that Agenity has for it.", http.StatusForbidden
			default:
				return nil
			}
			_ = res.Body.Close()
			res.Status, res.ContentLength = "", int64(len(say)+1)
			res.Header = http.Header{"Content-Type": {"text/plain; charset=utf-8"}, "Content-Length": {strconv.Itoa(len(say) + 1)}}
			res.Body = io.NopCloser(strings.NewReader(say + "\n"))
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) { // the error can have the address in it
			http.Error(w, "The git server gives no answer.", http.StatusBadGateway)
		},
	}).ServeHTTP(w, req)
}

// gitWay is http.DefaultTransport without its own gzip, so that all passes as it is.
var gitWay = func() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DisableCompression = true
	return discovery.Way(t)
}()

// farAccount is the account that an agent begins with elsewhere: that of the project, for which a
// person may have picked one of two (accountNow), else the one that counts for new work.
func (r *Runtime) farAccount(spec SpawnSpec) boundAccount {
	if spec.noAccount || spec.RepoURL == "" {
		return boundAccount{}
	}
	logins, server := gitLogins(r.stateDir), GitServer(spec.RepoURL)
	may := func(b boundAccount) bool {
		return b.Person == spec.For || r.goesOnWith(gitLogin{id: b.ID, person: b.Person}, spec.Team, spec.For)
	}
	picked := boundAccount{}
	if i := slices.IndexFunc(logins, func(l gitLogin) bool {
		return l.id == spec.GitProvider && GitServer(l.address) == server && may(l.bound())
	}); i >= 0 {
		picked = logins[i].bound()
	}
	its, err := accountNow(r.stateDir, spec.RepoURL, picked, may)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: %s has no login elsewhere: %v\n", spec.Name, err)
		return boundAccount{}
	}
	if its.Server != "" {
		return its
	}
	if l, ok := chooseLogin(thatServe(logins, []string{spec.For}), spec.RepoURL, ""); ok {
		return l.bound()
	}
	return boundAccount{}
}

// farAccounts is farAccount as a run keeps it. In the place of an App a version before gets the token that the
// project had until then, or else one that it would take itself.
func (r *Runtime) farAccounts(spec SpawnSpec) (account, app boundAccount) {
	account = r.farAccount(spec)
	if !isApp(account.ID) {
		return account, app
	}
	app, account = account, boundAccount{}
	tokens := slices.DeleteFunc(gitLogins(r.stateDir), func(l gitLogin) bool { return l.short != nil })
	tokens = thatServe(tokens, []string{app.Person, spec.For})
	projects, err := readProjects(r.stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: with which token a version before goes on cannot be noted: %v\n", err)
	}
	for _, p := range projects {
		if p.Before != nil && SameRepository(p.Address, spec.RepoURL) && slices.ContainsFunc(tokens, p.Before.is) {
			return *p.Before, app
		}
	}
	if l, has := chooseLogin(tokens, spec.RepoURL, ""); has {
		account = l.bound()
	}
	return account, app
}

// gitAccount is the account at the git server with which it began.
func (run *farRun) gitAccount() boundAccount {
	if run.App.Server != "" {
		return run.App
	}
	return run.Account
}

// farLogin is the login that the daemon uses for the repository of a run: that of the account that
// its project has now, as for an agent here (accountNow). When a person removed that one it has none,
// and one that began without an account gets none later. The account of somebody who orders no work in
// the project any more is none for it either.
func (r *Runtime) farLogin(run *farRun) (gitLogin, bool) {
	began := run.gitAccount()
	if run.NoAccount || began.Server == "" {
		return gitLogin{}, false
	}
	r.mu.Lock()
	of, team, orderer := run.agent, "", ""
	if of != nil {
		team, orderer = of.spec.Team, of.spec.For
	}
	r.mu.Unlock()
	may := func(b boundAccount) bool {
		if of == nil { // nobody has ordered it yet, see farAccount
			return b.Person == began.Person || (gitLogin{id: b.ID}).ofInstallation()
		}
		return r.goesOnWith(gitLogin{id: b.ID, person: b.Person}, team, orderer)
	}
	its, err := accountNow(r.stateDir, run.Repo, began, may)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: an agent elsewhere has no login: %v\n", err)
		return gitLogin{}, false
	}
	login, has := (&project{Accounts: []boundAccount{its}}).loginOf(gitLogins(r.stateDir), run.Repo, "", nil)
	if !has || !its.is(login) || !may(login.bound()) {
		return gitLogin{}, false
	}
	return login, true
}

// Beside is what a person's new agent works on when it is added to the work of the agent called
// name: its folder where both run here, else its repository with the same account.
func (r *Runtime) Beside(name string) (cwd, repo, account string, err error) {
	r.mu.Lock()
	info, err := r.agentLocked(name)
	if err != nil {
		r.mu.Unlock()
		return "", "", "", err
	}
	if d := r.desired[info.AgentID]; d == nil || d.far == nil {
		cwd = info.Cwd
	}
	r.mu.Unlock()
	repo, account, _, err = r.farRepositoryFor(name)
	return cwd, repo, account, err
}

// farRepositoryFor is what an agent that the agent called name starts elsewhere works on: the
// repository of name, with the same account. noAccount says that name itself has none for its
// server. An agent can write any address into its clone, and must not get at another repository
// that way: one at the built-in Git server that is not its own is none. The error says that nobody can
// tell now which one is its own.
func (r *Runtime) farRepositoryFor(name string) (repo, account string, noAccount bool, err error) {
	r.mu.Lock()
	info, gone := r.agentLocked(name)
	if d := r.wantedLocked(name); gone != nil && d != nil && r.notBesideLocked(d.spec) != nil { // it runs nowhere until it has its container
		info, gone = d.infoLocked(), nil
		info.folder = d.spec.folder
	}
	if gone != nil {
		r.mu.Unlock()
		return "", "", true, nil
	}
	repo, cwd, real := info.RepoURL, info.Cwd, info.folder.real
	var far *farRun
	if d := r.desired[info.AgentID]; d != nil {
		far, account = d.far, d.spec.GitProvider
	}
	r.mu.Unlock()
	if far != nil {
		login, has := r.farLogin(far)
		return far.Repo, login.id, !has, nil
	}
	if repo == "" {
		repo = r.deriveRepoURL(cwd)
	}
	if its, err := r.itsRepository(real, repo); !its {
		return "", "", true, err
	}
	all := r.sharedHome() // it works as the person, with all accounts of the person
	clone, ok := r.cloneOf(real)
	if !ok && all {
		return repo, account, false, nil
	}
	if !ok {
		return repo, "", true, nil
	}
	r.workspaceMu.Lock()
	defer r.workspaceMu.Unlock()
	servers, no := readCloneServers(r.stateDir)
	if !all && (no != nil || !slices.Contains(servers[filepath.Base(clone)], GitServer(repo))) {
		return repo, "", true, nil
	}
	projects, no := readProjects(r.stateDir)
	if no != nil {
		return repo, "", true, nil
	}
	login, has := projects[filepath.Base(clone)].loginOf(gitLogins(r.stateDir), repo, "", begunBy(r.stateDir, cloneKey(clone)))
	return repo, login.id, !has, nil
}

// publicRepository says whether everybody can read a repository. In doubt not.
func publicRepository(ctx context.Context, repo string) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dotGit(repo)+"/info/refs?service=git-upload-pack", nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "git/agenity") // some servers show others a page
	client := discovery.NewClient()             // it follows nobody to another server
	client.Transport = gitWay
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK && res.Header.Get("Content-Type") == "application/x-git-upload-pack-advertisement"
}

// farGitConfig makes git in the container ask the daemon for its repository, and names whose
// commits these are that an agent makes for this person, as in the clones of here.
func (r *Runtime) farGitConfig(run *farRun, person string) string {
	id := nobody
	if login, has := r.farLogin(run); has {
		if providers, err := LoadGitProviders(r.stateDir); err == nil {
			for _, p := range providers {
				if p.CommitName != "" && p.login().variable == login.variable {
					id = r.commitsFor(person, p)
				}
			}
		}
	}
	quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ")
	text := fmt.Sprintf("[user]\n\tname = \"%s\"\n\temail = \"%s\"\n[push]\n\tdefault = current\n\tautoSetupRemote = true\n[advice]\n\tdetachedHead = false\n",
		quoted.Replace(id.name), quoted.Replace(id.email))
	if run.Repo != "" {
		text += fmt.Sprintf("[url \"%s\"]\n\tinsteadOf = \"%s\"\n", farAddress+farRepository, quoted.Replace(dotGit(run.Repo)))
	}
	return text
}

// pushWord is what git itself asks for with a push. Some servers do more when one asks for it, for
// example merge, so a word that is not here goes to no server.
var pushWord = regexp.MustCompile(`^(report-status|report-status-v2|side-band-64k|quiet|atomic|(object-format|agent|session-id)=[!-~]*)$`)

var pushLine = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64}) ([0-9a-f]{40}|[0-9a-f]{64}) (\S+)$`)

// noPush is a push that does not go on, and what the server would say about it.
type noPush struct {
	refs         []string
	report, band bool
	why          string
}

// readPush reads what a push asks for, which stands before the files, and returns all of it
// again. Only one branch may change, and it may not go.
func readPush(body io.Reader, branch string) (io.Reader, *noPush) {
	var read bytes.Buffer
	in := bufio.NewReader(body)
	no := &noPush{}
	refuse := func(why string) (io.Reader, *noPush) {
		no.why = why
		return nil, no
	}
	first, why := true, ""
	for {
		var size [4]byte
		if _, err := io.ReadFull(in, size[:]); err != nil {
			return refuse("this is no push")
		}
		n, err := strconv.ParseUint(string(size[:]), 16, 16)
		if err != nil || n > 0 && n < 5 || read.Len()+int(n) > 1<<20 {
			return refuse("this is no push")
		}
		read.Write(size[:])
		if n == 0 {
			break
		}
		line := make([]byte, n-4)
		if _, err := io.ReadFull(in, line); err != nil {
			return refuse("this is no push")
		}
		read.Write(line)
		text, can, more := strings.Cut(string(line), "\x00")
		text = strings.TrimSuffix(text, "\n")
		if first && more {
			all := strings.Fields(can)
			no.report = slices.Contains(all, "report-status") || slices.Contains(all, "report-status-v2")
			no.band = slices.Contains(all, "side-band-64k")
			for _, word := range all {
				if name, _, _ := strings.Cut(word, "="); name == "push-options" {
					why = "an agent on another computer pushes without options"
				} else if !pushWord.MatchString(word) && why == "" {
					why = "Agenity does not know all that this push asks for"
				}
			}
		} else if more {
			return refuse("this is no push")
		}
		if strings.HasPrefix(text, "shallow ") {
			continue
		}
		first = false
		m := pushLine.FindStringSubmatch(text)
		if m == nil { // a signed push, for example
			return refuse("Agenity cannot read this push")
		}
		no.refs = append(no.refs, m[3])
		switch {
		case m[3] != branch:
			why = "this agent pushes to " + strings.TrimPrefix(branch, "refs/heads/") + " only"
		case strings.Trim(m[2], "0") == "":
			why = "the branch of an agent stays: the next one goes on from it"
		}
	}
	if why != "" {
		return refuse(why)
	}
	return io.MultiReader(&read, in), nil
}

// answer says no as a git server does, so that git shows why.
func (no *noPush) answer(w http.ResponseWriter, rest io.Reader) {
	_, _ = io.Copy(io.Discard, rest) // git hears nothing before it has sent all
	if !no.report || len(no.refs) == 0 {
		http.Error(w, no.why, http.StatusForbidden)
		return
	}
	line := func(s string) string { return fmt.Sprintf("%04x%s", len(s)+4, s) }
	report := line("unpack ok\n")
	for _, ref := range no.refs {
		report += line("ng " + ref + " " + no.why + "\n")
	}
	report += "0000"
	if no.band {
		all := report
		for report = ""; all != ""; {
			n := min(len(all), 60000)
			report, all = report+line("\x01"+all[:n]), all[n:]
		}
		report += "0000"
	}
	w.Header().Set("Content-Type", "application/x-git-receive-pack-result")
	_, _ = io.WriteString(w, report)
}
