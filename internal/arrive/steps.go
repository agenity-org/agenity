package arrive

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/credential"
)

// Numbered steps are one task (docs/adr/0056, 17). Whoever writes "1. the table of prices, 2. the till shows them" below a heading has one piece of work
// in mind. A ticket for each step takes them apart, and nobody finds the ticket again that is there for the whole.

// found is a thing in a part, with its lines counted from the first one of the file.
type found struct {
	from, to int
	kind     Kind
	unsure   bool
	text     string
}

var (
	step = regexp.MustCompile(`^(\s*)(\d{1,3})[.)]\s+\S`)
	// how are headings that only say that steps come. What they lead to stands above.
	how = regexp.MustCompile(`^(?:the |der |die )?(?:steps?|plan|procedure|approach|order(?: of work)?|phases|stages|how|schritte|vorgehen|ablauf|reihenfolge|adımlar|étapes|pasos|الخطوات|خطوات|الخطة|خطة)$`)
	// ofLists are the words of headings below which several tasks stand, and no steps of one.
	ofLists = regexp.MustCompile(`^(?:open|offene?[ns]?|to|do|todos?|tasks?|aufgaben?|next|nächste[ns]?|als|up|steps?|schritte?|still|noch|zu|tun|erledigen|left|remaining|lists?|liste|backlog|pending|now|jetzt|later|später|soon|what|was|is|ist|comes?|kommt|first|zuerst|then|dann|notes?|notizen?|ideas?|ideen|work|arbeit|the|die|der|das|these|those|are|sind|all|alle|following|folgende[nr]?|here|hier|there|we|wir|have|haben|needs?|must|should|more|other|weitere[ns]?|andere[ns]?|things?|points?|punkte?|items?|issues?|tickets?|bugs?|fix(?:es)?|chores?|today|heute|tomorrow|morgen|yesterday|this|week|day|for|für|my|our|me|and|und|or|in|on|at|as|of|from|since|am|vom|stand|sheet|handover|übergabe|progress|waiting|waits|blocked|priority|priorities|high|low|medium|small|big|jan\pL*|feb\pL*|mar\pL*|mär\pL*|apr\pL*|may|mai|june?|juni|july?|juli|aug\pL*|sep\pL*|o[ck]t\pL*|nov\pL*|de[cz]\pL*|açık|işler|iş|yapılacak\pL*|sonraki|sıradaki|adım\pL*|görev\pL*|bekleyen\pL*|kalan\pL*|notlar|tâches|à|faire|ouvertes|prochaines|suivantes|étapes|tareas|pendientes|abiertas|próximos|siguientes?|pasos|por|hacer|notas|المهام|مهام|المفتوحة|مفتوحة|التالي|التالية|الخطوات|خطوات|القادمة|ملاحظات|قائمة|\d+)$`)
)

// steps is a numbered list. Its lines are counted from 0 in the part.
type steps struct {
	from, to int
	items    []int // the first line of each
	called   string
}

// stepsIn are the numbered lists of a part that has something for a name: the line that leads to the steps, or the heading above them.
func stepsIn(p part) (all []steps) {
	for i := 0; i < len(p.lines); i++ {
		m := step.FindStringSubmatch(p.lines[i])
		if m == nil {
			continue
		}
		one, deep := steps{from: i, to: i, items: []int{i}}, len(m[1])
		last, _ := strconv.Atoi(m[2])
		held := 0 // steps that could give a secret away stand there as lines without a number
		for j := i + 1; j < len(p.lines); j++ {
			line := p.lines[j]
			if strings.TrimSpace(line) == "" {
				continue
			}
			if m := step.FindStringSubmatch(line); m != nil && len(m[1]) == deep {
				n, _ := strconv.Atoi(m[2])
				if n < last || n > last+1+held {
					break
				}
				one.items, last, held = append(one.items, j), n, 0
			} else if strings.TrimSpace(line) == credential.LeftOut {
				held++
			} else if deepOf(line) <= deep && (one.to < j-1 || isPoint(line)) {
				break // neither below a step nor the rest of its sentence
			}
			one.to = j
		}
		if one.name(p); len(one.items) > 1 && one.called != "" {
			all = append(all, one)
		}
		i = one.to
	}
	return all
}

func deepOf(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }
func isPoint(line string) bool {
	return bullet.FindString(line) != line[:deepOf(line)] || headline.MatchString(line)
}

// name says what they are steps of.
func (s *steps) name(p part) {
	above := s.from - 1
	for above >= 0 && strings.TrimSpace(p.lines[above]) == "" {
		above--
	}
	if above >= 0 && !headline.MatchString(p.lines[above]) {
		line := p.lines[above]
		if leads := strings.HasSuffix(strings.TrimRight(line, " \t\r*_"), ":"); leads || isPoint(line) && deepOf(line) < deepOf(p.lines[s.from]) {
			if says := strings.TrimRight(cut([]string{line}), ":*_ "); says != "" && !isList(says) && !how.MatchString(strings.ToLower(says)) {
				s.called, s.from = says, above
				return
			}
		}
	}
	heads := strings.Split(p.under, " › ")
	behind := ""
	for i, head := range slices.Backward(heads) {
		plain := strings.Trim(strings.ToLower(head), " :*_`")
		switch {
		case head == "":
		case how.MatchString(plain):
			behind = ": " + head
		case !isList(head):
			s.called = head + behind
			return
		case !slices.ContainsFunc(heads[:i], named.MatchString): // "Next steps" of a ticket are steps of it, however they are called
			return
		}
	}
}

// isList says whether a heading only says that tasks stand below it: "Open tasks", "Next steps".
func isList(head string) bool {
	return !named.MatchString(head) && !slices.ContainsFunc(wordsOf(head), func(w string) bool { return !ofLists.MatchString(w) })
}

// foundIn are the things of a part: what the model has marked, with the steps of one list as one.
func foundIn(p part, f File, marks []Mark) (all []found) {
	marks = slices.DeleteFunc(slices.Clone(marks), func(m Mark) bool { return m.From < 1 || m.To > len(p.lines) || m.To < m.From })
	of := func(m Mark) found {
		lines := p.lines[m.From-1 : m.To]
		text := cut(lines)
		return found{p.from + m.From - 1, p.from + m.To - 1, settled(m.Kind, f, lines, text), m.Unsure, text}
	}
	inList := make([]bool, len(marks))
	for _, s := range stepsIn(p) {
		if one, some := s.joined(p, f, marks); len(some) > 0 {
			for _, i := range some {
				inList[i] = true
			}
			all = append(all, one)
		}
	}
	for i, m := range marks {
		if one := of(m); !inList[i] && one.text != "" {
			all = append(all, one)
		}
	}
	slices.SortStableFunc(all, func(x, y found) int { return x.from - y.from })
	return all
}

// joined is one thing out of the steps, and which of the marks are in it: none when the model does not call them tasks. What it calls something else, a
// decision among them, stays a thing of its own.
func (s steps) joined(p part, f File, marks []Mark) (one found, some []int) {
	kinds := make([]Kind, len(s.items)) // of the steps, "" for one that is something else
	one = found{from: p.from + s.from, to: p.from + s.to, unsure: true}
	other := 0
	for n, from := range s.items {
		to := s.to
		if n+1 < len(s.items) {
			to = s.items[n+1] - 1
		}
		kinds[n] = Task // nobody has said what it is, and it stands among them
		for i, m := range marks {
			if m.From-1 > to || m.To-1 < from {
				continue
			}
			lines := p.lines[from : to+1]
			switch kind := settled(m.Kind, f, lines, cut(lines)); {
			case isTask(kind) || kind == Done:
				kinds[n], one.unsure = kind, one.unsure && m.Unsure
				if !slices.Contains(some, i) {
					some = append(some, i)
				}
			case m.From-1 <= from: // the step itself, and not what stands below it
				kinds[n] = ""
				other++
			}
		}
	}
	if len(some) == 0 || other*2 > len(s.items) || len(s.items)-other < 2 {
		return found{}, nil
	}
	for i, m := range marks { // the line that leads to them
		if m.From-1 == s.from && m.To-1 < s.items[0] && (isTask(m.Kind) || m.Kind == Done) {
			some = append(some, i)
		}
	}
	text := []string{s.called}
	for n, from := range s.items {
		if kinds[n] == "" {
			continue
		}
		to := s.to
		if n+1 < len(s.items) {
			to = s.items[n+1] - 1
		}
		m := step.FindStringSubmatch(p.lines[from])
		says := cut(p.lines[from : to+1])
		switch {
		case says == "":
			continue // it is held back
		case ticked.MatchString(p.lines[from]):
			says = "[x] " + says
		case unticked.MatchString(p.lines[from]):
			says = "[ ] " + says
		}
		text = append(text, m[2]+". "+says)
	}
	has := func(k Kind) bool { return slices.Contains(kinds, k) }
	switch one.text = strings.Join(text, "\n"); {
	case GivesOrders(one.text):
		one.kind = Order
	case has(Next):
		one.kind = Next
	case has(Task):
		one.kind = Task
	case has(Waits):
		one.kind = Waits
	default:
		one.kind = Done
	}
	return one, some
}
