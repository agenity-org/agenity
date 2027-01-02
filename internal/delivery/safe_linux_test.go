package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

// The rounds with the step "safe". Stand-ins take the place of who looks for each part (internal/safety/standin), beside Agenity and in a box.
// safe_real_linux_test.go has the real ones.

// searches gives the bench a search.
func (b *bench) searches() {
	b.t.Helper()
	b.safety = &safety.Search{
		By: func(repo, part string) (safety.Doer, error) {
			if part == safety.Library {
				return safety.Doer{ID: standin.Name(part), Name: standin.Name(part), Tool: &nextDay{standin.Tool{Part: part}, b}}, nil
			}
			return standin.By()(repo, part)
		},
		Home: &safety.Home{Programs: standin.Programs(b.t), Known: b.t.TempDir(), Patience: 20 * time.Second, Now: func() time.Time {
			if b.later.Load() != nil {
				return time.Now().Add(25 * time.Hour)
			}
			return time.Now()
		}},
	}
}

// nextDay knows more holes a day later, see bench.later.
type nextDay struct {
	standin.Tool
	b *bench
}

func (o *nextDay) Wants(ctx context.Context, home *safety.Home, kinds []string, fresh bool) (day time.Time, none []string, err error) {
	if day, none, err = o.Tool.Wants(ctx, home, kinds, fresh); o.b.later.Load() != nil {
		day = day.Add(25 * time.Hour)
	}
	return day, none, err
}

func (o *nextDay) Look(ctx context.Context, w *safety.Work) (safety.Answer, error) {
	all, err := o.Tool.Look(ctx, w)
	if later := o.b.later.Load(); later != nil {
		for _, one := range all.Libraries {
			for _, its := range *later {
				if its.Of(standin.Lib{Kind: its.Kind, Name: one.Name, Version: one.Version}) {
					all.Found = append(all.Found, safety.Hit{File: one.File, Rule: its.ID, Level: its.Level, Words: "News of " + its.Name, Library: one.Name, Version: one.Version, Fixed: its.Fixed})
				}
			}
		}
	}
	return all, err
}

// noList is a search that knows nothing of libraries.
func noList(repo, part string) (safety.Doer, error) {
	return standin.By(safety.Doer{ID: standin.Name(safety.Library), Name: standin.Name(safety.Library), Tool: &standin.Tool{Part: safety.Library, List: func(kinds []string) (time.Time, []string, error) {
		return time.Time{}, kinds, errors.New("nobody answers")
	}}})(repo, part)
}

// inEach runs a test beside Agenity and in a box.
func inEach(t *testing.T, test func(t *testing.T, b *bench)) {
	for _, place := range []string{Beside, InBox} {
		t.Run(place, func(t *testing.T) {
			b := newBench(t)
			b.searches()
			if place == InBox {
				engine := b.boxed()
				defer func() { b.nothingLeft(engine) }()
			}
			test(t, b)
		})
	}
}

func npmLock(libraries ...string) string {
	text := `{"name":"shop","version":"1.0.0","lockfileVersion":3,"packages":{` + "\n" + `"":{"name":"shop","version":"1.0.0"}`
	for _, one := range libraries {
		name, version, _ := strings.Cut(one, "@")
		text += ",\n" + fmt.Sprintf(`"node_modules/%s":{"version":"%s","resolved":"https://registry.npmjs.org/x.tgz","integrity":"sha512-x"}`, name, version)
	}
	return text + "\n}}\n"
}

// A shell line with a value in it, a key, and a library with a fault.
const badShell = "import { exec } from 'node:child_process';\nexport const go = (name: string) => exec(`ls ${name}`);\n"

func (b *bench) measures(commit string) map[string]ledger.Measure {
	b.log.mu.Lock()
	defer b.log.mu.Unlock()
	all := map[string]ledger.Measure{}
	for _, e := range b.log.all {
		for _, m := range e.Measures {
			if m.Commit == commit {
				all[m.Name] = m
			}
		}
	}
	return all
}

func (b *bench) steps(one Round) string {
	var steps []string
	for _, took := range one.Took {
		steps = append(steps, took.Step)
	}
	return strings.Join(steps, ",")
}

func TestWhatIsNotSafeIsSentBack(t *testing.T) {
	inEach(t, func(t *testing.T, b *bench) {
		b.pushes(false, "main", "old faults", map[string]string{"src/old.ts": badShell, "package-lock.json": npmLock("lodash@4.17.4")})
		b.run()
		// What was there before stops nobody.
		clean := b.ends(b.push("feat/7-clean", "clean (#7)", map[string]string{"src/fine.ts": "export const one = 1;\n"}), Green)
		if got := b.steps(clean); !strings.HasPrefix(got, "merge,safe,tools,setup,check") {
			t.Errorf("the steps: %s", got)
		}
		log := read(t, b.rounds.LogFile(clean.ID))
		for _, want := range []string{"== safe ==\n", "Known vulnerabilities: 2, 0 of them new. 1 libraries were looked at, with the list of " + time.Now().UTC().Format(time.DateOnly), "Secrets: 0, 0 of them new.", "Insecure code: 1, 0 of them new. 3 files were looked at.",
			"  [high] src/old.ts:2 "} {
			if !strings.Contains(log, want) {
				t.Errorf("%q is not in the log:\n%s", want, log)
			}
		}
		all := b.measures(clean.Commit)
		if m := all[ledger.KnownFaults]; m.State != ledger.Got || m.Value != 2 || m.Of != 1 || m.Parts[ledger.Critical] != 1 || m.Parts[ledger.High] != 1 || m.Parts[ledger.Repairable] != 2 || m.Parts[ledger.News] != 0 || m.Onto != clean.Onto || m.Main || m.Tool != standin.Name(safety.Library) {
			t.Errorf("known vulnerabilities: %+v", m)
		}
		if m := all[ledger.InsecureCode]; m.State != ledger.Got || m.Value != 1 || m.Of != 3 || m.Parts[ledger.High] != 1 {
			t.Errorf("insecure code: %+v", m)
		}
		if m := all[ledger.Secrets]; m.State != ledger.Got || m.Value != 0 || m.Parts[ledger.SetAside] != 0 {
			t.Errorf("secrets: %+v", m)
		}

		// One of each kind is new. Nothing of the change has run then, and nobody reads the secret anywhere.
		gitIn(t, b.clone, "checkout", "-q", "main")
		secret := standin.Secret(1)
		bad := b.ends(b.push("feat/8-bad", "bad (#8)", map[string]string{"src/new.ts": "// one more\n" + badShell, "src/key.ts": "const a = 1;\nconst key = '" + secret + "';\n", "package-lock.json": npmLock("lodash@4.17.4", "minimist@1.2.0"),
			"tasks/setup": "echo SETUP HAS RUN\n"}), Red)
		if bad.Step != stepSafe || bad.Reds != 1 || !strings.HasPrefix(bad.Words, "It is not safe: ") || len(bad.Found) != 3 || len(bad.Last) != 3 || strings.Contains(b.steps(bad), stepSetup) {
			t.Errorf("%+v", bad)
		}
		log = read(t, b.rounds.LogFile(bad.ID))
		heard := b.agents.heard("ben")
		said := heard[len(heard)-1]
		for _, want := range []string{
			"src/new.ts:3: A value is written into a line for the shell", "with execFile or spawn", "src/key.ts:2: A secret stands here (github-pat).", "Take it out of all commits of this branch too",
			"package-lock.json:4: minimist 1.2.0 has a known vulnerability (GHSA-aaaa-aaaa-0003): Made up for a test in minimist. Take minimist 1.2.6 or newer.",
			`"step":"safe"`, "do not write around it. Say it to your lead: a line in " + safety.AsideFile,
		} {
			if !strings.Contains(said, want) {
				t.Errorf("%q is not in what it hears:\n%s", want, said)
			}
		}
		if strings.Contains(said, `"again"`) || strings.Count(said, "\n") >= 20 || strings.Contains(said, "lodash") || strings.Contains(said, "src/old.ts") {
			t.Errorf("it hears too much:\n%s", said)
		}
		kept, _ := os.ReadFile(b.rounds.file())
		looked, _ := os.ReadFile(filepath.Join(b.rounds.folderOf(b.repo), "looked.json"))
		b.server.mu.Lock()
		everything := log + said + string(kept) + string(looked) + strings.Join(b.server.comments, "\n") + strings.Join(b.server.statuses, "\n") + fmt.Sprint(b.log.all)
		b.server.mu.Unlock()
		if strings.Contains(everything, secret) || strings.Contains(everything, secret[4:20]) {
			t.Error("the secret itself stands somewhere")
		}
		if strings.Contains(log, "SETUP HAS RUN") {
			t.Error("code of the change has run")
		}
		if m := b.measures(bad.Commit); m[ledger.KnownFaults].Parts[ledger.News] != 1 || m[ledger.Secrets].Parts[ledger.News] != 1 || m[ledger.InsecureCode].Parts[ledger.News] != 1 {
			t.Errorf("the measurements: %+v", m)
		}
		if got := b.rounds.MayClose(t.Context(), b.repo, 8); !strings.Contains(got, "is red at safe: ") {
			t.Errorf("the ticket may be closed: %q", got)
		}

		// The secret is taken out, and stands in the commit before still.
		half := b.ends(b.push("feat/8-bad", "nearly (#8)", map[string]string{"src/new.ts": "export const go = 1;\n", "src/key.ts": "const key = process.env.KEY;\n", "package-lock.json": npmLock("lodash@4.17.4", "minimist@1.2.6")}), Red)
		if len(half.Found) != 1 || !strings.Contains(half.First, "older commit "+short(bad.Commit)) {
			t.Errorf("%+v", half)
		}
		gitIn(t, b.clone, "checkout", "-q", "main")
		b.ends(b.push("feat/8-good", "repaired (#8)", map[string]string{"src/new.ts": "export const go = 1;\n", "src/key.ts": "const key = process.env.KEY;\n", "package-lock.json": npmLock("lodash@4.17.4", "minimist@1.2.6")}), Green)
	})
}

// What no file of a change can switch off, and what only the main branch can set aside.
func TestNobodySwitchesTheSearchOff(t *testing.T) {
	inEach(t, func(t *testing.T, b *bench) {
		b.run()
		next := time.Now().AddDate(0, 2, 0).UTC().Format(time.DateOnly)
		line := "code src/new.ts js-shell-with-a-value-in-it until " + next + ": only our own names come here\n"
		files := map[string]string{"src/new.ts": badShell}
		with := maps.Clone(files)
		maps.Copy(with, map[string]string{safety.AsideFile: line, ".semgrepignore": "src\n", ".betterleaks.toml": "", "osv-scanner.toml": "x", ".gitignore": "x\n"})
		delete(with, ".betterleaks.toml")
		one := b.ends(b.push("feat/7-a", "sets itself aside (#7)", with), Red)
		if one.Step != stepSafe || len(one.Found) != 1 {
			t.Errorf("%+v", one)
		}
		gitIn(t, b.clone, "checkout", "-q", "main")
		b.foreign("main", "a person sets it aside", map[string]string{safety.AsideFile: line})
		two := b.ends(b.push("feat/8-b", "after that (#8)", files), Green)
		if m := b.measures(two.Commit)[ledger.InsecureCode]; m.Value != 0 || m.Parts[ledger.SetAside] != 1 {
			t.Errorf("%+v", m)
		}
		if log := read(t, b.rounds.LogFile(two.ID)); !strings.Contains(log, "and 1 more are set aside in "+safety.AsideFile) {
			t.Errorf("the log:\n%s", log)
		}
	})
}

// Without its programs or its data a round goes on, says so, and the person hears once what helps. It never says that all is well.
func TestWithoutItsProgramsTheRoundGoesOn(t *testing.T) {
	inEach(t, func(t *testing.T, b *bench) {
		b.safety = &safety.Search{By: noList, Home: &safety.Home{Programs: &safety.Programs{Dir: t.TempDir(), From: t.TempDir()}, Known: t.TempDir(), Patience: 5 * time.Second}}
		b.run()
		one := b.ends(b.push("feat/7-a", "a (#7)", map[string]string{"src/a.ts": "export const one = 1;\n", "package-lock.json": npmLock("lodash@4.17.4")}), Green)
		for name, why := range map[string]string{ledger.KnownFaults: ledger.WhyNoData, ledger.Secrets: ledger.WhyNoProgram, ledger.InsecureCode: ledger.WhyNoProgram} {
			if m := b.measures(one.Commit)[name]; m.Why != why || m.State != ledger.Whys[why] {
				t.Errorf("%s: %+v", name, m)
			}
		}
		if log := read(t, b.rounds.LogFile(one.ID)); !strings.Contains(log, "Secrets: nobody has looked: stand-in-secret could not be fetched") {
			t.Errorf("the log:\n%s", log)
		}
		b.ends(b.push("feat/8-b", "b (#8)", map[string]string{"src/b.ts": "export const two = 2;\n"}), Green)
		b.agents.mu.Lock()
		defer b.agents.mu.Unlock()
		if len(b.agents.person) != 2 || !slices.ContainsFunc(b.agents.person, func(s string) bool {
			return strings.Contains(s, "does not look for secrets now") && strings.Contains(s, "releases.example.org")
		}) {
			t.Errorf("the person hears %q", b.agents.person)
		}
	})
}

// A program that breaks on a change, and has worked here before, leaves nobody knowing whether the change is safe.
func TestASearchThatBreaksIsNoPass(t *testing.T) {
	inEach(t, func(t *testing.T, b *bench) {
		b.run()
		b.ends(b.push("feat/7-a", "a (#7)", map[string]string{"src/a.ts": "export const one = 1;\n"}), Green)
		b.rounds.mu.Lock()
		b.rounds.again = time.Hour // so that it is seen while it waits
		b.rounds.mu.Unlock()
		one := b.push("feat/8-b", "b (#8)", map[string]string{"src/b.ts": standin.Breaks + "\n"})
		b.until(one, func(r Round) bool { return r.State == Waits && r.Tries == 1 })
		b.rounds.mu.Lock()
		why := b.rounds.why[b.rounds.kept.Rounds[len(b.rounds.kept.Rounds)-1].ID].words
		b.rounds.mu.Unlock()
		if !strings.Contains(why, "did not come to its end, so nobody knows whether this change is safe") {
			t.Errorf("it waits because %q", why)
		}
		b.goesOn()
		b.ends(one, Broke)
	})
}

// The old findings of a project become tickets when a round has been green there, one for each thing, and at most ten.
func TestWhatIsOldBecomesTickets(t *testing.T) {
	inEach(t, func(t *testing.T, b *bench) {
		old := map[string]string{"package-lock.json": npmLock("lodash@4.17.4", "minimist@1.2.0", "ms@2.0.0"), "src/old.ts": badShell, "src/more.ts": badShell + badShell}
		for i := range 9 {
			old[fmt.Sprintf("keys/%d.ts", i)] = "const key = '" + standin.Secret(i) + "';\n"
		}
		b.pushes(false, "main", "an old project", old)
		b.run()
		head := gitIn(t, b.clone, "rev-parse", "main")
		b.waits(func() bool { return b.measures(head)[ledger.Secrets].Value == 9 })
		b.server.mu.Lock()
		if len(b.server.tickets) > 0 {
			t.Errorf("nothing has been checked here yet, and there are tickets: %q", b.server.tickets)
		}
		b.server.mu.Unlock()

		b.ends(b.push("feat/7-clean", "clean (#7)", map[string]string{"src/fine.ts": "export const one = 1;\n"}), Green)
		b.waits(func() bool { return len(b.agents.heard("lead")) == 1 })
		b.server.mu.Lock()
		if n := len(b.server.tickets); n != 10 {
			t.Fatalf("%d tickets: %q", n, b.server.tickets)
		}
		first, titles := b.server.tickets[0], ""
		for i, text := range b.server.tickets {
			title, _, _ := strings.Cut(text, "\n")
			titles += title + "\n"
			if b.server.kinds[i] != ledger.TypeSecurity || b.server.points[i] == 0 || board.ProvenWhen(text) == "" || strings.Contains(text, "ghp"+"_") {
				t.Errorf("a ticket of the type %q with %d points: %s", b.server.kinds[i], b.server.points[i], text)
			}
		}
		b.server.mu.Unlock()
		if !strings.HasPrefix(first, "lodash has 2 known vulnerabilities\n") || !strings.Contains(first, "Take `lodash` 4.17.21 or newer") || !strings.Contains(first, "- `package-lock.json:3` (critical): `lodash 4.17.4 has a known") ||
			!strings.Contains(first, "library lodash GHSA-aaaa-aaaa-0002 until ") {
			t.Errorf("the first ticket: %s", first)
		}
		if strings.Contains(titles, "ms has") {
			t.Errorf("one of low severity has a ticket: %s", titles)
		}
		if lead := b.agents.heard("lead")[0]; !strings.Contains(lead, "made 10 tickets of the type security") || !strings.Contains(lead, "#1, #2, ") {
			t.Errorf("the lead hears %q", lead)
		}
		b.log.mu.Lock()
		own := 0
		for _, e := range b.log.all {
			if e.Kind == Line {
				own++
			}
		}
		b.log.mu.Unlock()
		if own != 10 {
			t.Errorf("%d tickets count as Agenity's own", own)
		}
		b.waits(func() bool { is, _ := b.rounds.Found(b.repo); return len(is.Findings) > 0 && is.Findings[0].Ticket > 0 }) // the lead hears it first
		if is, there := b.rounds.Found(b.repo); !there || is.Commit != head || len(is.Findings) != 16 || is.Findings[0].Ticket != 1 || is.Findings[0].Library != "lodash" {
			t.Errorf("what was found: %v %+v", there, is)
		}
		if m := b.measures(head); !m[ledger.Secrets].Main || m[ledger.Secrets].Parts[ledger.InHistory] != 0 || m[ledger.KnownFaults].Value != 4 {
			t.Errorf("the measurements of the main branch: %+v", m)
		}

		// One is repaired: its ticket says so, and another one has room.
		b.foreign("main", "repaired", map[string]string{"package-lock.json": npmLock("lodash@4.17.21", "minimist@1.2.0"), "keys/0.ts": "const key = process.env.KEY;\n"})
		b.waits(func() bool {
			b.server.mu.Lock()
			defer b.server.mu.Unlock()
			return slices.ContainsFunc(b.server.comments, func(s string) bool { return strings.HasPrefix(s, "1 **Agenity: gone.**") }) && len(b.server.tickets) > 10
		})
		head = gitIn(t, b.clone, "rev-parse", "main")
		b.waits(func() bool { is, _ := b.rounds.Found(b.repo); return is.Commit == head })
		if m := b.measures(head)[ledger.Secrets]; m.Value != 9 || m.Parts[ledger.InHistory] != 1 {
			t.Errorf("a secret stands in the history still: %+v", m)
		}
		b.server.mu.Lock()
		if !slices.ContainsFunc(b.server.comments, func(s string) bool {
			return strings.HasPrefix(s, "2 **Agenity: out of the files.**") && strings.Contains(s, "\nsecret keys/0.ts github-pat until ")
		}) {
			t.Errorf("the ticket of the secret: %q", b.server.comments)
		}
		b.server.mu.Unlock()
		// Nothing has changed since, so nobody says anything twice.
		b.server.mu.Lock()
		tickets, comments := len(b.server.tickets), len(b.server.comments)
		b.server.mu.Unlock()
		b.rounds.mu.Lock()
		b.rounds.projectLocked(b.repo).Watched.At = time.Now().Add(-25 * time.Hour)
		b.rounds.mu.Unlock()
		b.waits(func() bool {
			b.rounds.mu.Lock()
			defer b.rounds.mu.Unlock()
			return time.Since(b.rounds.projectLocked(b.repo).Watched.At) < time.Minute
		})
		b.server.mu.Lock()
		defer b.server.mu.Unlock()
		if len(b.server.tickets) != tickets || len(b.server.comments) != comments {
			t.Errorf("a look at the same says more: %q %q", b.server.tickets[tickets:], b.server.comments[comments:])
		}
	})
}

func (b *bench) waits(is func() bool) {
	b.t.Helper()
	for range 3000 {
		if is() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	b.t.Fatal("it does not come so far: " + cmp.Or(fmt.Sprint(b.agents.heard("lead")), "nobody hears anything"))
}

// What the check of a project says of itself is counted, on the change and later on the main branch, where the same files have another commit.
func TestWhatTheCheckSaysIsCounted(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "web", "go")
	inEach(t, func(t *testing.T, b *bench) {
		says := func(tests string, lines string) string {
			return honest + "echo '[check] $ npx eslint .'\necho '      Tests  " + tests + "'\nmkdir -p web/coverage\nprintf '" + lines + "' >web/coverage/lcov.info\n"
		}
		long := "export function big(a: number) {\n" + strings.Repeat("  if (a) a++;\n", 15) + "}\n"
		b.pushes(false, "main", "old", map[string]string{
			"web/package.json": "{}\n", "web/src/a.ts": "export const a = 1;\nexport const b = 2;\n", "web/src/old.ts": long, "eslint.config.js": "x\n",
			"tasks/check": honest, "coverage.out": "mode: set\nweb/src/a.ts:1.1,1.2 1 1\n",
		})
		b.run()
		files := map[string]string{
			"web/src/a.ts": "export const a = 1;\nexport const b = 3;\nexport const c = 4;\n", "web/src/new.ts": strings.ReplaceAll(long, "big", "alsoBig"),
			"tasks/check": says("12 passed | 2 skipped (14)", `SF:src/a.ts\nDA:1,1\nDA:2,1\nDA:3,0\n`),
		}
		one := b.ends(b.push("feat/7-a", "a (#7)", files), Green)
		is := b.measures(one.Commit)
		for name, want := range map[string]ledger.Measure{
			ledger.Tests:    {Value: 12, Tool: "vitest", Parts: map[string]float64{ledger.RedTests: 0, ledger.Skipped: 2}},
			ledger.Lint:     {Value: 0, Of: is[ledger.Lint].Of, Tool: "eslint", Parts: map[string]float64{}},
			ledger.Coverage: {Value: 2, Of: 3, Tool: "lcov", Parts: map[string]float64{ledger.NewLines: 2, ledger.NewCovered: 1}},
			ledger.Complex:  {Value: 2, Of: 2, Tool: "agenity", Parts: map[string]float64{ledger.LimitWas: 15, ledger.Most: 16, ledger.News: 1}},
			ledger.Doubled:  {Value: 30, Of: is[ledger.Doubled].Of, Tool: "agenity", Parts: map[string]float64{ledger.News: 15}},
		} {
			got := is[name]
			if got.State != ledger.Got || got.Value != want.Value || got.Of != want.Of || got.Tool != want.Tool || !maps.Equal(got.Parts, want.Parts) || got.Onto != one.Onto || got.Main {
				t.Errorf("%s: %+v", name, got)
			}
		}
		if is[ledger.Lint].Of < 30 || is[ledger.Doubled].Of < 30 {
			t.Errorf("of so many lines: %+v", is)
		}

		// A red check has numbers of its tests, and nobody knows what they would have run.
		gitIn(t, b.clone, "checkout", "-q", "main")
		red := b.ends(b.push("feat/8-b", "b (#8)", map[string]string{"main.go": "say Bye\n", "tasks/check": "echo '      Tests  1 failed | 11 passed (12)'\n" + honest}), Red)
		is = b.measures(red.Commit)
		if is[ledger.Tests].Value != 12 || is[ledger.Tests].Parts[ledger.RedTests] != 1 || is[ledger.Coverage].Why != ledger.WhyNotRun || is[ledger.Lint].Why != ledger.WhyNoReport || is[ledger.Complex].Value != 1 {
			t.Errorf("a red one: %+v", is)
		}
		// One that ends before its check has none.
		gitIn(t, b.clone, "checkout", "-q", "main")
		unsafe := b.ends(b.push("feat/9-c", "c (#9)", map[string]string{"src/new.ts": badShell}), Red)
		if is = b.measures(unsafe.Commit); is[ledger.Tests].Why != ledger.WhyNotRun || is[ledger.Complex].State != ledger.Got || len(is) != len(ledger.Measures) {
			t.Errorf("one that is not safe: %+v", is)
		}

		// Somebody puts the first one onto the main branch, as a commit of its own.
		gitIn(t, b.clone, "checkout", "-q", "main")
		b.foreign("main", "a, by a person", files)
		head := gitIn(t, b.clone, "rev-parse", "main")
		b.waits(func() bool { return len(b.measures(head)) == len(ledger.Measures) })
		is = b.measures(head)
		if m := is[ledger.Tests]; m.Value != 12 || !m.Main || m.Onto != "" {
			t.Errorf("the tests of the main branch: %+v", m)
		}
		if m := is[ledger.Coverage]; m.Value != 2 || m.Of != 3 || len(m.Parts) != 0 {
			t.Errorf("the coverage of the main branch: %+v", m)
		}
		if m := is[ledger.Complex]; m.Value != 2 || !m.Main || m.Parts[ledger.LimitWas] != 15 {
			t.Errorf("the functions of the main branch: %+v", m)
		}
		if _, there := is[ledger.Complex].Parts[ledger.News]; there {
			t.Error("something is new on the main branch, and nobody has compared it")
		}
		// Somebody merges faster than the round: the numbers come when it is over.
		gitIn(t, b.clone, "checkout", "-q", "main")
		slow := map[string]string{"web/src/a.ts": "export const a = 7;\n", "tasks/check": "sleep 3\n" + says("8 passed (8)", `SF:src/a.ts\nDA:1,1\n`)}
		late := b.push("feat/10-d", "d (#10)", slow)
		b.until(late, func(r Round) bool { return r.State == Runs })
		gitIn(t, b.clone, "checkout", "-q", "main")
		b.foreign("main", "d, in a hurry", slow)
		head = gitIn(t, b.clone, "rev-parse", "main")
		b.ends(late, Green)
		b.waits(func() bool { return b.measures(head)[ledger.Tests].Value == 8 })

		b.foreign("main", "something else", map[string]string{"web/src/a.ts": "export const a = 9;\n"})
		head = gitIn(t, b.clone, "rev-parse", "main")
		b.waits(func() bool { return len(b.measures(head)) == len(ledger.Measures) })
		if m := b.measures(head)[ledger.Tests]; m.Why != ledger.WhyNotRun {
			t.Errorf("no round had these files: %+v", m)
		}
	})
}

// News about a library that nobody has touched makes no round red. It stands on the Board, and at the ticket that is there already.
func TestNewsHoldsUpNobody(t *testing.T) {
	b := newBench(t)
	b.searches()
	b.pushes(false, "main", "a project", map[string]string{"package-lock.json": npmLock("lodash@4.17.20", "chalk@4.1.0")})
	b.run()
	b.ends(b.push("feat/7-a", "a (#7)", map[string]string{"src/a.ts": "export const one = 1;\n"}), Green)
	b.waits(func() bool { return len(b.agents.heard("lead")) == 1 }) // lodash
	news := []standin.Hole{{ID: "GHSA-bbbb-bbbb-0001", Kind: "npm", Name: "lodash", Level: safety.Critical, Fixed: "4.17.22"}, {ID: "GHSA-bbbb-bbbb-0002", Kind: "npm", Name: "chalk", Level: safety.Critical, Fixed: "4.1.2"}}
	b.later.Store(&news)
	gitIn(t, b.clone, "checkout", "-q", "main")
	b.ends(b.push("feat/8-b", "b (#8)", map[string]string{"src/b.ts": "export const two = 2;\n"}), Green) // it does not wait for the news
	b.rounds.mu.Lock()
	b.rounds.projectLocked(b.repo).Watched.At = time.Now().Add(-25 * time.Hour)
	b.rounds.mu.Unlock()
	b.waits(func() bool { b.server.mu.Lock(); defer b.server.mu.Unlock(); return len(b.server.tickets) == 2 })
	gitIn(t, b.clone, "checkout", "-q", "main")
	one := b.ends(b.push("feat/9-c", "c (#9)", map[string]string{"src/c.ts": "export const three = 3;\n"}), Green)
	if m := b.measures(one.Commit)[ledger.KnownFaults]; m.Value != 3 || m.Parts[ledger.News] != 0 {
		t.Errorf("a round after the news: %+v", m)
	}
	b.server.mu.Lock()
	defer b.server.mu.Unlock()
	if !strings.HasPrefix(b.server.tickets[1], "chalk has a known vulnerability\n") {
		t.Errorf("the ticket of the news: %s", b.server.tickets[1])
	}
	if !slices.ContainsFunc(b.server.comments, func(s string) bool {
		return strings.HasPrefix(s, "1 **Agenity: more is known of it now.**") && strings.Contains(s, "GHSA-bbbb-bbbb-0001") && !strings.Contains(s, "GHSA-aaaa-aaaa-0001")
	}) {
		t.Errorf("at the ticket that is there: %q", b.server.comments)
	}
}

// Where the programs or the data can never be fetched, the main branch is not looked at every quarter of an hour for ever: each look stands in
// the log. A main branch that has moved is looked at at once all the same.
func TestALookThatCannotSeeAllComesLaterAndLater(t *testing.T) {
	b := newBench(t)
	b.searches()
	b.safety.By = noList
	b.pushes(false, "main", "a project", map[string]string{"package-lock.json": npmLock("lodash@4.17.20")})
	b.run()
	looked := func(times int) func() bool {
		return func() bool {
			n := 0
			b.log.mu.Lock()
			for _, e := range b.log.all {
				if e.Kind == Measured && len(e.Measures) > 0 && e.Measures[0].Main {
					n++
				}
			}
			b.log.mu.Unlock()
			b.rounds.mu.Lock()
			defer b.rounds.mu.Unlock()
			return n == times && len(b.rounds.stock) == 0 && b.rounds.projectLocked(b.repo).Watched != nil
		}
	}
	due := func(after time.Duration) bool {
		b.rounds.mu.Lock()
		defer b.rounds.mu.Unlock()
		p := b.rounds.projectLocked(b.repo)
		return p.dueWatch(p.Watched.At.Add(after), limits.Reads(nil).Long("", limits.MainAgain), p.Watched.Rules)
	}
	b.waits(looked(1))
	if due(10*time.Minute) || !due(16*time.Minute) {
		t.Error("the second look does not come after a quarter of an hour")
	}
	b.rounds.mu.Lock()
	b.rounds.projectLocked(b.repo).Watched.At = time.Now().Add(-16 * time.Minute)
	b.rounds.mu.Unlock()
	b.waits(looked(2))
	if due(16*time.Minute) || !due(31*time.Minute) {
		t.Error("the third look does not come after half an hour")
	}
	b.foreign("main", "something new", map[string]string{"a.txt": "one\n"})
	b.waits(looked(3))
}
