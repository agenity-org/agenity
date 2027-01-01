package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/fit"
	"github.com/agenity-org/agenity/internal/rules"
)

// examHouse is planHouse with a program that answers each exercise with a file of the test:
// <length of the pieces>-<version>.json.
func examHouse(t *testing.T) (r *Runtime, answers string) {
	t.Helper()
	answers = t.TempDir()
	program := filepath.Join(answers, "coder")
	script := "#!/bin/sh\nwhile read -r line; do\n  [ -f pieces.md ] && cp '" + answers + "/'$(wc -c < pieces.md | tr -d ' ')-$(basename \"$PWD\").json answer.json\ndone\n"
	if err := os.WriteFile(program, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	r = houseWith(t, program)
	r.trials.wait, r.trials.look = 20*time.Second, 20*time.Millisecond
	return r, answers
}

// finds writes the answer of an agent that finds the first so many faults.
func finds(t *testing.T, dir string, e fit.Exercise, level fit.Level, most int) {
	t.Helper()
	says := map[string][]int{}
	for i, p := range e.Pieces {
		says[strconv.Itoa(i+1)] = []int{}
		if len(p.Lines) > 0 && most > 0 {
			says[strconv.Itoa(i+1)], most = p.Lines[:1], most-1
		}
	}
	b, _ := json.Marshal(says)
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d-%s.json", len(e.Text()), level)), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func measured(t *testing.T, r *Runtime) SkillFit {
	t.Helper()
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if f := r.SkillFit(); f.Trial == nil || f.Trial.Failed != "" {
			return f
		}
	}
	t.Fatal("the measurement does not end")
	return SkillFit{}
}

// A model that nobody knows gets the whole text. After a measurement it gets as much as it
// needs, each skill for itself, and nothing of the measurement is left.
func TestAModelIsMeasured(t *testing.T) {
	r, dir := examHouse(t)
	if _, _, err := r.Spawn(SpawnSpec{Name: "one", AgentSlug: "coder", Cwd: t.TempDir(), ByPerson: true, Carries: []string{"code-reviewer"}, StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("one") })
	level := func(f SkillFit, skill string) fit.Entry {
		if len(f.Models) != 1 || f.Models[0].Model != "house/small" || f.Models[0].Program != "coder" {
			t.Fatalf("the models are %+v", f.Models)
		}
		return f.Models[0].Fits[skill]
	}
	if e := level(r.SkillFit(), "code-review"); e.Level != fit.Full || e.Known() {
		t.Errorf("a model that nobody knows gets %+v", e)
	}
	want := map[string]fit.Level{"code-review": fit.Light, "security-review": fit.None, "debugging": fit.Full}
	for _, e := range fit.Exercises() {
		if want[e.Skill] == "" {
			want[e.Skill] = fit.None
		}
		found := map[fit.Level]map[fit.Level]int{
			fit.None: {fit.None: 9, fit.Light: 9, fit.Full: 9}, fit.Light: {fit.None: 8, fit.Light: 9, fit.Full: 9}, fit.Full: {fit.None: 2, fit.Light: 8, fit.Full: 9}, // in each round: one fault less in both is a difference
		}[want[e.Skill]]
		for _, l := range fit.Levels {
			finds(t, dir, e, l, found[l])
		}
	}
	if err := r.MeasureSkills("coder", "small", false, ""); err != nil {
		t.Fatal(err)
	}
	var says ErrTrial
	if err := r.MeasureSkills("coder", "small", true, ""); !errors.As(err, &says) || !strings.Contains(err.Error(), "One after the other") {
		t.Errorf("a second one at the same time: %v", err)
	}
	f := measured(t, r)
	if f.Trial != nil {
		t.Fatal(f.Trial.Failed)
	}
	for skill, l := range want {
		if e := level(f, skill); e.Level != l || e.By != fit.Here || len(e.Counts) != 3 || e.Counts[fit.Full].Tried != 24 || e.Old(time.Now(), fit.Usual.Days) {
			t.Errorf("%s: %+v, want %s", skill, e, l)
		}
	}
	// A person wants a text only where it helps much more: what was counted stays, and one that helped a little rests from now on.
	book, err := rules.Open(t.Context(), noRows{})
	if err != nil {
		t.Fatal(err)
	}
	r.KeepRules(book)
	if is := r.SkillFit().Models[0].States; is["code-review"] != fit.InUse || is["debugging"] != fit.InUse || is["security-review"] != fit.Rests {
		t.Errorf("the states are %v", is)
	}
	if err := book.ChangeLife(t.Context(), "p-ada", "more", 20); err != nil {
		t.Fatal(err)
	}
	if f = r.SkillFit(); f.Models[0].States["code-review"] != fit.Rests || level(f, "code-review").Level != fit.None || f.Models[0].States["debugging"] != fit.InUse {
		t.Errorf("with another number the states are %v", f.Models[0].States)
	}
	for name := range r.Carried() {
		if strings.HasPrefix(name, "check-") {
			t.Errorf("%s is still there", name)
		}
	}
	if _, info := r.Get("check-debugging-full"); info != nil && !info.Exited {
		t.Error("an agent of the measurement still runs")
	}
	if left, _ := filepath.Glob(filepath.Join(r.stateDir, "workspaces", trialFolder+"*")); len(left) > 0 {
		t.Errorf("left over: %v", left)
	}
	if err := r.MeasureSkills("coder", "small", false, ""); !errors.As(err, &says) {
		t.Errorf("what is known is measured again: %v", err)
	}
	if err := r.MeasureSkills("coder", "big", true, ""); !errors.As(err, &says) {
		t.Errorf("a model that nobody uses is measured: %v", err)
	}
}

func TestAMeasurementWithoutAnAnswerChangesNothing(t *testing.T) {
	r, dir := examHouse(t)
	r.trials.wait = time.Second
	if _, _, err := r.Spawn(SpawnSpec{Name: "one", AgentSlug: "coder", Cwd: t.TempDir(), ByPerson: true, StatSheet: AgentStatSheet{ModelTier: "house/small"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("one") })
	finds(t, dir, fit.Exercises()[0], fit.None, 9) // the other two say nothing
	if err := r.MeasureSkills("coder", "small", true, ""); err != nil {
		t.Fatal(err)
	}
	f := measured(t, r)
	if f.Trial == nil || !strings.Contains(f.Trial.Failed, "small gave no answer") {
		t.Errorf("it says %+v", f.Trial)
	}
	if e := f.Models[0].Fits["code-review"]; e.Known() {
		t.Errorf("half a measurement counts: %+v", e)
	}
}

// By itself Agenity measures one skill at a time, and only those that somebody works with.
func TestByItselfItMeasuresWhatIsUsed(t *testing.T) {
	r, dir := examHouse(t)
	if _, _, err := r.Spawn(SpawnSpec{Name: "one", AgentSlug: "coder", Cwd: t.TempDir(), ByPerson: true, Skills: []string{"debugging", "tdd"}, StatSheet: AgentStatSheet{ModelTier: "house/tiny"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("one") })
	for _, e := range fit.Exercises() {
		for _, l := range fit.Levels {
			finds(t, dir, e, l, 9)
		}
	}
	known := func() (all []string) {
		f := measured(t, r)
		if f.Trial != nil {
			t.Fatal(f.Trial.Failed)
		}
		for skill, e := range f.Models[0].Fits {
			if e.Known() {
				all = append(all, skill)
			}
		}
		slices.Sort(all)
		return all
	}
	for i, want := range [][]string{{"debugging"}, {"debugging", "tdd"}, {"debugging", "tdd"}} {
		if r.measureNext(); !slices.Equal(known(), want) {
			t.Errorf("after %d times it knows %v, want %v", i+1, known(), want)
		}
	}
}

// By itself Agenity measures only what costs little, and nothing when a person does not want it.
func TestWhatIsMeasuredByItself(t *testing.T) {
	r, _ := examHouse(t)
	r.trials.wait = 50 * time.Millisecond
	for _, model := range []string{"big"} { // the agents for one skill cost more than ten cents
		if r.cheapNow(usedModel{program: "coder", model: "house/" + model}) {
			t.Errorf("%s is cheap", model)
		}
	}
	if !r.cheapNow(usedModel{program: "opencode", model: "deepseek/deepseek-flash"}) || r.cheapNow(usedModel{program: "claude-code", model: "claude-opus-5-6"}) {
		t.Error("a cheap model is dear, or a subscription that nobody knows has room")
	}
	if err := r.CheckSkills(false); err != nil {
		t.Fatal(err)
	}
	if f := r.SkillFit(); f.Checks {
		t.Error("the word of a person is lost")
	}
	r.measureNext()
	if r.SkillFit().Trial != nil {
		t.Error("it measures although nobody wants it")
	}
}
