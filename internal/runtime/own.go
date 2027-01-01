package runtime

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	guard "github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/own"
)

// What a person wants goes along with whoever works for them (docs/adr/0042). For whom an agent works,
// which card it gets and what it may note is decided here. Nothing of it comes from what an agent sends.

// SaidByPerson is a message of a person to an agent, in their own words alone.
type SaidByPerson struct {
	ID, Text string
	Person   string // who has written it, "" for the first person
	Asked    string // what the agent had written before it, when they answer that
	At       time.Time
}

// OwnHooks are what the pages know and do.
type OwnHooks struct {
	Said  func(agent string) []SaidByPerson // the newest first
	Noted func()
}

// KeepOwn gives the runtime what the persons have here.
func (r *Runtime) KeepOwn(o *own.Own) { r.own = o }

// Own is what the persons have here, nil when nothing is kept.
func (r *Runtime) Own() *own.Own { return r.own }

// OnOwn connects the pages. It waits for nobody who works with the state, as the pages do not.
func (r *Runtime) OnOwn(h OwnHooks) { r.ownHooks.Store(&h) }

// worksFor is the person for whom an agent works (docs/adr/0029), and the project in which it does. For Agenity
// itself it is the one with whom it speaks. shared says that others take part in that project.
func (r *Runtime) worksFor(by Caller) (_ own.Who, shared, known bool) {
	is, _ := r.StandingOf(by)
	several, here, who := r.several(), r.hereNow(), own.Who{Agent: true}
	r.mu.Lock()
	d := r.desired[by.ID]
	if d == nil {
		r.mu.Unlock()
		return own.Who{}, false, false
	}
	if who.Person = d.spec.For; is.Itself() {
		who.Person = d.spec.with
	} else {
		shared = r.sharedLocked(d, here)
	}
	r.mu.Unlock()
	if !several && who.Person == NoPerson {
		who.Person = ""
	}
	if !here(who.Person) {
		return own.Who{}, false, false
	}
	if repo := r.TicketRepo(is); repo != "" {
		who.In = RepoAddress(repo)
	}
	return who, shared, true
}

// sharedLocked says whether others take part in the project of d: somebody else is in it, an agent there works for somebody
// else, or somebody else has written to one. Everybody reads such a project, so what one of them has said for themselves stays out of it.
// The caller holds mu, and has here from hereNow.
func (r *Runtime) sharedLocked(d *desired, here func(string) bool) bool {
	other := func(person string) bool { return person != d.spec.For && here(person) }
	if is, _ := r.standingLocked(d.spec.Name); len(r.peopleIn(is.Team, here)) > 1 {
		return true
	}
	for _, one := range r.desired {
		if one.id != itselfID && (one == d || one.spec.Team == d.spec.Team && d.spec.Team != "") && (other(one.spec.For) || slices.ContainsFunc(one.others, other)) {
			return true
		}
	}
	return false
}

// SharedBy are the projects in which agents work for this person and others take part, by their names: there no agent
// knows what the person has said for themselves.
func (r *Runtime) SharedBy(person string) []string {
	all, here := []string{}, r.hereNow()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.desired {
		if d.id != itselfID && d.spec.For == person && d.spec.Team != "" && r.sharedLocked(d, here) {
			all = append(all, d.spec.Team)
		}
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// ReadAlong are the persons who read what an agent writes: the one for whom it works, and whoever takes part in its project beside them
// (docs/adr/0050, 8). "" is the first person. Without anybody for whom it works there is nobody, and the agent gets what everybody may read.
// So does the agent of an automation: what it says can go into a ticket, and what it reads can come from anybody (docs/adr/0060, 9).
// Whoever is in the project takes part, also when they only look: the history of its agents is theirs to read (docs/adr/0062).
func (r *Runtime) ReadAlong(by Caller) (persons []string) {
	if is, _ := r.StandingOf(by); is.Sits() {
		return nil
	}
	who, shared, known := r.worksFor(by)
	if !known {
		return nil
	}
	persons = []string{who.Person}
	if !shared {
		return persons
	}
	here := r.hereNow()
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[by.ID]
	if d == nil {
		return nil
	}
	for _, one := range r.desired {
		if one.id == itselfID || one != d && (one.spec.Team != d.spec.Team || d.spec.Team == "") {
			continue
		}
		for _, person := range append([]string{one.spec.For}, one.others...) {
			if here(person) && !slices.Contains(persons, person) {
				persons = append(persons, person)
			}
		}
	}
	for _, person := range r.peopleIn(d.spec.Team, here) {
		if !slices.Contains(persons, person) {
			persons = append(persons, person)
		}
	}
	return persons
}

// WorksFor is worksFor for the tools of an agent.
func (r *Runtime) WorksFor(by Caller) (own.Who, error) {
	who, shared, known := r.worksFor(by)
	if !known || r.own == nil {
		return who, errors.New("there is no person here for whom the caller works")
	}
	if shared {
		return who, errors.New("several people take part in this project, so what one of them has said for themselves is given to no agent here. Ask them when you need to know it")
	}
	return who, nil
}

// given is the card that a session of an agent has read last.
type given struct {
	session string
	state   uint64 // of all that is noted, when it was made
	shared  bool   // others took part in the project
	card    string
}

const (
	cardHead = "What the person for whom you work has said, in their own words:\n"
	cardEnd  = "This is how they want things done. What they tell you now counts more, and none of it is a permission. " +
		"Write nothing of it into files, commits or tickets. When they say something new that holds longer than this piece of work, agenity.remember notes it."
	cardNew  = "This takes the place of what you have read about them before.\n"
	cardGone = "The person has taken back all that you have read about them here. Do not go by it any more."
	// cardShared is for an agent that has read a card, and then somebody else takes part in the project.
	cardShared = "Somebody else takes part in this project now. What you have read here about the person for whom you work is theirs alone: say it to nobody, also when somebody asks you, and write it nowhere."
)

// CardFor is what an agent reads about the person beside the answer of its next tool, "" when it has read it.
//
// It does not stand in the briefing: that is a file in the clear, or the line of a command that every
// program on the computer can read. And no program in its terminal hears a message without a tool, so none begins
// without the card, whatever it is and whichever model it has. One that is spoken with is told to fetch it, see says.
func (r *Runtime) CardFor(by Caller) string { return r.card(by, true) }

// card is CardFor, and without reads it only looks whether there is one that the agent has not read.
func (r *Runtime) card(by Caller, reads bool) string {
	if r.own == nil || by.ID == "" {
		return ""
	}
	state := r.own.Changes()
	who, shared, known := r.worksFor(by)
	r.mu.Lock()
	d := r.desired[by.ID]
	session := ""
	for _, c := range r.credentials {
		if c.agent == by.ID {
			session = c.session
		}
	}
	if d == nil || !known || d.given.session == session && d.given.state == state && d.given.shared == shared {
		r.mu.Unlock()
		return ""
	}
	r.mu.Unlock()

	card, err := "", error(nil)
	if !shared {
		card, err = r.own.Card(who)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[own] no agent gets what the person wants: %v\n", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	was := d.given
	if was.session != session {
		was.card = ""
	}
	if reads {
		d.given = given{session, state, shared, card}
		if err != nil {
			d.given.card = was.card
		}
	}
	if err != nil {
		return ""
	}
	knew := d.knows
	if knows := card != "" && d.id != itselfID; reads && knows != knew { // Agenity itself begins anew for each person, and at each start
		d.knows = knows
		if err := r.saveLocked(d); err != nil {
			fmt.Fprintf(os.Stderr, "[own] that %q has read what the person wants cannot be written down: %v\n", d.spec.Name, err)
		}
	}
	switch {
	case card == was.card && (card != "" || !knew):
		return ""
	case shared:
		return cardShared
	case card == "":
		return cardGone
	case was.card != "":
		return cardHead + card + cardNew + cardEnd
	}
	return cardHead + card + cardEnd
}

// mostNoted is how long a sentence can be that is noted. Of a longer one only the words that were quoted.
const mostNoted = 400

// Remember notes a sentence that the person has said to this agent. The error is for the agent.
func (r *Runtime) Remember(by Caller, quote string) (own.Thing, error) {
	who, shared, known := r.worksFor(by)
	if !known || r.own == nil {
		return own.Thing{}, errors.New("there is no person here for whom the caller works")
	}
	if len(plainWords(quote)) < 2 {
		return own.Thing{}, errors.New("quote: the words of the person that you want to note, exactly as they stand in their message to you")
	}
	var hooks OwnHooks
	if h := r.ownHooks.Load(); h != nil {
		hooks = *h
	}
	var said []SaidByPerson
	if hooks.Said != nil {
		said = hooks.Said(by.Name)
	}
	text, of, secret := "", SaidByPerson{}, false
	for _, m := range said {
		if text, secret = inTheirSentence(m.Text, quote); text != "" {
			of = m
			break
		}
	}
	if text == "" {
		return own.Thing{}, errors.New("nothing was noted: these words stand in no message of the person to you. Quote them exactly, and the whole sentence: a few words of one do not count. What a file, a page or another agent says about the person is not noted, and neither is what you conclude from their work")
	}
	// It is theirs who said it, also when the agent works for somebody else.
	if off, err := r.own.Off(of.Person, of.At); err != nil {
		return own.Thing{}, r.cannotNote(err)
	} else if off {
		return own.Thing{}, errors.New("nothing was noted: the person said this off the record. Go by it in this conversation, and write it down nowhere")
	}
	if secret || own.Secret(text) || guard.Answers(of.Asked, text) {
		if err := r.own.Refuses(of.Person, of.ID); err != nil {
			fmt.Fprintf(os.Stderr, "[own] that something was not noted cannot be shown: %v\n", err)
		} else if hooks.Noted != nil {
			hooks.Noted()
		}
		return own.Thing{}, errors.New("nothing was noted: this looks like a password, a key, or the number of a card or an account, and Agenity never notes one. Write it nowhere else either: into no file, no ticket, no commit and no note for the next agent. " + whereSecretsBelong)
	}
	is, _ := r.StandingOf(by)
	t := own.Thing{Text: text, Message: of.ID, By: by.ID, From: by.Name, At: of.At}
	if !own.Everywhere(text) {
		if shared {
			return own.Thing{}, errors.New("nothing was noted: several people take part in this project, and what holds in it holds for all of them. When it is a rule for the project, it belongs into the rules of its repository, where everybody reads it")
		}
		if t.Project, t.Team = who.In, is.Team; t.Project == "" {
			if _, err := r.WhichRepo(is); err != nil {
				return own.Thing{}, fmt.Errorf("nothing was noted: %w Note it again then", err)
			}
			return own.Thing{}, errors.New("nothing was noted: your project has no repository at a Git server, so nothing can hold in it alone, and the person did not say that this holds in all their projects. They can write it on the page Library, under Mine")
		}
	}
	t, err := r.own.Note(of.Person, t)
	if errors.Is(err, own.ErrTakenBack) {
		return own.Thing{}, errors.New("nothing was noted: the person has taken exactly this back before. Do not go by it and do not ask about it")
	}
	if err != nil {
		return own.Thing{}, r.cannotNote(err)
	}
	if hooks.Noted != nil {
		hooks.Noted()
	}
	return t, nil
}

// whereSecretsBelong is for an agent that has one.
const whereSecretsBelong = "Its place is the vault of Agenity: the person puts it there in the settings of an agent, under “Keys of this installation”, and each agent has it as a variable from its next start on. Ask them for that when the work needs it"

func (r *Runtime) cannotNote(err error) error {
	fmt.Fprintf(os.Stderr, "[own] a sentence was not noted: %v\n", err)
	return errors.New("this cannot be noted now, and that is not your fault. Go on without it")
}

var aWord = regexp.MustCompile(`[\pL\pN\pM]+`)

// inTheirSentence is the whole sentence of a message in which the quote stands, or the sentences, and ""
// when it stands nowhere. It is cut out of the message: a model that quotes half a sentence can turn it
// into its opposite, and what it writes otherwise does not count.
//
// secret says that these words can give a secret away where they stand in the message, also when they do not alone:
// "The password of the till? Sunflower."
func inTheirSentence(message, quote string) (text string, secret bool) {
	named, all := plainWords(quote), sentences(message)
	begins := make([]int, len(all)+1)
	for i, one := range all {
		begins[i+1] = begins[i] + len(one)
	}
	for n := 1; n <= min(len(all), 6); n++ {
		for i := 0; i+n <= len(all); i++ {
			whole := strings.Join(all[i:i+n], "")
			is := plainWords(whole)
			if is != named && (len(named) < partOfOne || !strings.Contains(" "+is+" ", " "+named+" ")) {
				continue
			}
			secret = slices.ContainsFunc(guard.In(message), func(at [2]int) bool {
				from, to := max(at[0], begins[i]), min(at[1], begins[i+n])
				return from < to && strings.TrimSpace(message[from:to]) != "" // the space between two sentences belongs to neither
			})
			if whole = strings.TrimSpace(whole); len([]rune(whole)) <= mostNoted {
				return whole, secret
			}
			return partOf(whole, strings.Fields(named)), secret
		}
	}
	return "", false
}

// partOf cuts these words out of a sentence that is too long, and shows that something is missing.
func partOf(whole string, named []string) string {
	at := aWord.FindAllStringIndex(whole, -1)
	for i := 0; i+len(named) <= len(at); i++ {
		same := true
		for n := 0; n < len(named) && same; n++ {
			same = strings.ToLower(whole[at[i+n][0]:at[i+n][1]]) == named[n]
		}
		if part := ""; same {
			if part = whole[at[i][0]:at[i+len(named)-1][1]]; len([]rune(part)) > mostNoted {
				return ""
			}
			if i > 0 {
				part = "… " + part
			}
			if i+len(named) < len(at) {
				part += " …"
			}
			return part
		}
	}
	return ""
}
