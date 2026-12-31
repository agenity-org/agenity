package own

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

// What is noted without the person having typed it on the page goes through these (docs/adr/0042, 4). They are rules
// and no model: the same sentence gets the same answer each time.

var secrets = []*regexp.Regexp{
	regexp.MustCompile(`-----BEGIN |\b(?:sk-|gh[opsu]_|github_pat_|glpat-|xox[abps]-|AKIA|AIza|eyJ)[A-Za-z0-9_-]{8,}`),
	regexp.MustCompile(`\p{Nd}(?:[ -]?\p{Nd}){10,}`),          // of a card, an account or a telephone
	regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){3,}`), // an IBAN
	regexp.MustCompile(`(?i)(?:account|konto|hesap|حساب)\P{Nd}{0,20}\p{Nd}{6,}`),
	regexp.MustCompile(`(?i)(?:passwor[dt]|passwort|passphrase|\bpin\b|parola|şifre|كلمة السر|كلمة المرور|الرقم السري)\S*(?:\s+\pL{2,4})?\s*[:=]?\s+\S*[\p{Nd}!@#$%^&*]\S*`),
}

var long = regexp.MustCompile(`[A-Za-z0-9+/_=-]{20,}`)

// Secret says whether a text looks as if it had a key, a password, or the number of a card or an account in it. It
// rather says it once too often: the person can write anything on the page themselves.
func Secret(text string) bool {
	return slices.ContainsFunc(secrets, func(r *regexp.Regexp) bool { return r.MatchString(text) }) ||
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
