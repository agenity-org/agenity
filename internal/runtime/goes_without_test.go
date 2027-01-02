package runtime

import (
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/stores"
)

// A person says it of a project, and the memory knows the repositories.
func TestWhichRepositoriesGoWithoutTheMeaning(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	book, err := rules.Open(t.Context(), noRows{})
	if err != nil {
		t.Fatal(err)
	}
	r.KeepRules(book)
	comes := func(name, project, repo string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.desired["id-"+name] = &desired{id: "id-" + name, repo: &repo, spec: SpawnSpec{Name: name, Team: project, Role: RoleWorker}}
	}
	lets := func(project, by string) {
		t.Helper()
		if err := book.LetDo(t.Context(), "anna", project, connectors.Meaning, by); err != nil {
			t.Fatal(err)
		}
	}
	want := func(want stores.Without) {
		t.Helper()
		if now := r.Stores(); !now.WithoutMeaning.Is(want) || !now.WithoutRelations.Is(stores.Without{}) {
			t.Errorf("without the meaning: %+v, want %+v, and without the relations %+v", now.WithoutMeaning, want, now.WithoutRelations)
		}
	}
	const shop, mill = "https://git.example.org/crew/shop", "https://git.example.org/crew/mill"
	comes("mira", "shop", "git@git.example.org:crew/shop.git")
	comes("omar", "shop", shop)
	comes("noor", "mill", mill)
	want(stores.Without{})
	lets("", builtin.Nobody)
	want(stores.Without{}) // then nobody does it at all
	lets("", "")
	lets("shop", builtin.Nobody)
	want(stores.Without{Projects: []string{shop}})

	lets("farm", builtin.Nobody) // it has no agent, so nobody knows its repository
	without := stores.Without{Projects: []string{shop}, Unknown: true, Others: []string{mill}}
	want(without)
	if stays := []string{shop, mill, "https://git.example.org/crew/farm"}; !slices.Equal(slices.DeleteFunc(stays, func(p string) bool { return !without.Stays(p) }), []string{shop, "https://git.example.org/crew/farm"}) {
		t.Error("another one stays")
	}
	comes("lina", "farm", "https://git.example.org/crew/farm")
	want(stores.Without{Projects: []string{"https://git.example.org/crew/farm", shop}})
	lets("farm", "")
	lets("shop", "")
	want(stores.Without{})
}
