// Command side-by-side runs the Go tests of big packages in many processes at the same time:
//
//	go run ./scripts/side-by-side [-race] [-n 8] [-part 1/3] ./internal/runtime ./internal/runtimehttp
//	go run ./scripts/side-by-side -run 'Move|Shift' -count 20 ./internal/runtime
//
// Most of these tests wait: for an agent to start, for a terminal to be drawn. They cannot do that
// beside each other in one process, because each one gives this process another home, another PATH
// and other programs. So each package is built once, and its program runs a few tests at a time, in
// as many processes as -n says, and fewer while others use the computer too (room.go).
//
// A test that fails beside others runs once more when they are done, by itself: many wait a limited time for something,
// and on a full computer that is over too soon. When it fails again it is red, and when it does not, the last lines name
// it. A data race is red at once. So is everything when more than a few fail, which is no accident, and with -count, which
// looks for the one that is not steady.
//
// It fails when a test fails, and when one that the package has was not run.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// few is how many tests a process gets. To start one costs time, and the last ones to end are waited for.
const few = 4

// accidents is how many tests may get a second time by themselves.
const accidents = 8

// pkg is a package with its tests, and the program that runs them.
type pkg struct{ path, dir, program string }

type test struct {
	in   *pkg
	name string
}

type result struct {
	test
	took time.Duration
	how  string // PASS, FAIL or SKIP
	// again says that it failed beside others, and passed by itself.
	again bool
}

func main() {
	race := flag.Bool("race", false, "look for data races too")
	n := flag.Int("n", 2*runtime.NumCPU(), "how many processes at most")
	part := flag.String("part", "1/1", "which part of all tests, for several machines: 2/3 is each third test, from the second on")
	only := flag.String("run", "", "only the tests whose names match this")
	times := flag.Int("count", 1, "how many times each test runs, to find one that is not steady")
	limit := flag.Duration("timeout", 25*time.Minute, "how long a process may take, with all its tests")
	slow := flag.Int("slow", 10, "how many of the slowest tests to name")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ok, err := run(ctx, flag.Args(), *race, *n, *part, *only, *times, *limit, *slow)
	if err != nil {
		fmt.Fprintln(os.Stderr, "side-by-side:", err)
	}
	if err != nil || !ok {
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, packages []string, race bool, n int, part, only string, times int, limit time.Duration, slow int) (ok bool, err error) {
	began := time.Now()
	wanted, err := regexp.Compile(only)
	if err != nil {
		return false, err
	}
	mine, of, err := partOf(part)
	if err != nil {
		return false, err
	}
	dir, err := os.MkdirTemp("", "by") // short, as the name of a socket in it may have 107 characters
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	has := newRoom(n)
	all, err := build(ctx, dir, packages, race)
	if err != nil {
		return false, err
	}
	var tests []test
	for _, p := range all {
		names, err := p.tests(ctx)
		if err != nil {
			return false, err
		}
		tests = append(tests, names...)
	}
	whole := len(tests)
	tests = everyOne(slices.DeleteFunc(tests, func(t test) bool { return !wanted.MatchString(t.name) }), mine, of)
	if len(tests) == 0 {
		return false, errors.New("no test has such a name")
	}
	has.look() // to build has shown how much of the processors this run gets
	fmt.Printf("%d of %d tests in %d processes, built in %s\n", len(tests), whole, has.most.Load(), time.Since(began).Round(time.Second))
	from := time.Now()
	results, busy, ok := runAll(ctx, slices.Repeat(spread(tests), times), has, limit, times == 1)
	summary(results, slow)
	fmt.Printf("they got %.1f of %d processors, with room for %d to %d processes\n", busy.Seconds()/time.Since(from).Seconds(), runtime.NumCPU(), has.fewest, n)
	fmt.Printf("%d tests ran, %d skipped, %d failed, in %s\n", len(results), count(results, "SKIP"), count(results, "FAIL"), time.Since(began).Round(time.Second))
	return ok && ctx.Err() == nil, ctx.Err()
}

// partOf reads "2/3".
func partOf(part string) (n, of int, err error) {
	a, b, _ := strings.Cut(part, "/")
	n, _ = strconv.Atoi(a)
	if of, err = strconv.Atoi(b); err != nil || n < 1 || n > of {
		return 0, 0, fmt.Errorf("-part %q is not like 2/3", part)
	}
	return n, of, nil
}

func everyOne(all []test, n, of int) (mine []test) {
	for i := n - 1; i < len(all); i += of {
		mine = append(mine, all[i])
	}
	return mine
}

// build makes a program of the tests of each package that has some. "go vet" is a step of its own.
func build(ctx context.Context, dir string, packages []string, race bool) (all []*pkg, err error) {
	list := exec.CommandContext(ctx, "go", append([]string{"list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}\t{{.Dir}}{{end}}"}, packages...)...)
	list.Stderr = os.Stderr
	out, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	args := []string{"test", "-c", "-o", dir + string(filepath.Separator)}
	if race {
		args = append(args, "-race")
	}
	for line := range strings.Lines(string(out)) {
		path, at, _ := strings.Cut(strings.TrimSpace(line), "\t")
		all = append(all, &pkg{path, at, filepath.Join(dir, filepath.Base(path)+".test")})
		args = append(args, path)
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("no tests in %q", packages)
	}
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go test -c: %w", err)
	}
	return all, nil
}

var isTest = regexp.MustCompile(`^(Test|Example|Fuzz)`)

func (p *pkg) tests(ctx context.Context) (all []test, err error) {
	cmd := exec.CommandContext(ctx, p.program, "-test.list=.*")
	cmd.Dir, cmd.Stderr = p.dir, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("the tests of %s: %w", p.path, err)
	}
	for line := range strings.Lines(string(out)) {
		if name := strings.TrimSpace(line); isTest.MatchString(name) {
			all = append(all, test{p, name})
		}
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("%s has no tests", p.path)
	}
	return all, nil
}

// spread puts a few tests of a package together that stand far from each other in it: the slow ones
// often stand in the same file.
func spread(tests []test) (all [][]test) {
	for len(tests) > 0 {
		end := slices.IndexFunc(tests, func(t test) bool { return t.in != tests[0].in })
		if end < 0 {
			end = len(tests)
		}
		groups := (end + few - 1) / few
		for i := range groups {
			all = append(all, everyOne(tests[:end], i+1, groups))
		}
		tests = tests[end:]
	}
	return all
}

// runAll runs each few of the tests in a process of their own, as many at the same time as there is
// room for. busy is what they took of the processors.
func runAll(ctx context.Context, groups [][]test, has *room, limit time.Duration, twice bool) (all []result, busy time.Duration, ok bool) {
	looking, stop := context.WithCancel(ctx)
	var looks sync.WaitGroup
	looks.Go(func() { has.keepLooking(looking) })
	defer looks.Wait()
	defer stop()
	var mu sync.Mutex
	var again []test
	ok = true
	inRooms(ctx, has, len(groups), func(i int) {
		got, out, took, err := runSome(ctx, groups[i], limit)
		mu.Lock()
		defer mu.Unlock()
		busy += took
		if err == nil || ctx.Err() != nil {
			all = append(all, got...)
			return
		}
		fmt.Printf("%s\n%s: %v\n", whatFailed(out), groups[i][0].in.path, err)
		left := notGreen(groups[i], got)
		if !twice || len(left) == 0 || bytes.Contains(out, []byte("WARNING: DATA RACE")) {
			all, ok = append(all, got...), false
			return
		}
		all = append(all, slices.DeleteFunc(got, func(r result) bool { return r.how == "FAIL" })...)
		again = append(again, left...)
	})
	if len(again) > accidents {
		fmt.Printf("%d tests failed beside others: too many to be an accident\n", len(again))
		for _, t := range again {
			all = append(all, result{test: t, how: "FAIL"})
		}
		return all, busy, false
	}
	for _, t := range again {
		if ctx.Err() != nil {
			break
		}
		got, out, took, err := runSome(ctx, []test{t}, limit)
		busy += took
		if err == nil {
			got[0].again = true
		} else {
			ok = false
			fmt.Printf("once more, by itself:\n%s\n%s: %v\n", whatFailed(out), t.in.path, err)
			if len(got) == 0 {
				got = []result{{test: t, how: "FAIL"}}
			}
		}
		all = append(all, got...)
	}
	return all, busy, ok
}

// notGreen are those that did not pass and were not skipped: they failed, or never came to their end.
func notGreen(some []test, got []result) (left []test) {
	for _, t := range some {
		if !slices.ContainsFunc(got, func(r result) bool { return r.test == t && r.how != "FAIL" }) {
			left = append(left, t)
		}
	}
	return left
}

// ends is what a test program prints when a test of the package, not a part of one, is over. What an
// agent of the test has printed without a new line may stand before it.
var ends = regexp.MustCompile(`(?m)--- (PASS|FAIL|SKIP): ([^\s/]+) \(([\d.]+)s\)$`)

// processes counts them.
var processes atomic.Int64

func runSome(ctx context.Context, some []test, limit time.Duration) (all []result, out []byte, busy time.Duration, err error) {
	names := make([]string, len(some))
	for i, t := range some {
		names[i] = t.name
	}
	temp := filepath.Join(filepath.Dir(some[0].in.program), strconv.FormatInt(processes.Add(1), 10)) // some look there for what is left over
	if err := os.Mkdir(temp, 0o700); err != nil {
		return nil, nil, 0, err
	}
	defer os.RemoveAll(temp)
	cmd := exec.CommandContext(ctx, some[0].in.program, "-test.v", "-test.paniconexit0", "-test.count=1", "-test.timeout="+limit.String(), "-test.run=^("+strings.Join(names, "|")+")$")
	cmd.Dir = some[0].in.dir
	cmd.Env = append(os.Environ(), "PWD="+cmd.Dir, "TMPDIR="+temp)
	cmd.WaitDelay = 10 * time.Second // a program of a test may hold the output open
	out, err = cmd.CombinedOutput()
	if s := cmd.ProcessState; s != nil {
		busy = s.UserTime() + s.SystemTime()
	}
	for _, m := range ends.FindAllSubmatch(bytes.ReplaceAll(out, []byte("\r"), nil), -1) {
		i := slices.Index(names, string(m[2]))
		if i < 0 {
			continue
		}
		took, _ := strconv.ParseFloat(string(m[3]), 64)
		all = append(all, result{test: some[i], took: time.Duration(took * float64(time.Second)), how: string(m[1])})
		names[i] = ""
	}
	if left := slices.DeleteFunc(names, func(name string) bool { return name == "" }); err == nil && len(left) > 0 {
		err = fmt.Errorf("not run: %s", strings.Join(left, ", "))
	}
	return all, out, busy, err
}

var begins = regexp.MustCompile(`(?m)^=== RUN   ([^\s/]+)$`)

// whatFailed is what the tests printed that failed. It is everything where that cannot be told: a
// test did not end, or some ran in parallel.
func whatFailed(out []byte) []byte {
	failed := map[string]bool{}
	for _, m := range ends.FindAllSubmatch(out, -1) {
		if string(m[1]) == "FAIL" {
			failed[string(m[2])] = true
		}
	}
	if len(failed) == 0 || bytes.Contains(out, []byte("\n=== PAUSE ")) || bytes.Contains(out, []byte("\npanic: ")) {
		return out
	}
	var says []byte
	starts := begins.FindAllSubmatchIndex(out, -1)
	for i, at := range starts {
		end := len(out)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		if failed[string(out[at[2]:at[3]])] {
			says = append(says, out[at[0]:end]...)
		}
	}
	return says
}

func count(all []result, how string) (n int) {
	for _, r := range all {
		if r.how == how {
			n++
		}
	}
	return n
}

// summary names the slowest tests, where who makes one slower sees it, and those that did not run or failed.
func summary(all []result, slow int) {
	var sum time.Duration
	for _, r := range all {
		sum += r.took
	}
	slices.SortFunc(all, func(a, b result) int { return int(b.took - a.took) })
	fmt.Printf("one after the other they would take %s. The slowest:\n", sum.Round(time.Second))
	for _, r := range all[:min(slow, len(all))] {
		fmt.Printf("%7.1fs %s %s\n", r.took.Seconds(), filepath.Base(r.in.path), r.name)
	}
	for _, r := range all {
		if r.again {
			fmt.Printf("--- AGAIN: %s %s failed beside others, and passed by itself\n", filepath.Base(r.in.path), r.name)
		}
	}
	for _, how := range []string{"SKIP", "FAIL"} {
		for _, r := range all {
			if r.how == how {
				fmt.Printf("--- %s: %s %s (%.2fs)\n", how, filepath.Base(r.in.path), r.name, r.took.Seconds())
			}
		}
	}
}
