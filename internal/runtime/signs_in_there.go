package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

// The Claude accounts in the cluster of this installation, where each has a disk of its own that
// Agenity does not see (FarPlace.Apart). A person signs in there once for each account.
//
// No agent waits for that. While nobody has signed in there, an agent on the account starts and
// stays in this installation, and the page asks the person once for each account. Whoever answers
// gets the program's own sign-in in a small container with the disk of the account, as in the
// window for an account here (claude_login.go). Then its agents may go there (moves.go).
//
// Agenity keeps a note of which accounts are signed in there, and nothing else about them: it knows
// it from what Claude Code itself says in a container (claude auth status). No sign-in is opened,
// copied or read.

// thereBook is that note. The zero value is ready to use.
type thereBook struct {
	mu    sync.Mutex
	since map[string]time.Time // by account; nil until it is read
}

func (r *Runtime) therePath() string { return filepath.Join(r.stateDir, "signed-in-there.json") }

func (r *Runtime) thereLocked() map[string]time.Time {
	if r.there.since == nil {
		r.there.since = map[string]time.Time{}
		b, err := os.ReadFile(r.therePath())
		if err == nil {
			err = json.Unmarshal(b, &r.there.since)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) { // then the page asks, and the window finds the sign-in
			fmt.Fprintf(os.Stderr, "[agenity-elsewhere] which accounts are signed in in the cluster cannot be read: %v\n", err)
		}
	}
	return r.there.since
}

// signedInThere says whether Claude Code found a sign-in of an account in the cluster last time.
func (r *Runtime) signedInThere(account string) bool {
	r.there.mu.Lock()
	defer r.there.mu.Unlock()
	return !r.thereLocked()[account].IsZero()
}

// noteThere keeps what Claude Code said there about an account.
func (r *Runtime) noteThere(account string, is bool) {
	r.there.mu.Lock()
	all := r.thereLocked()
	if account == "" || is == !all[account].IsZero() {
		r.there.mu.Unlock()
		return
	}
	if delete(all, account); is {
		all[account] = time.Now().UTC()
	}
	b, err := json.MarshalIndent(all, "", "  ")
	if err == nil {
		err = os.WriteFile(r.therePath()+".tmp", b, 0o600)
	}
	if err == nil {
		err = os.Rename(r.therePath()+".tmp", r.therePath())
	}
	r.there.mu.Unlock()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-elsewhere] that an account is signed in in the cluster is not saved: %v\n", err)
	}
	r.wakeShifts()
	r.broadcast()
}

// clusterApart is the cluster of this installation when it has a disk of its own for each account
// and the person lets agents run there.
func (r *Runtime) clusterApart() (id string, place FarPlace, is bool) {
	r.mu.Lock()
	for one, p := range r.far.places {
		if p.Brought && !p.Stranger && p.SignIns && p.Apart {
			id, place, is = one, p, true
		}
	}
	r.mu.Unlock()
	if !is {
		return "", FarPlace{}, false
	}
	set := register.Current().Places
	i := slices.IndexFunc(set, func(p register.Place) bool { return p.ID == id })
	if i < 0 {
		return id, place, false
	}
	one := set[i]
	one.Brought = true // as Choices says it, also of the one that the register has from the start
	return id, place, one.Ready && r.Setup().MayRunIn(one)
}

// StartsIn is where an agent starts for which place was chosen: there, or in this installation while
// nobody has signed in to its Claude account there. Only an agent that cannot run here goes there all
// the same, and asks in its terminal. The account of spec stays the one that this looked at.
func (r *Runtime) StartsIn(where string, spec *SpawnSpec) string {
	r.mu.Lock()
	place, is := r.far.places[where]
	r.mu.Unlock()
	if !is || !place.SignIns || !place.Apart || place.Stranger || !register.IsClaude(spec.AgentSlug) || r.OnlyElsewhere(spec.AgentSlug) {
		return where
	}
	one := *spec
	if err := r.accountThere(&one); err != nil || !r.signedInThere(one.account) {
		return "here"
	}
	spec.account = one.account
	return where
}

// SignInThere is a question to the person: this account needs a sign-in in the cluster too.
type SignInThere struct {
	Account string   `json:"account"`
	Label   string   `json:"label"`            // as the page calls the account
	Place   string   `json:"place"`            // the cluster, by its ID in the register
	Agents  []string `json:"agents,omitempty"` // who gets a container of its own after it
	Waits   []string `json:"waits,omitempty"`  // and which of them do nothing before it
	// Line: it stands above the page too, and not in the settings alone. That is so when one waits. Else it only makes
	// something better, so it stands there when several have shared the container for a while and nobody has put it away.
	Line bool `json:"line,omitempty"`
}

// sharesFor is how long an agent works in this installation before the page offers it a container of its own above
// everything else: nobody is asked that while they set Agenity up.
const sharesFor = time.Hour

// WhoseThere is whose an account in the cluster is: only they are asked to sign in to it there, and only
// they see that window. here is false when they were taken out.
func (r *Runtime) WhoseThere(account string) (person string, here bool) {
	if who, is := strings.CutPrefix(account, firstAccount+"-"); is && !r.hasAccount(account) {
		return who, true // firstAccountOf them
	}
	return r.ownerOf(account)
}

// SignInsThere are the questions that are open for one person: one for each Claude account of theirs that is
// connected here, and for one that agents in the cluster wait for.
func (r *Runtime) SignInsThere(person string) []SignInThere {
	where, _, is := r.clusterApart()
	if !is {
		return nil
	}
	theirs := func(account string) bool {
		who, here := r.WhoseThere(account)
		return here && who == person
	}
	var all []SignInThere
	for _, a := range r.ClaudeAccounts() {
		if a.ID != hostAccount && theirs(a.ID) && places.IsSignIn(a.ID) && !a.Ended && !r.signedInThere(a.ID) {
			all = append(all, SignInThere{Account: a.ID, Label: a.Label, Place: where})
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	long := map[string]bool{} // the accounts with one that has worked here for long enough
	for _, d := range r.desired {
		waits := d.far != nil && d.far.signIn && d.far.SignIn != ""
		if d.spec.itself || d.led != "" || d.stopped || !register.IsClaude(d.spec.AgentSlug) || d.spec.Where != "" && !(waits && d.spec.Where == where) {
			continue
		}
		on := d.spec.ClaudeAccount
		if waits {
			on = d.far.SignIn
		}
		i := slices.IndexFunc(all, func(s SignInThere) bool { return s.Account == on })
		if i < 0 && waits && theirs(on) {
			i, all = len(all), append(all, SignInThere{Account: on, Label: "Claude", Place: where})
		}
		if i >= 0 {
			all[i].Agents = append(all[i].Agents, d.spec.Name)
			long[on] = long[on] || time.Since(d.created) >= sharesFor
			if waits {
				all[i].Waits = append(all[i].Waits, d.spec.Name)
			}
		}
	}
	for i := range all {
		one := &all[i]
		slices.Sort(one.Agents)
		slices.Sort(one.Waits)
		by, later := r.shifts.Later[one.Account]
		one.Line = len(one.Waits) > 0 || len(one.Agents) > 1 && long[one.Account] && !r.shifts.StayHere && !(later && by == person)
	}
	return all
}

// SignInLater puts the question about an account away for good, on every device of that person. It goes on standing in the settings.
func (r *Runtime) SignInLater(person, account string) error {
	if !slices.ContainsFunc(r.SignInsThere(person), func(s SignInThere) bool { return s.Account == account }) {
		return nil // nobody asks them that
	}
	err := r.changeShiftBook(func(b *shiftBook) {
		if b.Later == nil {
			b.Later = map[string]string{}
		}
		b.Later[account] = person
	})
	if err == nil {
		r.broadcast()
	}
	return err
}

// ─── the window ──────────────────────────────────────────────────

// signRun is the small container in which a person signs in to an account there. It is not saved:
// what is left of one when Agenity ends, the next one takes away (sweep).
type signRun struct {
	id, at, account string
	done            bool // Claude Code said there that somebody is signed in
}

// farSignIn is what runs in it.
const farSignIn = `
home=$AGENITY_HOME
cd || exit 1
mkdir -p .claude .local/bin
ln -sf "$(command -v claude)" .local/bin/claude
tell() { claude auth status 2>/dev/null | curl -sS -X POST --data-binary @- "$home/signed-in"; }
if claude auth status >/dev/null 2>&1 && [ "$(tell)" = yes ]; then
  echo "Somebody has signed in to $AGENITY_ACCOUNT in the cluster already."
  exit 0
fi
echo "Sign in to Claude here once, for all agents of $AGENITY_ACCOUNT in the cluster. The sign-in stays on a disk of the cluster that only they have."
echo
claude auth login || exit 1
said=$(tell)
[ "$said" = yes ] && exit 0
claude auth logout >/dev/null 2>&1
echo
echo "$said"
exit 1
`

var errNoClusterApart = SetupRefusal("Agents of this installation do not run in a cluster that has a sign-in of its own.")

// StartLoginThere opens the window for an account of one person in the cluster of this installation. A
// second one for the same account ends the first.
func (r *Runtime) StartLoginThere(person, account string) (*ClaudeLogin, error) {
	_, place, is := r.clusterApart()
	if !is {
		return nil, errNoClusterApart
	}
	if account == hostAccount || !places.IsSignIn(account) || account != firstAccountOf(person) && !(r.hasAccount(account) && signerOf(account) == claudeSigns) {
		return nil, ErrNoSuchAccount
	}
	defer r.claude.window(account)()
	r.endLoginsOf(account)

	sign := &signRun{id: "sign-in-" + uuid.NewString(), account: account}
	r.mu.Lock()
	if r.far.signs == nil {
		r.far.signs = map[string]*signRun{}
	}
	r.far.signs[sign.id] = sign
	patience := r.far.pace.patience
	r.mu.Unlock()
	order := farOrder(places.Standard)
	order.ID, order.Name, order.Image, order.SignIn = sign.id, r.farName()+"sign-in", place.Image, account
	order.Settings = map[string]string{line.Variable: line.Door{To: place.Door, As: sign.id, Token: r.far.host.Invite(sign.id, patience), Key: r.far.host.Fingerprint()}.String()}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	now, err := place.Start(ctx, order)
	r.mu.Lock()
	sign.at = now.ID
	r.mu.Unlock()
	if err != nil {
		_ = r.endSign(place, sign)
		return nil, err
	}
	terminal := r.far.host.Terminal(sign.id, "sign-in", &line.Command{
		Argv: []string{"/bin/bash", "-c", farSignIn}, Dir: farHome, Rows: 32, Cols: 120,
		Env: []string{agentTerm, agentColorTerm, "HOME=" + farHome, "DISABLE_AUTOUPDATER=1", "AGENITY_HOME=" + farAddress, "AGENITY_ACCOUNT=" + r.accountName(account), signInFolderEnv + "=" + farClaude},
	})
	terminal.Say("The window opens in a small container of the cluster.")
	l := &ClaudeLogin{Session: session.Of(newSessionID("claude-login"), terminal, session.Spec{}), Account: account, There: true, stop: make(chan struct{}), over: make(chan struct{})}
	r.claude.mu.Lock()
	if r.claude.logins == nil {
		r.claude.logins = map[string]*ClaudeLogin{}
	}
	r.claude.logins[l.Session.ID] = l
	r.claude.mu.Unlock()
	go r.finishLoginThere(l, place, sign, terminal, now)
	return l, nil
}

// finishLoginThere shows what the cluster does until the window is there, waits for its end, and
// keeps what came of it. The time for the person begins when they can type.
func (r *Runtime) finishLoginThere(l *ClaudeLogin, place FarPlace, sign *signRun, terminal *line.Terminal, now places.Status) {
	ctx, cancel := context.WithCancel(context.Background())
	news := make(chan places.Status)
	go r.followSign(ctx, place, sign.at, now, news)
	r.mu.Lock()
	pace := r.far.pace
	r.mu.Unlock()
	late, tick, came := time.Now().Add(pace.patience), time.NewTicker(pace.look), false
	defer tick.Stop()
	for ended := false; !ended; {
		select {
		case <-l.Session.Done():
			ended = true
		case <-l.stop:
			ended = true
		case now = <-news:
			if now.State.Over() {
				terminal.Fail(cmp.Or(now.Reason, "Its computer went away."))
			} else if says := cmp.Or(now.Reason, farWords[now.State]); !came && says != "" {
				terminal.Say(says)
			}
		case <-tick.C:
			if up, _ := r.far.host.Line(sign.id); up && !came {
				came, late = true, time.Now().Add(r.loginLimit)
			} else if !came && now.State == places.Waiting {
				late = time.Now().Add(pace.patience)
				r.far.host.Prolong(sign.id, pace.patience)
			}
			if time.Now().After(late) {
				terminal.Fail("Nobody signed in, so this window is closed.")
			}
		}
	}
	cancel()
	_ = l.Session.Close()
	if err := r.endSign(place, sign); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-elsewhere] the container of a sign-in may still run: %v\n", err)
	}
	r.mu.Lock()
	l.done = sign.done
	r.mu.Unlock()
	if l.done {
		r.noteThere(l.Account, true)
	}
	close(l.over)
	time.AfterFunc(10*time.Minute, func() { // as finishLogin
		r.claude.mu.Lock()
		defer r.claude.mu.Unlock()
		delete(r.claude.logins, l.Session.ID)
	})
}

// followSign says each news of the place about a container, until ctx ends or it is over.
func (r *Runtime) followSign(ctx context.Context, place FarPlace, at string, known places.Status, news chan<- places.Status) {
	for ctx.Err() == nil {
		now, err := place.State(ctx, at, known)
		if err != nil && places.CodeOf(err) != places.NotThere {
			select {
			case <-ctx.Done():
			case <-time.After(2 * r.far.pace.look):
			}
			continue
		} else if err != nil {
			now = places.Status{State: places.Gone}
		}
		select {
		case <-ctx.Done():
			return
		case news <- now:
		}
		if known = now; now.State.Over() {
			return
		}
	}
}

// endSign takes the container of a window away.
func (r *Runtime) endSign(place FarPlace, sign *signRun) error {
	r.far.host.Drop(sign.id)
	r.mu.Lock()
	delete(r.far.signs, sign.id)
	at := sign.at
	r.mu.Unlock()
	if at == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return place.Stop(ctx, at)
}

// signedInAsAnother is what a person reads who signed in to an account with another address than the one as
// which its agents work. It is "" when that is the same one, and when nobody knows.
func (r *Runtime) signedInAsAnother(account, email string) string {
	note, _ := r.accountNote(account)
	if email == "" || note.Email == "" || strings.EqualFold(email, note.Email) {
		return ""
	}
	return fmt.Sprintf("You signed in as %s, but this is %s, and its agents work as %s. Try again and sign in as that one. This sign-in is taken away again.", email, r.accountName(account), note.Email)
}

// signHome answers such a container. It gets nothing, and says one thing: what Claude Code says
// about its sign-in. It hears "yes", or in a sentence for the person why that does not count.
func (r *Runtime) signHome(w http.ResponseWriter, req *http.Request, sign *signRun) {
	if path.Clean(req.URL.Path) != "/signed-in" || req.Method != http.MethodPost {
		http.NotFound(w, req)
		return
	}
	said, _ := io.ReadAll(io.LimitReader(req.Body, 1<<16))
	is, understood := answerIn(string(said))
	another := r.signedInAsAnother(sign.account, is.email)
	switch {
	case !understood || !is.signedIn:
		_, _ = io.WriteString(w, "Nobody is signed in to Claude here.")
	case another != "":
		_, _ = io.WriteString(w, another)
	default:
		r.mu.Lock()
		sign.done = true
		r.mu.Unlock()
		_, _ = io.WriteString(w, "yes")
	}
}
