package runtimehttp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A ticket that waits for its proof always has somebody who is asked (docs/adr/0057). The one who leads asks. When it has let that
// pass, Agenity asks in its place: first another agent, then the person. Each minute somebody looks what is due, see KeepsForYou.

const (
	againInVain = 10 * time.Minute // so long nobody tries again what a Git server has just refused
	onItsWay    = time.Minute      // so long a question can take from the log to the list of the person
	mostToOpen  = 3
	mostLook    = 2 // so many agents are asked about a ticket where the person is not: one that is there, and one that is started for it
)

// inVain is when nobody could be asked about a ticket.
type inVain struct {
	mu sync.Mutex
	at map[string]time.Time
}

func (v *inVain) lately(ticket string, now time.Time) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return now.Sub(v.at[ticket]) < againInVain
}

func (v *inVain) was(ticket string, now time.Time) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.at == nil {
		v.at = map[string]time.Time{}
	}
	v.at[ticket] = now
}

// asksNext is who is asked next about a ticket.
type asksNext struct {
	lead          string // in whose name
	agent, person bool   // which of them can be
	nobody        bool   // where neither can, the work goes on all the same
}

// asksInPlace asks about all tickets that wait for their proof, and of which nobody is asked any more.
func (s *Server) asksInPlace(ctx context.Context, now time.Time) {
	if s.Scribe == nil {
		return
	}
	for _, repo := range s.rt.TicketRepos() {
		var due []foryou.Item
		lead := ""
		for _, t := range s.Scribe.ToProve(ctx, repo) {
			ticket := fmt.Sprint(repo, "#", t.Number)
			_, is := s.isDue(repo, t, now)
			if !is || s.hand.has(repo, t.Number) || s.inVain.lately(ticket, now) || s.Rounds != nil && s.Rounds.Checking(ctx, repo, t.Number) {
				continue
			}
			known := s.Scribe.ToProve(ctx, repo) // all of that can take a while, and the one who leads can have asked meanwhile
			at := slices.IndexFunc(known, func(o board.ToProve) bool { return o.Number == t.Number })
			if at < 0 {
				continue
			}
			t = known[at]
			next, is := s.isDue(repo, t, now)
			if !is {
				continue
			}
			asks, cancel := context.WithTimeout(ctx, time.Minute)
			q, err := s.asksSomebody(asks, repo, t, next, now)
			cancel()
			if err != nil {
				s.inVain.was(ticket, now)
				fmt.Fprintf(os.Stderr, "[for-you] nobody is asked whether ticket #%d works: %v\n", t.Number, err)
			} else if q != nil {
				due, lead = append(due, *q), next.lead
			}
		}
		if len(due) > 0 {
			s.rt.AsksInPlaceOf(lead, due)
		}
	}
}

// personWas is the newest question to the person whether this ticket works. open: they are asked now. said: since the ticket is in they have
// answered in words that prove nothing, or somebody has closed it while they were asked. They are not asked again then.
func (s *Server) personWas(repo string, t board.ToProve) (q foryou.Item, open, said bool) {
	all := s.rt.ForYou().All(func(q foryou.Item) bool {
		return q.Kind == foryou.Question && q.Proof && q.Ticket == t.Number && q.Repo == repo
	})
	for _, one := range all {
		q, open = one, open || one.Open()
	}
	if t.Them && !q.Open() {
		verdict, _, _ := board.Verdict(q.Said)
		said = (q.How == foryou.Answered || q.How == foryou.InTheChat) && !verdict || q.How == foryou.Closed && q.Said != runtime.NoProofNow(t.Number)
	}
	return q, open, said
}

// isDue says whether somebody has to be asked now, and who can be.
func (s *Server) isDue(repo string, t board.ToProve, now time.Time) (next asksNext, is bool) {
	q, open, said := s.personWas(repo, t)
	if open || now.Before(t.From) {
		return next, false
	}
	since := t.In
	switch {
	case t.Asked.Agent != "":
		since, is = t.Since, !s.rt.StillLooks(t.Asked, t.Since, now) // and one is enough
	case t.Asked.Person && !s.rt.MayAskAt(repo, limits.ProofAsk): // that was before
		since, next.agent = t.Since, t.Agents
	case t.Asked.Person && said:
		since, next.agent = q.Ended, t.Agents
	case t.Asked.Person: // nobody is there any more who would hear the answer
		since, is = t.Since, now.Sub(t.Since) >= onItsWay
	default:
		next.agent = t.Agents
	}
	lead, let, idle := s.rt.LetPass(repo, t.Number, since, now)
	if next.agent || t.Asked == (ledger.By{}) {
		is = idle || let && !t.Asked.Person // what it let pass was before they have said something
	}
	if next.lead, next.person = lead, !said; !s.rt.MayAskAt(repo, limits.ProofAsk) { // docs/adr/0098
		next.person, next.agent, next.nobody = false, t.Agents && t.Tried < mostLook, true
		return next, (is || t.Asked.Person) && lead != "" && (next.agent || !s.nobodyLooked(repo, t))
	}
	return next, is && lead != "" && (next.agent || next.person)
}

// looksAt is a ticket that waits for its proof, and with whom that is.
type looksAt struct {
	Ticket int    `json:"ticket"`
	Who    string `json:"who,omitempty"`   // an agent or another person, nobody while Agenity sees to it that somebody looks
	Yours  bool   `json:"yours,omitempty"` // whoever reads it was asked and has not said it: they still can, in the ticket
}

// whoLooks are those of a project for which nothing stands under what waits for whoever asks.
func (s *Server) whoLooks(ctx context.Context, repo string, now time.Time) (all []looksAt) {
	for _, t := range s.Scribe.ToProve(ctx, repo) {
		q, open, said := s.personWas(repo, t)
		one := looksAt{Ticket: t.Number}
		switch {
		case open && s.isFor(ctx, q):
			continue
		case open:
			one.Who = s.notMeThen(ctx, q.Person, q.At)
		case t.Asked.Agent != "" && s.rt.StillLooks(t.Asked, t.Since, now):
			one.Who = cmp.Or(s.rt.NameNow(t.Asked.ID), t.Asked.Agent)
		case said:
			one.Yours = s.isFor(ctx, q)
		}
		all = append(all, one)
	}
	return all
}

// asksSomebody asks an agent, and returns the question when it is one for the person. nil and no error: nobody can be asked.
func (s *Server) asksSomebody(ctx context.Context, repo string, t board.ToProve, next asksNext, now time.Time) (*foryou.Item, error) {
	ticket := fmt.Sprint(repo, "#", t.Number)
	if said, is := s.toMerge.Load(ticket); is && now.Sub(said.(time.Time)) < limits.Reads(s.rt.LimitAt).Long(repo, limits.MergeWaits) {
		return nil, nil // the lead can still take it in
	}
	b, err := board.Open(s.rt.StateDir(), repo)
	if err != nil {
		return nil, err
	}
	issue, err := b.Read(ctx, t.Number)
	if err != nil {
		return nil, err
	}
	holder := s.rt.Holding(repo)[t.Number]
	by, sign := ledger.By{Agent: runtime.Itself}, func(text string) string { return board.SignedBy(text, runtime.Itself) }
	opens := s.toOpen(ctx, repo, next.lead, issue, t.In)
	outside := s.Scribe.NotIn(ctx, repo, t.Number)
	if _, said := s.toMerge.Load(ticket); outside != "" && !said {
		s.toMerge.Store(ticket, now)
		return nil, s.fromItself(ctx, s.rt.WhoDoes(next.lead, rules.MergeIt), fmt.Sprintf("Ticket #%d “%s” is handed in, and its change lies on the branch %s: the main branch does not have it. Merge it when its checks are green, or delete that branch at the Git server when nobody needs it. Until then no agent can prove the ticket.", t.Number, issue.Title, outside), forEverybody)
	} else if outside == "" {
		s.toMerge.Delete(ticket)
	}
	no := "nobody knows who has built it, or nothing shows yet that it holds"
	if next.agent && issue.Proven != "" && outside == "" {
		can := s.rt.WhoCanLook(next.lead, repo, s.Scribe.Builders(repo, t.Number, holder))
		if next.nobody && (t.Tried > 0 || len(can) == 0) {
			name, err := s.rt.HelperFor(next.lead, rules.LookAtIt, runtime.Ticket{})
			if err != nil {
				can, no = nil, strings.TrimSuffix(err.Error(), ".")
			} else {
				can = []string{name}
			}
		}
		for _, name := range can {
			is, err := s.Scribe.AsksForProof(ctx, repo, t.Number, by, s.rt.By(name), holder, "", sign)
			if errors.As(err, &board.Builder{}) {
				continue
			} else if err != nil {
				return nil, err
			}
			why := ""
			if len(opens) > 0 {
				why = whatToOpen(opens)
			}
			return nil, s.fromItself(ctx, name, board.AsksToLook(s.rt.TextAt, repo, is, why), forEverybody)
		}
	}
	if next.nobody && outside == "" {
		if issue.Proven == "" {
			no = "it does not say when it is proven"
		} else if t.Tried >= mostLook {
			no = "the agents that were asked have not said it"
		}
		return nil, s.saysNobodyLooked(ctx, b, repo, next.lead, t, issue.Title, no)
	}
	if !next.person {
		return nil, nil
	}
	why := whatToSee(issue, opens)
	if outside != "" {
		why += " " + board.CountsOutside(outside)
	}
	is, err := s.Scribe.AsksForProof(ctx, repo, t.Number, by, ledger.By{Person: true}, holder, why, sign)
	if err != nil {
		return nil, err
	}
	q := board.AsksThem(repo, is, why)
	q.Opens = opens
	return &q, nil
}

func unseenKey(repo string, t board.ToProve) string {
	return fmt.Sprintf("unseen/%s#%d/%d", repo, t.Number, t.In.Unix())
}

func (s *Server) nobodyLooked(repo string, t board.ToProve) bool {
	key := unseenKey(repo, t)
	return len(s.rt.ForYou().All(func(i foryou.Item) bool { return i.Key == key })) > 0
}

// saysNobodyLooked says once at a ticket, to the one who leads and to the person that nobody has looked whether it works. What builds on it goes on.
func (s *Server) saysNobodyLooked(ctx context.Context, b *board.Board, repo, lead string, t board.ToProve, title, why string) error {
	if s.nobodyLooked(repo, t) {
		return nil
	}
	is, _ := s.rt.Standing(lead)
	s.rt.Puts(foryou.Item{Kind: foryou.News, Team: is.Team, Repo: repo, Ticket: t.Number, Key: unseenKey(repo, t), Title: fmt.Sprintf("Nobody has looked whether ticket #%d works", t.Number),
		Text: fmt.Sprintf("Ticket #%d “%s” is built, and nobody has looked whether it works: %s. What builds on it goes on. When you want to look yourself, say it at the ticket.", t.Number, title, why)})
	_, err := b.Comment(ctx, t.Number, board.SignedBy(fmt.Sprintf("Nobody has looked whether this works: %s. What builds on it goes on.", why), runtime.Itself))
	return errors.Join(err, s.fromItself(ctx, lead, fmt.Sprintf("Nobody has looked whether ticket #%d “%s” works: %s. Here the person is not asked. Do not wait for it: go on, also with what builds on it. Whoever can look at it later says it with agenity.prove.", t.Number, title, why), forEverybody))
}

// ─── what they are to look at ────────────────────────────────────

func whatToOpen(opens []string) string {
	if len(opens) == 1 {
		return "Open " + opens[0] + "."
	}
	return "Open " + strings.Join(opens[:len(opens)-1], ", ") + " and " + opens[len(opens)-1] + "."
}

// whatToSee is what the person reads who is asked whether a ticket works.
func whatToSee(is board.Issue, opens []string) string {
	open, proven := "Nobody has said what to open. What was done stands in the ticket.", "The ticket does not say when it is proven: look whether it does what its title says."
	if len(opens) > 0 {
		open = whatToOpen(opens)
	}
	if when := strings.Join(strings.Fields(is.Proven), " "); when != "" {
		if proven = "It is proven when: " + when; !strings.HasSuffix(when, ".") {
			proven += "."
		}
	}
	return open + " " + proven
}

var (
	aTicket   = regexp.MustCompile(`(?i)(?:#|\bticket )(\d+)\b`)
	anAddress = regexp.MustCompile("https?://[^\\s<>()\\[\\]\"\x60*]+")
	aFile     = regexp.MustCompile(`(?i)(?:/|\b)\w[\w./@+-]*\.(?:html?|md|pdf|txt|csv|png|jpe?g|gif|webp|svg|mp3|mp4|webm|docx|xlsx|pptx)\b`) // that a person looks at, and no code
	inServer  = regexp.MustCompile("/(?:src|raw|media)/(?:branch|commit|tag)/[^/]+/(.+)$")                                                    // a file at a Git server
)

// toOpen is what there is to open of a ticket: what its lead has named to the person, else what the ticket names where it says when it is
// proven. It is an address, or a file that a person can look at and that is there in the folder of the lead.
func (s *Server) toOpen(ctx context.Context, repo, lead string, is board.Issue, in time.Time) (opens []string) {
	who, _ := s.rt.Standing(lead)
	about := func(text string) (its, others bool) {
		for _, n := range aTicket.FindAllStringSubmatch(text, -1) {
			its, others = its || n[1] == fmt.Sprint(is.Number), others || n[1] != fmt.Sprint(is.Number)
		}
		return its, others
	}
	by, known := s.rt.OrderIn(lead)
	if !known {
		by.Person = ""
	}
	rows := s.chatRows(s.inNameOf(ctx, by.Person), lead, who.Team)
	for _, own := range []bool{true, false} { // first what is said of this ticket, then what can only be about it
		for _, m := range slices.Backward(rows) {
			if m.ByPerson || ofTheProgram(m) || m.Item != nil && (m.Item.Proof || m.Item.Checks != "") {
				continue
			}
			its, others := about(m.Body)
			if its = its || m.Item != nil && m.Item.Ticket == is.Number; its != own || !own && (others || m.Item != nil && m.Item.Ticket != 0 || s.Scribe.AnotherBetween(repo, is.Number, m.At, in)) {
				continue
			}
			if opens = s.named(lead, m.Body); len(opens) > 0 {
				return opens
			}
		}
	}
	return s.named(lead, is.Proven)
}

// named are the files and addresses in a text, each once.
func (s *Server) named(agent, text string) (all []string) {
	add := func(one string) {
		if one != "" && !slices.Contains(all, one) && len(all) < mostToOpen {
			all = append(all, one)
		}
	}
	file := func(path string) {
		if name, is := s.rt.NamedFile(agent, path); is {
			add(name)
		}
	}
	here, _ := url.Parse(s.rt.BuiltInGit())
	for _, address := range anAddress.FindAllString(text, -1) {
		address = strings.TrimRight(address, ".,;:!?")
		at, err := url.Parse(address)
		if err != nil || at.Host == "" {
			continue
		}
		if in := inServer.FindStringSubmatch(at.Path); in != nil {
			file(in[1])
		} else if here == nil || at.Host != here.Host { // nobody but Agenity and its agents opens anything there
			add(address)
		}
	}
	for _, path := range aFile.FindAllString(anAddress.ReplaceAllString(text, " "), -1) {
		file(path)
	}
	return all
}
