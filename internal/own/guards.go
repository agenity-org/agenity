package own

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/credential"
)

// What is noted without the person having typed it on the page goes through these (docs/adr/0042, 4). They are rules
// and no model: the same sentence gets the same answer each time.

// ErrSecret is for words that give a password, a key or the number of a card away. They are never noted and never
// kept, whoever writes them.
var ErrSecret = errors.New("this looks like a password, a key or the number of a card")

var secrets = []*regexp.Regexp{
	regexp.MustCompile(`-----BEGIN `),
	regexp.MustCompile(`\p{Nd}(?:[ -]?\p{Nd}){10,}`),           // of a card, an account or a telephone
	regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){3,}`), // an IBAN
	regexp.MustCompile(`(?i)(?:account|konto|hesap|حساب)\P{Nd}{0,20}\p{Nd}{6,}`),
}

var long = regexp.MustCompile(`[A-Za-z0-9+/_=-]{20,}`)

// Secret says whether an agent may not note this: it gives a secret away, or it has something in it that looks like a key or
// the number of an account or a telephone. It rather says so once too often: a number of theirs the person can write on
// the page themselves.
func Secret(text string) bool {
	return credential.Said(text) || slices.ContainsFunc(secrets, func(r *regexp.Regexp) bool { return r.MatchString(text) }) ||
		slices.ContainsFunc(long.FindAllString(text, -1), func(w string) bool {
			return strings.ContainsAny(w, "0123456789") && strings.ContainsFunc(w, func(r rune) bool { return r >= 'A' && r <= 'z' && r != '_' })
		})
}

// all says in some languages that something holds in every project. A sentence in another one holds in the project in
// which it was said, and the person widens it with one tap.
var all = regexp.MustCompile(`\b(?:in|for|on|across) (?:all|every|each|any)(?: (?:of )?(?:my|our|the))?(?: other)? projects?\b|\beverywhere\b|\ball my projects\b|\bwhatever the project\b` +
	`|\b(?:allen|jedem|alle) (?:meinen? )?projekten?\b|(?:^| )überall\b` +
	`|\b(?:her|tüm|bütün) proje(?:de|lerde|lerimde|lerim|ler)?\b|\bher yerde\b` +
	`|(?:كل|جميع) (?:ال)?(?:مشاريعي|مشاريع|مشروع)`)

// Everywhere says whether the words themselves say that they hold in every project.
func Everywhere(text string) bool { return all.MatchString(words(text)) }

// span is a time in which the person spoke off the record. The zero End is now.
type span struct {
	Begin time.Time `json:"begin"`
	End   time.Time `json:"end,omitzero"`
	Here  time.Time `json:"here,omitzero"` // as in Thing
}

const offFile = "off"

func (v *vault) isOff() bool { return len(v.off) > 0 && v.off[len(v.off)-1].End.IsZero() }

func (v *vault) writeOff() error {
	text, err := json.Marshal(v.off)
	return errors.Join(err, v.write(offFile, text))
}

// OffRecord ends that agents note what the person says, or lets them again. What was said in between stays off the
// record also later.
func (o *Own) OffRecord(person string, off bool) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.of(person)
	if v == nil && err == nil && off {
		v, err = o.made(person)
	}
	if err != nil || v == nil || v.isOff() == off {
		return err
	}
	was, now := slices.Clone(v.off), time.Now().UTC()
	if off {
		v.off = append(v.off, span{Begin: now})
	} else {
		v.off[len(v.off)-1].End = now
	}
	if err := v.writeOff(); err != nil {
		v.off = was
		return err
	}
	return nil
}

// refusal is a message of the person of which something was not noted, because it looks like a secret. The page says so
// under it.
type refusal struct {
	Message string    `json:"message"`
	At      time.Time `json:"at"`
	Here    time.Time `json:"here,omitzero"` // as in Thing
}

const (
	notFile   = "refused"
	mostNamed = 500 // messages
)

func (v *vault) writeNot() error {
	text, err := json.Marshal(v.not)
	return errors.Join(err, v.write(notFile, text))
}

func (v *vault) refuses(message string, at time.Time) error {
	if message == "" || slices.ContainsFunc(v.not, func(r refusal) bool { return r.Message == message }) {
		return nil
	}
	v.not = append(v.not, refusal{Message: message, At: at})
	v.not = v.not[max(0, len(v.not)-mostNamed):]
	return v.writeNot()
}

// Refuses remembers that something of this message was not noted, and not what.
func (o *Own) Refuses(person, message string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.made(person)
	if err != nil {
		return err
	}
	return v.refuses(message, time.Now().UTC())
}

// Refused are these messages.
func (o *Own) Refused(person string) (map[string]bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.of(person)
	if v == nil {
		return nil, err
	}
	all := make(map[string]bool, len(v.not))
	for _, r := range v.not {
		all[r.Message] = true
	}
	return all, nil
}

// Cleans takes the sentences away that are noted and give a secret away: a version before has noted them, or the rules
// see more now. ids are all under which something can lie, as in Settles. A closed place is left for the next start.
func (o *Own) Cleans(ids []string) (gone int, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, id := range ids {
		v, no := o.of(id)
		if v == nil {
			err = errors.Join(err, no)
			continue
		}
		for _, t := range v.all() {
			if t.Kind != Said || !credential.Said(t.Text) {
				continue
			}
			if no := errors.Join(v.removes(t), o.find.removes(v, t), v.refuses(t.Message, time.Now().UTC())); no != nil {
				err = errors.Join(err, no)
				continue
			}
			delete(v.things, t.ID)
			o.changes.Add(1)
			gone++
		}
	}
	return gone, err
}

// Off says whether what the person said at this time is off the record.
func (o *Own) Off(person string, at time.Time) (bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.of(person)
	if v == nil {
		return false, err
	}
	return slices.ContainsFunc(v.off, func(s span) bool { return !at.Before(s.Begin) && (s.End.IsZero() || !at.After(s.End)) }), nil
}
