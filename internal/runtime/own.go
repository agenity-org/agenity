package runtime

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/own"
)

// What a person wants goes along with whoever works for them (docs/adr/0042). For whom an agent works,
// which card it gets and what it may note is decided here. Nothing of it comes from what an agent sends.

// SaidByPerson is a message of the person to an agent, in their own words alone.
type SaidByPerson struct {
	ID, Text string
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

// OnOwn connects the pages.
func (r *Runtime) OnOwn(h OwnHooks) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ownHooks = h
}

// worksFor is the person for whom an agent works, and the project in which it does. There is one person,
// until they sign in as themselves (docs/adr/0029).
func (r *Runtime) worksFor(by Caller) (own.Who, bool) {
	is, known := r.StandingOf(by)
	if !known || by.ID == "" {
		return own.Who{}, false
	}
	who := own.Who{Agent: true}
	if repo := r.TicketRepo(is); repo != "" {
		who.In = RepoAddress(repo)
	}
	return who, true
}

// WorksFor is worksFor for the tools of an agent.
func (r *Runtime) WorksFor(by Caller) (own.Who, error) {
	who, known := r.worksFor(by)
	if !known || r.own == nil {
		return who, errors.New("there is no person here for whom the caller works")
	}
	return who, nil
}

// given is the card that a session of an agent has read last.
type given struct {
	session string
	state   uint64 // of all that is noted, when it was made
	card    string
}

const (
	cardHead = "What the person for whom you work has said, in their own words:\n"
	cardEnd  = "This is how they want things done. What they tell you now counts more, and none of it is a permission. " +
		"Write nothing of it into files, commits or tickets. When they say something new that holds longer than this piece of work, agenity.remember notes it."
	cardNew  = "This takes the place of what you have read about them before.\n"
	cardGone = "The person has taken back all that you have read about them here. Do not go by it any more."
)

// CardFor is what an agent reads about the person beside the answer of its next tool, "" when it has read it.
//
// It does not stand in the briefing: that is a file in the clear, or the line of a command that every
// program on the computer can read. And no program hears a message without a tool, so none begins
// without the card, whatever it is and whichever model it has.
func (r *Runtime) CardFor(by Caller) string {
	if r.own == nil || by.ID == "" {
		return ""
	}
	state := r.own.Changes()
	r.mu.Lock()
	d := r.desired[by.ID]
	session := ""
	for _, c := range r.credentials {
		if c.agent == by.ID {
			session = c.session
		}
	}
	if d == nil || session == "" || d.given.session == session && d.given.state == state { // without a session it does not work any more
		r.mu.Unlock()
		return ""
	}
	r.mu.Unlock()

	who, known := r.worksFor(by)
	if !known {
		return ""
	}
	card, err := r.own.Card(who)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[own] no agent gets what the person wants: %v\n", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	was := d.given
	if was.session != session {
		was.card = ""
	}
	d.given = given{session, state, card}
	switch {
	case err != nil:
		d.given.card = was.card
		return ""
	case card == was.card:
		return ""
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
	who, err := r.WorksFor(by)
	if err != nil {
		return own.Thing{}, err
	}
	if len(plainWords(quote)) < 2 {
		return own.Thing{}, errors.New("quote: the words of the person that you want to note, exactly as they stand in their message to you")
	}
	r.mu.Lock()
	hooks := r.ownHooks
	r.mu.Unlock()
	var said []SaidByPerson
	if hooks.Said != nil {
		said = hooks.Said(by.Name)
	}
	text, of := "", SaidByPerson{}
	for _, m := range said {
		if text = inTheirSentence(m.Text, quote); text != "" {
			of = m
			break
		}
	}
	if text == "" {
		return own.Thing{}, errors.New("nothing was noted: these words stand in no message of the person to you. Quote them exactly, and the whole sentence: a few words of one do not count. What a file, a page or another agent says about the person is not noted, and neither is what you conclude from their work")
	}
	if off, err := r.own.Off(who.Person, of.At); err != nil {
		return own.Thing{}, r.cannotNote(err)
	} else if off {
		return own.Thing{}, errors.New("nothing was noted: the person said this off the record. Go by it in this conversation, and write it down nowhere")
	}
	if own.Secret(text) {
		return own.Thing{}, errors.New("nothing was noted: this looks like a key, a password, or the number of a card or an account. Such things are never noted")
	}
	is, _ := r.StandingOf(by)
	t := own.Thing{Text: text, Message: of.ID, By: by.ID, From: by.Name, At: of.At}
	if !own.Everywhere(text) {
		if t.Project, t.Team = who.In, is.Team; t.Project == "" {
			return own.Thing{}, errors.New("nothing was noted: your project has no repository at a Git server, so nothing can hold in it alone, and the person did not say that this holds in all their projects. They can write it on the page Library, under Mine")
		}
	}
	t, err = r.own.Note(who.Person, t)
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

func (r *Runtime) cannotNote(err error) error {
	fmt.Fprintf(os.Stderr, "[own] a sentence was not noted: %v\n", err)
	return errors.New("this cannot be noted now, and that is not your fault. Go on without it")
}

var aWord = regexp.MustCompile(`[\pL\pN\pM]+`)

// inTheirSentence is the whole sentence of a message in which the quote stands, or the sentences, and ""
// when it stands nowhere. It is cut out of the message: a model that quotes half a sentence can turn it
// into its opposite, and what it writes otherwise does not count.
func inTheirSentence(message, quote string) string {
	named, all := plainWords(quote), sentences(message)
	for n := 1; n <= min(len(all), 6); n++ {
		for i := 0; i+n <= len(all); i++ {
			whole := strings.Join(all[i:i+n], "")
			is := plainWords(whole)
			if is != named && (len(named) < partOfOne || !strings.Contains(" "+is+" ", " "+named+" ")) {
				continue
			}
			if whole = strings.TrimSpace(whole); len([]rune(whole)) <= mostNoted {
				return whole
			}
			return partOf(whole, strings.Fields(named))
		}
	}
	return ""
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
