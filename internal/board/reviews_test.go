package board

import (
	"fmt"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The word of a person counts for the commit that they have seen. That of whoever opened it does not, nor that of a login that agents have, nor
// that of somebody who may not write there.
func TestWhoseReviewCounts(t *testing.T) {
	type said struct {
		by, state string
		stranger  bool
	}
	for _, kind := range []string{"github", "gitea"} {
		no := map[string]string{"github": "CHANGES_REQUESTED", "gitea": "REQUEST_CHANGES"}[kind]
		for name, c := range map[string]struct {
			all  []said
			want string
		}{
			"nobody":                     {nil, ""},
			"somebody else":              {[]said{{by: "eve", state: "APPROVED"}}, "eve true"},
			"a remark":                   {[]said{{by: "eve", state: "COMMENTED"}, {by: "eve", state: "COMMENT"}}, ""},
			"a remark after a yes":       {[]said{{by: "eve", state: "APPROVED"}, {by: "eve", state: "COMMENTED"}}, "eve true"},
			"its author":                 {[]said{{by: "ada", state: "APPROVED"}}, ""},
			"a login of agents":          {[]said{{by: "Robot", state: "APPROVED"}}, ""},
			"who may not write":          {[]said{{by: "eve", state: "APPROVED", stranger: true}, {by: "mia", state: no, stranger: true}}, ""},
			"changes wanted":             {[]said{{by: "eve", state: no}}, "eve false"},
			"one wants them, one not":    {[]said{{by: "eve", state: no}, {by: "mia", state: "APPROVED"}}, "eve false"},
			"the last word of the same":  {[]said{{by: "eve", state: no}, {by: "eve", state: "APPROVED"}}, "eve true"},
			"the word was taken back":    {[]said{{by: "eve", state: "APPROVED"}, {by: "eve", state: "DISMISSED"}}, ""},
			"somebody else has said yes": {[]said{{by: "eve", state: "DISMISSED"}, {by: "mia", state: "APPROVED"}}, "mia true"},
		} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				h := boardtest.New(t, kind)
				b, err := Open(connected(t, runtime.GitProvider{Kind: runtime.GitProviderKind(kind), RepoURL: h.URL, Token: h.Token, Login: "robot"}), h.Repo())
				if err != nil {
					t.Fatal(err)
				}
				n := h.Offered(1, false)
				for _, one := range c.all {
					h.Review(n, one.by, one.state, " Look. ", one.stranger)
				}
				commit := h.SeePull(n).Commit
				is, there, err := b.Review(t.Context(), n, "ada", commit)
				got := ""
				if there {
					got = fmt.Sprintf("%s %v", is.By, is.Passed)
				}
				if err != nil || got != c.want || there && (is.Said != "Look." || is.At.IsZero()) {
					t.Errorf("%+v %v, %v, want %q", is, there, err, c.want)
				}
				if is, there, err := b.Review(t.Context(), n, "ada", strings.Repeat("b", 40)); there || err != nil {
					t.Errorf("for another commit: %+v, %v", is, err)
				}
			})
		}
	}
}

// The reviews of a pull request are asked for when its branch is read a second time and it has changed, and otherwise never.
func TestReviewsAreAskedForOnce(t *testing.T) {
	h := boardtest.New(t, "github")
	s := scribe(t, h, nil)
	a, b := h.Offered(1, false), h.Offered(2, false)
	commit := h.SeePull(a).Commit
	s.read()
	s.read()
	if h.SeePull(a).Looked+h.SeePull(b).Looked != 0 {
		t.Error("they are asked for though nobody reads anything a second time")
	}
	var heard []string
	s.ReadsAgain = func(_, branch string) string {
		if branch == "ticket-1-work" {
			return commit
		}
		return ""
	}
	s.Reviewed = func(_, branch, of string, is Review) {
		heard = append(heard, fmt.Sprint(branch, " ", of == commit, " ", is.By, " ", is.Passed))
	}
	s.read()
	s.read()
	s.read()
	if h.SeePull(a).Looked != 1 || h.SeePull(b).Looked != 0 || len(heard) != 0 {
		t.Errorf("asked %d and %d times, heard %q", h.SeePull(a).Looked, h.SeePull(b).Looked, heard)
	}
	h.Review(a, "eve", "APPROVED", "", false)
	s.read()
	s.read()
	if h.SeePull(a).Looked != 2 || len(heard) != 1 || heard[0] != "ticket-1-work true eve true" {
		t.Errorf("asked %d times, heard %q", h.SeePull(a).Looked, heard)
	}
}
