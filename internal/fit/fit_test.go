package fit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestWhatAConnectorCannotBring(t *testing.T) {
	counts := map[Level]Count{None: {}, Light: {}, Full: {}}
	for is, e := range map[string]Entry{
		"":        {Models: []string{"small"}, Level: Light, On: "2026-12-29", Counts: counts},
		"models:": {Level: Light, On: "2026-12-29", Counts: counts},
		"level:":  {Models: []string{"small"}, Level: "much", On: "2026-12-29", Counts: counts},
		"on:":     {Models: []string{"small"}, Level: Light, On: "yesterday", Counts: counts},
		"want":    {Models: []string{"small"}, Level: Light, On: "2026-12-29"},
	} {
		if err := e.Check(); (is == "") != (err == nil) || err != nil && !strings.HasPrefix(err.Error(), is) {
			t.Errorf("%q: %v", is, err)
		}
	}
}

func TestDecide(t *testing.T) {
	c := func(found, wrong int) Count { return Count{Found: found, Of: 9, Wrong: wrong, Tried: 12} }
	for _, one := range []struct {
		none, light, full Count
		want              Level
	}{
		{c(8, 1), c(9, 1), c(9, 1), None}, // one more is chance
		{c(6, 1), c(9, 1), c(9, 0), Light},
		{c(5, 1), c(6, 1), c(9, 1), Full},
		{c(9, 6), c(9, 1), c(9, 1), Light}, // it sees faults that are none
		{Count{}, Count{}, c(1, 0), Full},
		{c(8, 1).And(c(8, 1)), c(8, 0).And(c(9, 0)), c(9, 0).And(c(9, 1)), Light}, // two rounds see more
	} {
		if got := Decide(map[Level]Count{None: one.none, Light: one.light, Full: one.full}, Usual.More); got != one.want {
			t.Errorf("%+v: %s", one, got)
		}
	}
}

func TestTheWordOfAPersonCountsMost(t *testing.T) {
	dir := t.TempDir()
	put := func(e Entry) {
		t.Helper()
		if err := Put(dir, e); err != nil {
			t.Fatal(err)
		}
	}
	brought := []Entry{{Skill: "code-review", Models: []string{"small"}, Level: None, By: ByUs}, {Models: []string{"large"}, Level: None, By: ByMaker}}
	is := func(skill, program, model string, want Level, by string) {
		t.Helper()
		table, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if e := table.With(brought).For(skill, program, model); e.Level != want || e.By != by {
			t.Errorf("%s on %s with %s: %s by %q, want %s by %q", skill, model, program, e.Level, e.By, want, by)
		}
	}
	is("code-review", "opencode", "source/small", None, ByUs)
	is("tdd", "claude-code", "large", None, ByMaker) // of all skills
	is("tdd", "opencode", "a-new-model", Full, "")   // nobody has measured it

	today := time.Now().UTC().Format(time.DateOnly)
	put(Entry{Skill: "code-review", Program: "opencode", Models: []string{"small"}, Level: Light, On: today, By: Here})
	is("code-review", "opencode", "source/small", Light, Here)
	is("code-review", "qwen-code", "small", None, ByUs) // it was measured with another program
	put(Entry{Skill: "code-review", Models: []string{"small"}, Level: Full, On: today, By: ByPerson})
	is("code-review", "opencode", "small", Full, ByPerson)
	put(Entry{Skill: "code-review", Models: []string{"small"}, By: ByPerson})
	is("code-review", "opencode", "small", Light, Here)

	for _, wrong := range []Entry{{Models: []string{"x"}, Level: Full, By: ByUs}, {Models: []string{"x"}, Level: "much", By: Here}, {Level: Full, By: Here}} {
		if Put(dir, wrong) == nil {
			t.Errorf("%+v was stored", wrong)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "skill-fit.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Error("a broken table is read as an empty one")
	}
	if Put(dir, Entry{Models: []string{"x"}, Level: Full, By: Here}) == nil {
		t.Error("a table that nobody can read was written over")
	}
}

func TestAMeasurementGetsOld(t *testing.T) {
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	for day, want := range map[string]bool{"2026-05-01": false, "2026-02-01": true, "": true} {
		if (Entry{By: Here, On: day}).Old(now, Usual.Days) != want {
			t.Errorf("measured on %q: old is not %v", day, want)
		}
	}
	if (Entry{By: ByPerson, On: "2020-01-01"}).Old(now, Usual.Days) {
		t.Error("the word of a person got old")
	}
}

// A number that a person changes moves a skill at once, from what was counted. What a person chose stays.
func TestTheNumbersMoveASkill(t *testing.T) {
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	c := func(found int) Count { return Count{Found: found, Of: 18, Tried: 24} }
	counted := Entry{Skill: "tdd", Models: []string{"m"}, Level: Light, On: "2026-05-01", By: Here, Counts: map[Level]Count{None: c(16), Light: c(18), Full: c(18)}}
	chosen := Entry{Skill: "debugging", Models: []string{"m"}, Level: Light, On: "2020-01-01", By: ByPerson}
	for _, one := range []struct {
		by                   Numbers
		tdd, debugging, none State
		level                Level
	}{
		{Usual, InUse, InUse, Tried, Light},
		{Numbers{More: 20, Days: 90}, Rests, InUse, Tried, None},
		{Numbers{More: 5, Days: 7}, Tried, InUse, Tried, Light},
	} {
		table := Table{own: []Entry{counted, chosen}}.Under(one.by)
		is := func(skill string) State { return table.State(table.For(skill, "p", "m"), now) }
		if level := table.For("tdd", "p", "m").Level; is("tdd") != one.tdd || is("debugging") != one.debugging || is("release") != one.none || level != one.level {
			t.Errorf("with %+v: tdd %s and %s, debugging %s, release %s", one.by, is("tdd"), level, is("debugging"), is("release"))
		}
	}
}

func TestTheExercises(t *testing.T) {
	for _, e := range Exercises() {
		best, all := map[string][]int{}, map[string][]int{}
		planted := 0
		for i, p := range e.Pieces {
			n := strconv.Itoa(i + 1)
			best[n], all[n] = p.Lines, []int{99}
			if len(p.Lines) > 0 {
				planted++
			}
			for _, line := range p.Lines {
				if line < 1 || line > strings.Count(p.Code, "\n")+1 {
					t.Errorf("%s, %s: there is no line %d", e.Skill, p.What, line)
				}
			}
			if !strings.Contains(e.Text(), p.What) || p.Said != "" && !strings.Contains(e.Text(), p.Said) {
				t.Errorf("%s: a piece is not in the text: %s", e.Skill, p.What)
			}
		}
		if e.Asks != "" && !strings.HasPrefix(e.Text(), e.Asks+"\n") {
			t.Errorf("%s: the text does not begin with what is asked", e.Skill)
		}
		if len(e.Pieces) != 12 || planted != 9 {
			t.Errorf("%s has %d pieces, %d with a fault", e.Skill, len(e.Pieces), planted)
		}
		for _, c := range []struct {
			says map[string][]int
			want Count
		}{{best, Count{Found: 9, Of: 9, Tried: 12}}, {all, Count{Of: 9, Wrong: 12, Tried: 12}}} {
			b, _ := json.Marshal(c.says)
			if got, err := e.Grade(b); err != nil || got != c.want {
				t.Errorf("%s: %+v, %v, want %+v", e.Skill, got, err, c.want)
			}
		}
		for _, wrong := range []string{"", "[]", "{}", `{"1": "4"}`} {
			if _, err := e.Grade([]byte(wrong)); err == nil {
				t.Errorf("%s: %q counts as an answer", e.Skill, wrong)
			}
		}
	}
}
