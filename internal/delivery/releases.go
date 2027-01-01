package delivery

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
)

// What went out, as far as the repository says it (docs/adr/0082): its tags, and the numbers that its commits name.

// Tag is one of a repository.
type Tag struct {
	Name   string
	Commit string
	At     time.Time // when somebody has made it
}

// tagged is a Git that brings the tags too. Without it nobody hears of them.
type tagged interface {
	FetchTags(ctx context.Context, repo, into string) error
}

// mostTags are so many that somebody hears of at once: the newest.
const mostTags = 20

// OnTag says who hears of a tag, the oldest first. They hear it again after a start, and when another one is there.
func (r *Rounds) OnTag(hears func(ctx context.Context, repo string, t Tag)) { r.tag = hears }

// OnNews says who hears it when a round or a try goes on, which the log does not say. It must not wait for anybody.
func (r *Rounds) OnNews(hears func(repo string)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.news = hears
}

func (r *Rounds) tellsLocked(repo string) {
	if r.news != nil {
		r.news(repo)
	}
}

// lookForTags asks the Git server for the tags, not at each look: nobody waits for that. The caller holds at.mu.
func (r *Rounds) lookForTags(ctx context.Context, at *looking, repo string) {
	git, can := r.Git.(tagged)
	if r.tag == nil || !can || time.Now().Before(at.tagsAt) {
		return
	}
	at.tagsAt = time.Now().Add(3 * r.Look)
	mirror := r.mirrorOf(repo)
	if _, err := os.Stat(mirror); err != nil && r.fetchMain(ctx, repo) != nil {
		return
	}
	r.fetches.Lock()
	err := git.FetchTags(ctx, repo, mirror)
	r.fetches.Unlock()
	if err != nil { // the next time
		return
	}
	said, err := r.git(ctx, mirror, "for-each-ref", "--sort=-version:refname", "--sort=-creatordate", "--count="+strconv.Itoa(mostTags), "--format=%(creatordate:unix) %(objecttype) %(objectname) %(*objecttype) %(*objectname) %(refname:strip=2)", "refs/tags")
	if err != nil || said == at.tags {
		return
	}
	at.tags = said
	for _, t := range slices.Backward(tagsIn(said)) {
		r.tag(ctx, repo, t)
	}
}

// tagsIn reads what git says of them. One that has words of its own points to its commit, and another one is the commit.
func tagsIn(said string) (all []Tag) {
	for line := range strings.Lines(said) {
		part := strings.Split(strings.TrimSuffix(line, "\n"), " ")
		if len(part) != 6 {
			continue
		}
		t, kind := Tag{Commit: part[2], Name: part[5]}, part[1]
		if kind == "tag" {
			kind, t.Commit = part[3], part[4]
		}
		if at, err := strconv.ParseInt(part[0], 10, 64); err == nil && kind == "commit" {
			t.At = time.Unix(at, 0)
			all = append(all, t)
		}
	}
	return all
}

var inMerge = regexp.MustCompile(`(?m)(?:^|[\s(\[,:]|/[\w.-]+)!(\d{1,7})\b`)

// Named are the numbers that the commits from one to another name, "" for the first one of all.
func (r *Rounds) Named(ctx context.Context, repo, from, to string) (is ledger.Named) {
	mirror := r.mirrorOf(repo)
	log := func(of string) (string, error) {
		return r.git(ctx, mirror, "log", "--format=%B%x00", "-n", "20000", of, "--")
	}
	said, err := "", error(nil)
	if from != "" {
		said, err = log(from + ".." + to)
	}
	if from == "" || err != nil { // or the commit is gone: somebody wrote the branch anew
		said, err = log(to)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: nobody can say which tickets %s brings: %v\n", short(to), err)
	}
	return numbersIn(said)
}

func numbersIn(said string) (is ledger.Named) {
	find := func(what *regexp.Regexp, all *[]int) {
		for _, m := range what.FindAllStringSubmatch(said, -1) {
			if n, _ := strconv.Atoi(m[1]); n > 0 && !slices.Contains(*all, n) {
				*all = append(*all, n)
			}
		}
	}
	find(inMessage, &is.Tickets)
	find(inMerge, &is.Pulls)
	return is
}
