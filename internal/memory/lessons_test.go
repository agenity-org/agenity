package memory

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Lessons as agents of this repository would have written them, by the name of their file.
var learnedHere = map[string]string{
	"sqlite-has-one-connection":      "# SQLite has one connection, so a long write holds everybody\n\nWrite in steps of forty rows. A step that took eight seconds held every page.\n\nIt rests on `internal/persistence/sqlite/store.go#L1-L3`.\n",
	"yaml-reads-no-as-false":         "# YAML reads a bare no as false\n\nThe country code of Norway became false in the chart. Put quotes around each value that is a word.\n\nIt rests on #41.\n",
	"podman-gives-the-name-late":     "# Podman gives a container its name before its address\n\nWhoever connects by name in the first second gets refused. Ask until it answers, thirty seconds at most.\n\nIt rests on #57.\n",
	"gitlab-counts-from-one-page":    "# GitLab gives twenty things and says nothing of the rest\n\nAsk with per_page=100 and follow the header x-next-page. The board showed 20 of 63 issues.\n\nIt rests on `internal/board/gitlab.go#L1-L2`.\n",
	"safari-stops-sound-without-tap": "# Safari plays no sound before the first tap\n\nCreate the AudioContext in the handler of the tap, not when the page loads. Elsewhere it works, so nobody saw it.\n\nIt rests on #88.\n",
	"a-timer-stops-in-a-closed-lid":  "# A timer stands still while the lid of the laptop is closed\n\nCompare the time of the wall clock after waking up, and do not count ticks. An agent waited nine hours for a limit of one.\n\nIt rests on `internal/runtime/used_up.go#L1-L3`.\n",
	"codex-asks-again-after-update":  "# Codex asks for trust in the folder again after each update\n\nAnswer it in the settings and not in the terminal, or the agent waits there with nobody to see it.\n\nIt rests on #93.\n",
	"turkish-i-has-two-forms":        "# The Turkish i changes when it is made small\n\nstrings.ToLower turns İ into two signs, and the length of the text is another one. Fold both sides before comparing.\n\nIt rests on `internal/memory/words.go#L1-L2`.\n",
	"playwright-waits-for-fonts":     "# A picture taken before the fonts are loaded has other widths\n\nWait for document.fonts.ready before each screenshot, or it differs from machine to machine.\n\nIt rests on #101.\n",
	"kubelet-counts-cache-as-memory": "# The kubelet counts the page cache as memory of the pod\n\nA pod that reads a large repository is evicted although its processes are small. Give it a limit above the size of the clone.\n\nIt rests on #112.\n",
	"webhooks-come-twice":            "# A webhook of the Git server can come twice\n\nKeep the delivery id, and do nothing the second time. A comment was written double.\n\nIt rests on #120.\n",
	"release-needs-a-clean-tree":     "# goreleaser refuses a tree with new files\n\nTests must not write into the source. It is noticed only after the tag, when it is too late.\n\nIt rests on `.github/workflows/release.yml#L1-L2`.\n",
}

// Tickets, and the lesson that whoever gets them should have read. "" is none.
var (
	fitsWhileBuilding = map[string]string{
		"Fill the index of a new project faster\n\nThe first reading writes 5,000 documents. While it runs every page waits for SQLite.":                 "sqlite-has-one-connection",
		"The board of a GitLab project misses issues\n\nSomebody has 80 issues and sees some of them.":                                                   "gitlab-counts-from-one-page",
		"Agenity speaks its answers on an iPhone\n\nIn Safari the voice is silent until somebody has tapped twice.":                                      "safari-stops-sound-without-tap",
		"Compare the pictures of the page in the workflow\n\nEach screenshot is compared with the one before. They differ by a few pixels in the fonts.": "playwright-waits-for-fonts",
		"A chart value for the country of an installation\n\nTwo letters, written into values.yaml. The country goes into the page.":                     "yaml-reads-no-as-false",
		"Change internal/runtime/used_up.go so that it says when the limit ends":                                                                         "a-timer-stops-in-a-closed-lid",
		"Make the heading of the page Home larger\n\nOn a phone it is too small.":                                                                        "",
		"Say in the README how to install Agenity on Windows":                                                                                            "",
		"A person can give a project another name\n\nThe name stands on the page Projects and in the title.":                                             "",
		"Show who has built a ticket and who has reviewed it":                                                                                            "",
	}
	fitsWrittenLast = map[string]string{
		"Pods are evicted while they clone\n\nAn agent with the big repository disappears after four minutes. The kubelet says that memory is short.": "kubelet-counts-cache-as-memory",
		"The same comment stands twice under a ticket\n\nIt happens when the Git server calls our webhook again after a timeout.":                     "webhooks-come-twice",
		"Search finds İstanbul when somebody writes istanbul\n\nTurkish names are not found in small letters.":                                        "turkish-i-has-two-forms",
		"Start the database of a test in a container with podman\n\nThe test connects by the name of the container right after the start.":            "podman-gives-the-name-late",
		"Update Codex to the newest version\n\nThe image has an old one.":                                                                             "codex-asks-again-after-update",
		"The release of last night has no files\n\ngoreleaser broke off after the tag.":                                                               "release-needs-a-clean-tree",
		"An agent sleeps until its limit ends, also when the laptop was closed in between":                                                            "a-timer-stops-in-a-closed-lid",
		"Fetch the merge requests of GitLab for the page State\n\nAll of the last 90 days.":                                                           "gitlab-counts-from-one-page",
		"A sentence in the memory of a person can be changed on the phone":                                                                            "",
		"The colours of the page follow the system, light or dark":                                                                                    "",
		"Say how much a ticket has cost, in tokens":                                                                                                   "",
		"Two agents talk about the same ticket and nobody decides\n\nThe lead has the last word after three messages.":                                "",
		"Keep a drawing that an agent has shown for the project":                                                                                      "",
		"Export the board as a table for a spreadsheet":                                                                                               "",
		"A new role for whoever writes the documentation":                                                                                             "",
		"The person can stop all agents of a project with one press":                                                                                  "",
	}
	fitsAfterTheLimit = map[string]string{
		"Set memory limits for the pods of agents\n\nToday they have none, and one agent can take the whole node.":              "kubelet-counts-cache-as-memory",
		"A short sound when an agent has a question\n\nIt plays also when the page is open in another tab.":                     "safari-stops-sound-without-tap",
		"Take the pictures for the documentation by a script\n\nPlaywright opens each page and makes a screenshot.":             "playwright-waits-for-fonts",
		"Move the answers of all agents into one table of SQLite\n\nA migration copies the old rows.":                           "sqlite-has-one-connection",
		"Listen to the Git server and do not ask it every minute\n\nIt sends a webhook for each push and each comment.":         "webhooks-come-twice",
		"Read names of teams from a YAML file\n\nA team can be called on, off or no.":                                           "yaml-reads-no-as-false",
		"The time until the limit of a plan ends is wrong in the morning\n\nThe laptop slept, and the timer shows eight hours.": "a-timer-stops-in-a-closed-lid",
		"Tell a new agent who the others in its team are":                                                                       "",
		"The burn-down begins at the first day of the sprint":                                                                   "",
		"A person signs in with a second account of the same Git server":                                                        "",
		"The page Library shows how two documents belong together":                                                              "",
		"Name the version of Agenity in the corner of the page":                                                                 "",
		"Let the lead ask a reviewer of another maker":                                                                          "",
		"Somebody can listen to the last answer again":                                                                          "",
	}
	fitsInABigProject = map[string]string{ // written before the weights were made the same for projects of every size
		"Read all files of a customer's repository into the memory of a pod\n\nThe pod is evicted in the night, and nobody knows why.": "kubelet-counts-cache-as-memory",
		"Keep the usage of each agent in SQLite, second by second\n\nThe charts need it.":                                              "sqlite-has-one-connection",
		"Say good morning aloud when somebody opens the page in Safari":                                                                "safari-stops-sound-without-tap",
		"Agents on Codex stand still after the update of last night\n\nTheir terminals wait for an answer.":                            "codex-asks-again-after-update",
		"Show the labels of a GitLab project as filters\n\nSome have more than a hundred labels.":                                      "gitlab-counts-from-one-page",
		"Sort the names of people without looking at large and small letters\n\nOne of our customers is in Ankara and writes Turkish.": "turkish-i-has-two-forms",
		"A pull request gets two reviews from one webhook":                                                                             "webhooks-come-twice",
		"Take the list of countries from a YAML file into the chart":                                                                   "yaml-reads-no-as-false",
		"Make the release of a hotfix without waiting for the tests\n\ngoreleaser runs by hand then.":                                  "release-needs-a-clean-tree",
		"Compare how wide the heading is in a picture before and after\n\nPlaywright takes a screenshot with the new fonts.":           "playwright-waits-for-fonts",
		"A reminder after eight hours, also on a laptop\n\nA timer in the daemon rings it.":                                            "a-timer-stops-in-a-closed-lid",
		"Connect the test database by its name\n\nPodman starts it a moment before.":                                                   "podman-gives-the-name-late",
		"Put the number of open questions into the title of the browser":                                                               "",
		"An agent can hand a picture to another one":                                                                                   "",
		"Choose which model writes the summary of a meeting":                                                                           "",
		"The list of projects can be sorted by the last message":                                                                       "",
		"Say on the first page what was released this week":                                                                            "",
		"A person can leave a project by themselves":                                                                                   "",
		"The board shows tickets without points in a column of their own":                                                              "",
		"Write the docs of the API from the code":                                                                                      "",
		"Ask before an agent deletes a branch":                                                                                         "",
		"Show the time of a message in the zone of the person":                                                                         "",
		"A tablet has room for the chat beside the board":                                                                              "",
		"Let a person choose larger letters for all pages":                                                                             "",
	}
)

// The lessons lie among texts that stay as they are, and among four times as many of them: a project that writes more does not
// lose its lessons by that.
func TestLessonsThatFitATicket(t *testing.T) {
	for size, copies := range map[string]int{"49 records": 1, "196 records": 4} {
		t.Run(size, func(t *testing.T) { lessonsFit(t, copies) })
	}
}

func lessonsFit(t *testing.T, copies int) {
	files := map[string]string{
		"internal/persistence/sqlite/store.go": "package sqlite\n\n// one connection\n", "internal/board/gitlab.go": "package board\n\n// pages\n",
		"internal/runtime/used_up.go": "package runtime\n\n// limits\n", "internal/memory/words.go": "package memory\n\n// words\n", ".github/workflows/release.yml": "name: release\non: push\n",
	}
	for name, text := range ourDecisions(t) {
		for n := range copies {
			files[strings.Replace(name, ".md", fmt.Sprintf("-%d.md", n), 1)] = text
		}
	}
	for name, text := range learnedHere {
		files["docs/lessons/"+name+".md"] = text
	}
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("docs: decisions and lessons", files)
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		who := Reader{Project: shop}
		for name, tickets := range map[string]map[string]string{"while building": fitsWhileBuilding, "written last": fitsWrittenLast, "after the limit": fitsAfterTheLimit, "in a big project": fitsInABigProject} {
			first, wanted, wrong := 0, 0, 0
			for ticket, want := range tickets {
				got, err := k.LessonsFor(t.Context(), who, ticket, 5)
				if err != nil {
					t.Fatal(err)
				}
				var names []string
				for _, l := range got {
					names = append(names, strings.TrimSuffix(filepath.Base(strings.SplitN(l.ID, "@", 2)[0]), ".md"))
				}
				title, _, _ := strings.Cut(ticket, "\n")
				if want != "" {
					wanted++
				}
				switch {
				case want != "" && len(names) > 0 && names[0] == want:
					first++
				case want != "":
					t.Logf("%s: %q gets %v and not %s", name, title, names, want)
				}
				if i := slices.Index(names, want); len(names) > 0 && (i < 0 || len(names) > 1) {
					wrong += len(names)
					if i >= 0 {
						wrong--
					}
					t.Logf("%s: %q gets %v, by %v", name, title, names, got[0].Fits)
				}
			}
			t.Logf("%s: %d of %d tickets get their lesson first, and %d lessons that do not fit went with %d tickets", name, first, wanted, wrong, len(tickets))
			if first*100 < wanted*75 || wrong*4 > len(tickets) {
				t.Errorf("%s: %d of %d, %d wrong", name, first, wanted, wrong)
			}
		}
	})
}
