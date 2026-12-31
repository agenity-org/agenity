package memory

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence"
)

// The exam asks the decisions of Agenity itself, as somebody asks who was not there. The questions
// were written from the problems that the decisions solve, before the first answer was seen. With the
// first two parts the ranking was corrected. The third was written afterwards and changed nothing.
var (
	firstHalf = map[string]string{
		"Why can only Claude Code sign in to Claude?":                               "0005",
		"Why is there no number for each model that says how many skills help it?":  "0016 0004",
		"How does an agent on another computer reach its Agenity?":                  "0007",
		"Why does the container of an agent open no port?":                          "0007",
		"How many helpers may a lead start without asking?":                         "0013",
		"Why did the team templates go away?":                                       "0014",
		"What happens when a subscription has reached its limit?":                   "0010 0017",
		"When does a shift hand over to the next agent?":                            "0010",
		"Who creates the Pods on Kubernetes and why not Agenity itself?":            "0008",
		"Which Git server is there when no containers can run?":                     "0012",
		"Can a person switch the voice off?":                                        "0006",
		"Why do we not use the push service of Google or Apple?":                    "0022",
		"Why are registers better than lists in the code?":                          "0002",
		"How does Codex sign in to ChatGPT?":                                        "0021",
		"Why does the story point count not come from the tickets as they are now?": "0032",
	}
	secondHalf = map[string]string{
		"How does a phone find an Agenity at home behind a router?":        "0020",
		"What can phones reach on the second port?":                        "0023 0024",
		"Whose lead decides when several Agenities share a project?":       "0009",
		"Where does the speech recognition run?":                           "0025",
		"What does Agenity check at the end of a step?":                    "0026",
		"What if an agent forgets to commit its work?":                     "0026",
		"How does a Pod get the folder of the Claude account?":             "0027",
		"Should a lead ask the person which of three ways to take?":        "0028",
		"What does the knock marker look like?":                            "0001",
		"What may the agent above the projects do?":                        "0019",
		"Why is a chat only between a person and one agent?":               "0018",
		"Who approves a plan?":                                             "0003 0013",
		"How does git get a token that has not expired?":                   "0011",
		"What does the next agent read when it takes over?":                "0010",
		"How is it measured whether a skill still helps a model?":          "0016",
		"Why does nobody count a ticket as done only because it's closed?": "0032 0015",
	}
	third = map[string]string{
		"Who looks after the refresh token of Claude?":                       "0005",
		"Why is a phone rung without a message?":                             "0022",
		"What stops an agent on a stranger's computer from reading my keys?": "0007 0008",
		"Why can agents not create Pods themselves?":                         "0008",
		"How does the lead learn which models it can choose from?":           "0002",
		"What happens to work that has no ticket?":                           "0026",
		"Why were the phone apps written again?":                             "0020",
		"Which browsers cannot listen?":                                      "0006 0025",
		"How long does a token from the sign-in at the Git server last?":     "0011",
		"Why do projects of others need no hub any more?":                    "0024",
		"When does a skill become a burden?":                                 "0016",
		"How many questions may a lead ask at the beginning?":                "0028",
		"Why can agents of different projects not write to each other?":      "0014",
		"Is the conversation moved when another subscription takes over?":    "0010",
		"Who counts the points for the charts?":                              "0032",
		"Which rights has the program that creates the Pods in the cluster?": "0008",
	}
	// Nothing in the texts answers these. Most have words that stand there in another sense.
	notThere = []string{
		"How much does a seat of the Enterprise edition cost?", "What is our refund policy?", "Why did we choose Kafka?", "Who does the payroll?",
		"Which bank account pays the invoices?", "When is the office in Berlin open?", "How do we export the balance sheet to Excel?",
		"What did the lawyer say about the trademark?", "How are vaccines transported?", "Why did we drop support for Windows 7?",
		"What is the salary of a lead?", "Which airline do agents book?", "How long is the warranty of a phone?", "What did the customer say about the discount?",
		"How do we delete the data of a customer after a cancellation?", "Which colour has the logo of the partner?",
	}
)

func exam(t testing.TB, k *Keeper, who Reader, questions map[string]string) (first, amongFive int) {
	for question, want := range questions {
		a := k.ask(t, who, question)
		at := -1
		for i, name := range names(a.Results) {
			number, _, _ := strings.Cut(strings.TrimPrefix(name, "file:docs/adr/"), "-")
			if slices.Contains(strings.Fields(want), number) {
				at = i
				break
			}
		}
		if at == 0 {
			first++
		}
		if at >= 0 {
			amongFive++
		} else {
			t.Logf("not found: %q, wanted %s, got %v, unknown %q, near %v", question, want, names(a.Results), a.Unknown, names(a.Near))
		}
		if at > 0 {
			t.Logf("behind others: %q, wanted %s, got %v", question, want, names(a.Results))
		}
	}
	return first, amongFive
}

// ourDecisions are docs/adr as they were on 31 December 2026, packed. The exam measures the search and not our texts:
// over the texts of today a new sentence in one record moved the ranks of the others.
func ourDecisions(t *testing.T) map[string]string {
	t.Helper()
	packed, err := os.Open("testdata/decisions.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer packed.Close()
	open, err := gzip.NewReader(packed)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for all := tar.NewReader(open); ; {
		one, err := all.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if one.Typeflag != tar.TypeReg {
			continue
		}
		text, err := io.ReadAll(all)
		if err != nil {
			t.Fatal(err)
		}
		files[one.Name] = string(text)
	}
	if len(files) != 49 {
		t.Fatalf("%d decisions, want 49", len(files))
	}
	return files
}

func TestExamOverOurOwnDecisions(t *testing.T) {
	files := ourDecisions(t)
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("docs: decisions", files)
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		who := Reader{Project: shop}
		for name, questions := range map[string]map[string]string{"first": firstHalf, "second": secondHalf, "third": third} {
			first, five := exam(t, k, who, questions)
			t.Logf("%s part: %d of %d at the top, %d among five", name, first, len(questions), five)
			if five*100 < len(questions)*80 {
				t.Errorf("only %d of %d questions of the %s part lead to their decision", five, len(questions), name)
			}
		}
		wrong := 0
		for _, question := range notThere {
			if a := k.ask(t, who, question); len(a.Results) > 0 {
				wrong++
				t.Logf("a guess: %q leads to %v: %.200q", question, names(a.Results), a.Results[0].Text)
			}
		}
		t.Logf("%d of %d questions without an answer got one", wrong, len(notThere))
		if wrong > 1 {
			t.Errorf("%d of %d questions that nothing answers got an answer", wrong, len(notThere))
		}
	})
}
