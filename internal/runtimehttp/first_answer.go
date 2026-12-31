package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Somebody who asks an agent in the middle of a step would wait until that is over. So they get a first
// answer within seconds (docs/adr/0031): from Agenity itself, out of what the daemon knows and out of
// nothing else, or in the words of the daemon where Agenity has no model or takes too long. The answer of
// the agent comes under the same question later.

// firstWithin is how long Agenity itself has for it. Only tests change it.
var firstWithin = 10 * time.Second

// itsState is what the daemon knows about an agent that works.
type itsState struct {
	Agent   string   `json:"agent"`
	Project string   `json:"project,omitempty"`
	Ticket  string   `json:"works_on_ticket,omitempty"`
	Said    string   `json:"has_said_last,omitempty"`
	When    string   `json:"said_that,omitempty"`
	Began   string   `json:"this_step_began,omitempty"`
	Takes   string   `json:"its_steps_take,omitempty"`
	Tickets []string `json:"tickets,omitempty"`
	Reports []string `json:"told_the_person_before,omitempty"`
}

// answersFirst gives the first answer to a question of the person that the agent cannot read now.
func (s *Server) answersFirst(ctx context.Context, agent, message, question string) {
	is := s.stateOf(ctx, agent)
	plain := is.inWords()
	words := make(chan string, 1)
	facts, _ := json.Marshal(is)
	by := ""
	if s.rt.AsksItselfFirst(s.who(ctx), agent, question, string(facts), firstWithin, func(said string) {
		select {
		case words <- said:
		default: // it says more than once what it has to say
		}
	}) {
		select {
		case said := <-words:
			if onlyKnown(said, string(facts)+" "+question) {
				by, plain = runtime.Itself, said
			}
		case <-time.After(firstWithin):
		case <-ctx.Done():
		}
	}
	if s.answeredSince(ctx, agent, message) { // the agent was faster
		return
	}
	s.rt.ForYou().AnsweredFirst(message, foryou.First{Text: plain, By: by, At: time.Now().UTC()})
	if s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
}

// isBusy is whether an agent is in the middle of a step: its screen moves, or its program has said so. It
// is asked before the agent gets the message, for that one begins a step too.
func (s *Server) isBusy(agent string) bool {
	return agent != runtime.Itself && (s.inAStep()[agent] || !s.rt.PaceOf(agent).Since.IsZero() && s.rt.WhyNot(agent) == nil && !s.rt.IsStopped(agent)) && !s.doing(time.Now())(agent).rests()
}

// answeredSince is whether the agent has told the person something after this message.
func (s *Server) answeredSince(ctx context.Context, agent, message string) bool {
	is, known := s.chatPartner(ctx, agent)
	if !known {
		return true
	}
	rows := s.chatRows(ctx, agent, is.Team)
	at := slices.IndexFunc(rows, func(m chatRow) bool { return m.ID == message })
	return at >= 0 && slices.ContainsFunc(rows[at+1:], func(m chatRow) bool { return !m.ByPerson && !ofTheProgram(m) })
}

// stateOf is all that the daemon knows of what an agent does now. It asks no model and not the agent.
func (s *Server) stateOf(ctx context.Context, agent string) itsState {
	standing, _ := s.rt.Standing(agent)
	p := s.aProject(ctx, standing.Team, []anAgent{{agent, standing}}, map[string]bool{agent: true}, func(string) alone { return alone{} }, s.readSent(ctx), nil)
	is := itsState{Agent: agent, Project: standing.Team}
	if p.lead == agent {
		is.Agent = agent + ", the lead"
	}
	if len(p.work) > 0 {
		now := p.work[0]
		if now.Ticket != nil {
			is.Ticket = fmt.Sprintf("#%d %s", now.Ticket.Number, short(now.Ticket.Title, 120))
		}
		if now.Step != "" {
			is.Said, is.When = now.Step, ago(now.At)
		}
	}
	pace := s.rt.PaceOf(agent)
	if !pace.Since.IsZero() {
		is.Began = ago(pace.Since)
	}
	if pace.Takes > 0 {
		is.Takes = fmt.Sprintf("about %s, measured at its last %d", aboutLong(pace.Takes), pace.Of)
	}
	clock := s.rt.PersonsClock(s.who(ctx)).Location()
	for _, i := range p.issues {
		state := "waits"
		switch {
		case i.Dropped:
			state = "given up"
		case i.Ended != nil:
			state = "done since " + i.Ended.In(clock).Format("2 January 2006, 15:04")
		case i.Column == "parked":
			state = "parked"
		case i.Column != "backlog":
			state = "in work"
		}
		if is.Tickets = append(is.Tickets, fmt.Sprintf("#%d %s: %s", i.Number, short(i.Title, 90), state)); len(is.Tickets) == 40 {
			break
		}
	}
	told := slices.DeleteFunc(s.chatRows(ctx, agent, standing.Team), func(m chatRow) bool { return m.ByPerson || ofTheProgram(m) })
	for _, m := range told[max(len(told)-3, 0):] {
		is.Reports = append(is.Reports, ago(m.At)+": "+short(strings.Join(strings.Fields(m.Body), " "), 400))
	}
	return is
}

// inWords is the first answer of the daemon itself.
func (is itsState) inWords() string {
	name, lead, _ := strings.Cut(is.Agent, ",")
	if lead != "" {
		name = "Your Tech Lead"
	}
	says := name + " is in the middle of a step"
	if is.Ticket != "" {
		says = name + " works on ticket " + is.Ticket
	}
	says += " and answers when this step is over."
	if is.Takes != "" {
		about, _, _ := strings.Cut(is.Takes, ",")
		says += " Its steps take " + about
		if is.Began != "" {
			says += ", and this one began " + is.Began
		}
		says += "."
	}
	return says
}

func aboutLong(d time.Duration) string {
	switch {
	case d < 50*time.Second:
		return fmt.Sprint(max(int(d.Seconds()+5)/10*10, 10), " seconds")
	case d < 90*time.Second:
		return "1 minute"
	case d < 90*time.Minute:
		return fmt.Sprint(int(d.Minutes()+0.5), " minutes")
	}
	return fmt.Sprint(int(d.Hours()+0.5), " hours")
}

var (
	// numbersAndWords are a time of the day, a number in the digits of any writing, and a word.
	numbersAndWords = regexp.MustCompile(`\p{Nd}{1,2}:\p{Nd}{2}|\p{Nd}+|\p{L}+`)
	// timeWords are the words that make a time of a number, in the languages that people write here.
	timeWords = regexp.MustCompile(`^(min|mins|minut\p{L}*|h|hrs?|hours?|seconds?|days?|weeks?|months?` +
		`|stunden?|sekunden?|tage?n?|wochen?|monate?n?|heures?|secondes?|jours?|semaines?|mois|horas?|segundos?|días?|semanas?|mes|meses` +
		`|dakika\p{L}*|saat\p{L}*|saniye\p{L}*|gün|günde|güne|günden|hafta\p{L}*` +
		`|دقيقة|دقائق|ساعة|ساعات|ثانية|ثوان|ثواني|يوم|يوما|أيام|أسبوع|أسابيع)$`)
	// inLetters are the numbers that models write as words where they estimate.
	inLetters = map[string]string{"two": "2", "three": "3", "four": "4", "five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9", "ten": "10", "fifteen": "15",
		"twenty": "20", "thirty": "30", "forty": "40", "fifty": "50", "sixty": "60", "half": "½", "quarter": "¼", "couple": "couple", "few": "few", "soon": "soon", "shortly": "shortly", "tomorrow": "tomorrow"}
)

// onlyKnown refuses an answer with a number or a time in it that nobody has measured. A model likes to
// say "in ten minutes", and a person believes it. That something is done since 10:29, or has the number 10,
// says nothing about ten minutes: so what lasts is known only where that has been measured.
func onlyKnown(answer, facts string) bool {
	answer = strings.TrimSpace(answer)
	if strings.Trim(answer, "-–. ") == "" || len([]rune(answer)) > 700 {
		return false
	}
	known := map[string]bool{}
	for _, n := range numbersIn(facts) {
		known[n] = true
	}
	return !slices.ContainsFunc(numbersIn(answer), func(n string) bool { return !known[n] })
}

// numbersIn are the numbers of a text and its times of the day. One that says how long something lasts is
// there once more as that.
func numbersIn(text string) (all []string) {
	before, one := "", false // the number before a word, or its "a"
	for _, w := range numbersAndWords.FindAllString(strings.ToLower(text), -1) {
		hour, minute, ofTheDay := strings.Cut(w, ":")
		number := inLetters[w]
		if unicode.Is(unicode.Nd, []rune(w)[0]) {
			number = plainNumber(hour)
		}
		switch {
		case ofTheDay:
			all, number = append(all, number+":"+plainNumber(minute)), ""
		case number != "":
			all = append(all, number)
		case before != "" && timeWords.MatchString(w):
			all = append(all, before+" long")
		case one && (w == "minute" || w == "hour" || w == "day" || w == "week"): // "a second" is said of a second step too
			all = append(all, "1 long")
		}
		before, one = number, w == "a" || w == "an"
	}
	return all
}

// plainNumber is a number in the digits of any writing, without its first zeros.
func plainNumber(digits string) string {
	var b strings.Builder
	for _, c := range digits {
		zero := c
		for unicode.Is(unicode.Nd, zero-1) && c-zero < 9 {
			zero--
		}
		b.WriteString(strconv.Itoa(int(c - zero)))
	}
	return cmp.Or(strings.TrimLeft(b.String(), "0"), "0")
}
