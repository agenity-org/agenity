package memory

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence"
)

func TestWhereTheCodeOfATicketIs(t *testing.T) { inBoth(t, whereTheCodeIs) }

func whereTheCodeIs(t *testing.T, store persistence.Store) {
	const project = "https://git.example.org/ada/app"
	r, files := newRepo(t), map[string]string{
		"internal/door/hinge.go":  "package door\n\n// The hinge squeaks.\nfunc openDoor() {}\n",
		"internal/door/bell.go":   "package door\n\nfunc ring() {}\n// a door\n",
		"web/Door.svelte":         "<p>The door</p>\n",
		"docs/hinge.md":           "The hinge of the door squeaks: openDoor.\n",
		"node_modules/x/hinge.js": "openDoor hinge squeaks door\n",
		"package-lock.json":       "openDoor hinge squeaks door\n",
		"a.bin":                   "hinge door openDoor\x00\x01",
	}
	for i := range 30 {
		files[fmt.Sprintf("internal/x%d.go", i)] = "package x\n\n// the door\n"
	}
	r.commit("feat: the door (#7)", files)
	r.commit("fix: the hinge, Refs #7", map[string]string{"internal/door/hinge.go": "package door\n\nfunc openDoor() {}\n"})
	r.commit("fix: something else, Refs #77", map[string]string{"internal/x1.go": "package x\n"})
	r.commit("docs: a word, #7", map[string]string{"internal/door/hinge.go": "package door\n\n// The hinge squeaks.\nfunc openDoor() {}\n"})
	k := keeper(store, map[string]*repo{project: r})

	if _, err := k.Code(t.Context(), project, "the door", 5); !errors.Is(err, ErrNotRead) {
		t.Errorf("before it was read: %v", err)
	}
	k.mustRead(t, project)
	all, err := k.Code(t.Context(), project, "The hinge of the door squeaks when openDoor is called", 2)
	if err != nil || len(all) != 1 && len(all) != 2 || all[0] != (CodeFile{"internal/door/hinge.go", 4}) {
		t.Errorf("%+v, %v", all, err)
	}
	for _, c := range all {
		if strings.HasSuffix(c.Name, ".md") || strings.Contains(c.Name, "node_modules") || strings.Contains(c.Name, "lock") || c.Name == "a.bin" {
			t.Errorf("%s is no code of the project", c.Name)
		}
	}
	for _, words := range []string{"", "Something that nobody has written: Zeppelin", "--help -e door", "$(touch x) `id`"} {
		if all, err := k.Code(t.Context(), project, words, 5); err != nil || len(all) != 0 {
			t.Errorf("%q: %+v, %v", words, all, err)
		}
	}
	if got := codeWords("Please give the ticket of write_ticket to somebody, with openDoor and GitHub"); !slices.Equal(got[:3], []string{"write_ticket", "openDoor", "GitHub"}) {
		t.Errorf("the words are %q", got)
	}

	for name, want := range map[string]bool{"openDoor": true, "opendoor": false, "hinge.go": true, "internal/door/hinge.go": true, "inge.go": false, "The door</p>": true, "hinge.md": false, "hinge.js": false, "-e": false, "Zeppelin": false} {
		if is, err := k.Named(t.Context(), project, []string{"Nowhere", name}); err != nil || is != want {
			t.Errorf("%q is there: %v, %v", name, is, err)
		}
	}
	r.commit("test: it came a moment ago", map[string]string{"internal/door/door_test.go": "package door\n\nfunc TestZeppelin() {}\n"})
	if is, err := k.Named(t.Context(), project, []string{"TestZeppelin"}); err != nil || !is {
		t.Errorf("what came a moment ago is not there: %v, %v", is, err)
	}
	if _, err := k.Named(t.Context(), "https://git.example.org/ada/other", []string{"openDoor"}); err == nil {
		t.Error("a repository that cannot be read says that something is not there")
	}

	changed, added, removed, err := k.Changed(t.Context(), project, 7)
	if err != nil || changed != len(files) || removed != 1 || added < len(files) {
		t.Errorf("#7 has changed %d files, +%d -%d, %v", changed, added, removed, err)
	}
	if changed, _, _, err := k.Changed(t.Context(), project, 9); err != nil || changed != 0 {
		t.Errorf("#9 has changed %d files, %v", changed, err)
	}
}

// A ticket names files as somebody writes them, and those count that the project has.
func TestTheFilesThatATextNames(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("feat: begin", decided)
		k := keeper(store, map[string]*repo{shop: r})
		who := Reader{Project: shop}
		if got := k.FilesIn(who, "docs/how.md", 9); len(got) != 0 || len(k.Has(who, "docs/how.md")) != 0 {
			t.Errorf("before anybody has read it: %v", got)
		}
		k.mustRead(t, shop)
		const text = "Read docs/how.md and [the colours](docs/adr/0002-colours.md). `internal/order/write.go:2-3` has it, docs/how.md as well, and not internal/none.go."
		got := k.FilesIn(who, text, 9)
		if want := []string{"docs/how.md", "docs/adr/0002-colours.md", "internal/order/write.go"}; !slices.Equal(got, want) {
			t.Errorf("it names %v, and not %v", got, want)
		}
		if got := k.FilesIn(who, text, 2); len(got) != 2 {
			t.Errorf("at most two: %v", got)
		}
		if got := k.Has(who, "AGENTS.md", "docs/how.md"); !slices.Equal(got, []string{"docs/how.md"}) {
			t.Errorf("it has %v", got)
		}
	})
}
