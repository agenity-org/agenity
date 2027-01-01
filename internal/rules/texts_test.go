package rules

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/texts"
)

// A text is as Agenity brings it until a person writes another one: that of a project comes first, then that for all.
func TestATextHoldsWhereAPersonHasWrittenIt(t *testing.T) {
	ctx := t.Context()
	b, repo := open(t)
	if b.Text("shop", texts.Builder) != texts.Builder.Shipped() || (*Book)(nil).Text("shop", texts.Builder) != texts.Builder.Shipped() || len((*Book)(nil).Texts("")) == 0 {
		t.Error("it is not as shipped")
	}
	well(t, b.ChangeText(ctx, "p-ben", "", "builder", "Build {number}.\r\nSlowly.\n\n"))
	well(t, b.ChangeText(ctx, "p-ada", "shop", "builder", "Build {number} fast."))
	again, err := Open(ctx, repo)
	well(t, err)
	for _, book := range []*Book{b, again} {
		for project, want := range map[string]string{"": "Build {number}.\nSlowly.", "desk": "Build {number}.\nSlowly.", "shop": "Build {number} fast."} {
			if got := book.Text(project, texts.Builder); got != want {
				t.Errorf("%q has %q", project, got)
			}
		}
	}
	shop, desk := textOf(t, b, "shop", texts.Builder), textOf(t, b, "desk", texts.Builder)
	if shop.Set == nil || shop.Set.Base != "Build {number}.\nSlowly." || shop.Set.By != "p-ada" || shop.Org != nil || desk.Set != nil || desk.Org == nil || desk.Org.By != "p-ben" {
		t.Errorf("who has written it: in the shop %+v, for the desk %+v", shop, desk)
	}

	// What holds without the change is going back, and the same once more is no change.
	well(t, b.ChangeText(ctx, "p-ada", "shop", "builder", "Build {number}.\nSlowly."))
	well(t, b.ChangeText(ctx, "p-ada", "desk", "builder", "Build {number}.\nSlowly.\n"))
	if len(repo.rows) != 1 {
		t.Errorf("%d rules are kept", len(repo.rows))
	}

	refused(t, b.ChangeText(ctx, "p-ben", "", "builder", "Build it."), "{number}")
	refused(t, b.ChangeText(ctx, "p-ben", "", "builder", ""), "says nothing")
	refused(t, b.ChangeText(ctx, "p-ben", "", "lead", "{goal}"+strings.Repeat("x", 12_000)), "room for 12000")
	refused(t, b.ChangeText(ctx, "p-ben", "", "luck", "Be lucky."), "no such text")
	refused(t, b.ChangeText(ctx, "p-ben", "shop", "place", "We speak English."), "for all projects")
	refused(t, b.ChangeText(ctx, "p-ben", "", "project", "Be kind."), "Choose the project")
	refused(t, b.TextBack(ctx, "p-ben", "shop", "builder"), "not changed here")

	well(t, b.ChangeText(ctx, "p-ben", "", "place", "We speak English."))
	well(t, b.ChangeText(ctx, "p-ben", "shop", "project", "Be kind."))
	if b.Text("shop", texts.Place) != "We speak English." || b.Text("shop", texts.Project) != "Be kind." || b.Text("desk", texts.Project) != "" {
		t.Error("the one about the place, or of a project, is at another place")
	}
	well(t, b.TextBack(ctx, "p-ben", "", ""))
	if b.Text("", texts.Builder) != texts.Builder.Shipped() || b.Text("", texts.Place) != "" || b.Text("shop", texts.Project) != "Be kind." {
		t.Errorf("all for all went back, and %d rules are left", len(repo.rows))
	}
}

// What was written at another place before this step holds on, and only where nobody has written it here.
func TestATextOfBeforeIsTakenOver(t *testing.T) {
	ctx := t.Context()
	b, repo := open(t)
	long := strings.Repeat("Be kind. ", 1000)
	well(t, b.TakesText(ctx, "shop", texts.Project, long))
	well(t, b.TakesText(ctx, "shop", texts.Project, "Be quick."))
	well(t, b.TakesText(ctx, "", texts.Place, " \n"))
	if got := b.Text("shop", texts.Project); got != strings.TrimSpace(long) || len(repo.rows) != 1 {
		t.Errorf("%d rules, and the shop has %d letters", len(repo.rows), len(got))
	}
	if one := textOf(t, b, "shop", texts.Project); one.Set == nil || one.Set.By != "" {
		t.Errorf("somebody is named for it: %+v", one.Set)
	}
}

// The file in a project has what is not as shipped, word for word, and apart from its own headings.
func TestTheTextsOfAProjectToRead(t *testing.T) {
	b, _ := open(t)
	well(t, b.ChangeText(t.Context(), "p-ada", "shop", "builder", "## Build\n\nTicket {number}."))
	says := b.TextsText("shop")
	if !strings.Contains(says, "## For a builder\n\nWhoever builds a ticket, with its first page.\n\n> ## Build\n>\n> Ticket {number}.\n") {
		t.Errorf("it says\n%s", says)
	}
	if strings.Contains(says, "For a tester") || strings.Contains(says, "ada") {
		t.Errorf("it names who has written it, or what is as shipped:\n%s", says)
	}
}

func textOf(t *testing.T, b *Book, project string, id texts.ID) TextIn {
	t.Helper()
	for _, one := range b.Texts(project) {
		if one.ID == id {
			return one
		}
	}
	t.Fatalf("there is no text %s", id)
	return TextIn{}
}
