package rules

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/texts"
)

// aRepository is what lies in the repositories of a test.
type aRepository struct {
	mu      sync.Mutex
	files   map[string]string
	commits int
	no      error
}

func (r *aRepository) Set(_ context.Context, repo, path string, content []byte, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.no == nil && r.files[repo+" "+path] != string(content) {
		r.files[repo+" "+path] = string(content)
		r.commits++
	}
	return r.no
}

func (r *aRepository) Remove(_ context.Context, repo, path, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.files, repo+" "+path)
	return r.no
}

func (r *aRepository) says(repo string) (string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.files[repo+" "+WhoFile], r.commits
}

func until(t *testing.T, what string, is func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !is(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it did not come to this: " + what)
		}
	}
}

// What holds in a project lies in its repository: as soon as a person has set something, and no longer than that.
func TestTheRulesLieInTheRepository(t *testing.T) {
	b, _ := open(t)
	git := &aRepository{files: map[string]string{}}
	crew := Crew{{ID: "a1", Name: "lead", Roles: []string{"tech-lead"}, Leads: true}, {ID: "a2", Name: "eyes", Roles: []string{"code-reviewer"}}}
	f := (&Files{
		Book: b, Projects: func() []string { return []string{"shop", "bank", "notes"} },
		Repo: func(project string) string { return map[string]string{"shop": "git/shop", "bank": "git/bank"}[project] },
		Crew: func(project string) Crew {
			if project == "shop" {
				return crew
			}
			return nil
		},
		Roles: func() []Column {
			return []Column{{ID: "tech-lead", Name: "Tech Lead"}, {ID: "code-reviewer", Name: "Code | Reviewer"}, {ID: "nobody", Name: "Nobody"}}
		},
		Skills: func() map[string]string { return map[string]string{"tdd": "Tests first"} },
		Set:    git.Set, Remove: git.Remove, Refused: func(err error) string {
			return map[bool]string{true: "It wants a pull request."}[err.Error() == "pull"]
		},
		Wait: 20 * time.Millisecond,
	}).Open()
	ctx, stop := context.WithCancel(t.Context())
	over := make(chan struct{})
	go func() { f.Run(ctx); close(over) }()
	defer func() { stop(); <-over }()

	give(t, b, "shop", crew, MergeIt, "a2", Both, "")
	until(t, "the file of the shop", func() bool { says, _ := git.says("git/shop"); return says != "" })
	says, _ := git.says("git/shop")
	for _, want := range []string{"| Work | You | Tech Lead | Code / Reviewer |\n", "| Merge it |  | AR | C |\n", "- Merge it: eyes does it and has the last word.\n", "changes nothing there"} {
		if !strings.Contains(says, want) {
			t.Errorf("there is no %q in\n%s", want, says)
		}
	}
	if strings.Contains(says, "ada") || strings.Contains(says, "Nobody") {
		t.Errorf("it names who has set it, or a role without a part:\n%s", says)
	}
	if is := f.Of("shop", WhoFile); is.Why != "" || is.At.IsZero() && !is.Waits || is.Path != WhoFile {
		t.Errorf("%+v", is)
	}
	if says, _ := git.says("git/bank"); says != "" {
		t.Errorf("nothing was set for the bank, and there lies\n%s", says)
	}

	// For all: then it holds in the bank too. A project without a repository says so.
	give(t, b, "", nil, MergeIt, "code-reviewer", Both, "")
	until(t, "the file of the bank", func() bool {
		says, _ := git.says("git/bank")
		return strings.Contains(says, "| Merge it |  | **R** | **AR** |")
	})
	until(t, "what is said about the notes", func() bool { return strings.Contains(f.Of("notes", WhoFile).Why, "no repository") })

	// Nothing is set any more: the files go.
	back(t, b, "", nil, "", "")
	until(t, "the bank without a file", func() bool { says, _ := git.says("git/bank"); return says == "" })
	until(t, "the file of the shop stays", func() bool { return !f.Of("shop", WhoFile).Waits })
	if says, _ := git.says("git/shop"); says == "" {
		t.Error("the shop has a rule of its own, and its file is gone")
	}
	back(t, b, "shop", crew, "", "")
	until(t, "the shop without a file", func() bool { says, _ := git.says("git/shop"); return says == "" })

	// A refusal is said, and a server that is not there is asked again.
	for no, want := range map[string]string{"pull": "pull request", "gone": "tries it again"} {
		git.mu.Lock()
		git.no = errors.New(no)
		git.mu.Unlock()
		give(t, b, "shop", crew, "shape", "a2", map[string]string{"pull": Does, "gone": Asked}[no], "")
		until(t, want, func() bool { return strings.Contains(f.Of("shop", WhoFile).Why, want) })
		if waits := f.Of("shop", WhoFile).Waits; waits != (no == "gone") {
			t.Errorf("%s: it waits %v", no, waits)
		}
	}
}

// So do the limits and the texts: a project has a file with what differs there, whoever it was set for, and no longer than it differs.
func TestTheLimitsAndTheTextsLieInTheRepository(t *testing.T) {
	b, _ := open(t)
	git := &aRepository{files: map[string]string{}}
	f := (&Files{
		Book: b, Projects: func() []string { return []string{"shop", "bank"} }, Repo: func(project string) string { return "git/" + project },
		Crew: func(string) Crew { return nil }, Roles: func() []Column { return nil }, Skills: func() map[string]string { return nil },
		Set: git.Set, Remove: git.Remove, Refused: func(error) string { return "" }, Wait: 20 * time.Millisecond,
	}).Open()
	ctx, stop := context.WithCancel(t.Context())
	over := make(chan struct{})
	go func() { f.Run(ctx); close(over) }()
	defer func() { stop(); <-over }()
	lies := func(project, path string) string {
		git.mu.Lock()
		defer git.mu.Unlock()
		return git.files["git/"+project+" "+path]
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	must(b.ChangeLimit(ctx, "p-ben", "shop", string(limits.RedChecks), 2, false))
	must(b.ChangeLimit(ctx, "p-ben", "", string(limits.LessonsGiven), 4, false))
	must(b.ChangeText(ctx, "p-ben", "shop", string(texts.Project), "We sell bread.\n\n# Prices\nThey are in cents."))
	until(t, "both files of the shop", func() bool {
		return strings.Contains(lies("shop", LimitsFile), "| Lessons that come with one ticket | 4 lessons | 5 lessons |\n") && lies("shop", TextsFile) != ""
	})
	if says := lies("shop", LimitsFile); !strings.Contains(says, "| Red checks in a row before a ticket stands still | 2 times | 3 times |\n") || strings.Count(says, "\n| ") != 3 || strings.Contains(says, "p-ben") {
		t.Errorf("the limits of the shop:\n%s", says)
	}
	if says := lies("shop", TextsFile); !strings.Contains(says, "> We sell bread.\n>\n> # Prices\n> They are in cents.\n") || strings.Count(says, "\n## ") != 1 {
		t.Errorf("the texts of the shop:\n%s", says)
	}
	until(t, "what holds for all in the bank", func() bool { return strings.Contains(lies("bank", LimitsFile), "4 lessons") })
	if says := lies("bank", LimitsFile); strings.Contains(says, "Red checks") || lies("bank", TextsFile) != "" {
		t.Errorf("the bank has what was set for the shop:\n%s", says)
	}

	must(b.LimitBack(ctx, "p-ben", "", string(limits.LessonsGiven), true))
	must(b.TextBack(ctx, "p-ben", "shop", string(texts.Project)))
	until(t, "all as shipped but one", func() bool {
		return lies("bank", LimitsFile) == "" && lies("shop", TextsFile) == "" && !strings.Contains(lies("shop", LimitsFile), "lessons")
	})
	if !strings.Contains(lies("shop", LimitsFile), "2 times") {
		t.Error("the limit of the shop is gone with that for all")
	}
}
