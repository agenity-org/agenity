package rules

import (
	"slices"
	"strings"
	"testing"
)

// Few changes are read a second time, and a person says which: by the labels of a ticket and by the paths that it touches.
func TestWhatIsReadASecondTimeIsARuleThatAPersonChanges(t *testing.T) {
	ctx := t.Context()
	b, repo := open(t)
	for _, one := range []struct {
		why           string
		labels, files []string
	}{
		{"", nil, nil},
		{"", []string{"bug", "colour"}, []string{"web/src/Page.svelte", "internal/author/author.go", "docs/payments.md"}},
		{"it has the label “security”", []string{"bug", "Security"}, nil},
		{"it changes internal/auth/login.go", nil, []string{"README.md", "internal/auth/login.go"}},
		{"it changes db/Migrations/0007_add.sql", nil, []string{"db/Migrations/0007_add.sql"}},
	} {
		if why := b.IsCostly("shop", one.labels, one.files); why != one.why {
			t.Errorf("%v %v: %q and not %q", one.labels, one.files, why, one.why)
		}
	}
	if (*Book)(nil).IsCostly("shop", []string{"payments"}, nil) == "" {
		t.Error("without a book the shipped lists do not hold")
	}

	// For all, then for one project: the nearest holds, and each goes back to what holds without it.
	well(t, b.ChangeCostly(ctx, "p-ben", "", ByPath, []string{" src/keys/** ", "*.sql", "", "*.SQL"}))
	well(t, b.ChangeCostly(ctx, "p-ben", "shop", ByPath, []string{"money/"}))
	if is := b.Costly("shop")[1]; !slices.Equal(is.Is, []string{"money/"}) || !slices.Equal(is.Base, []string{"src/keys/**", "*.sql"}) || is.Own == nil || is.Own.By != "p-ben" {
		t.Errorf("in the shop it is %+v", is)
	}
	if is := b.Costly("blog")[1]; !slices.Equal(is.Is, []string{"src/keys/**", "*.sql"}) || is.Own != nil {
		t.Errorf("in another project it is %+v", is)
	}
	if is := b.Costly("")[1]; !slices.Equal(is.Is, []string{"src/keys/**", "*.sql"}) || !slices.Equal(is.Base, shippedCostly[1].Is) || is.Own == nil {
		t.Errorf("in all projects it is %+v", is)
	}
	if b.IsCostly("blog", nil, []string{"lib/src/keys/a.go"}) != "" || b.IsCostly("blog", nil, []string{"src/keys/deep/a.go"}) == "" || b.IsCostly("blog", nil, []string{"a/b/c.sql"}) == "" {
		t.Error("the paths of all projects are read wrongly")
	}
	if text := b.Table("shop", nil, nil); !strings.Contains(text, "## What is read a second time") || !strings.Contains(text, "`money/`") {
		t.Errorf("the file says %s", text)
	}
	again, err := Open(ctx, repo)
	if well(t, err); !slices.Equal(again.Costly("shop")[1].Is, []string{"money/"}) {
		t.Error("it is not there after a restart")
	}
	well(t, b.ChangeCostly(ctx, "p-ben", "shop", ByPath, []string{"src/keys/**", "*.sql"}))
	well(t, b.ChangeCostly(ctx, "p-ben", "", ByPath, shippedCostly[1].Is))
	if len(repo.rows) != 0 {
		t.Errorf("all went back, and there is %v", repo.rows)
	}

	// With two empty lists nobody reads.
	well(t, b.ChangeCostly(ctx, "p-ben", "shop", ByLabel, nil))
	well(t, b.ChangeCostly(ctx, "p-ben", "shop", ByPath, []string{" "}))
	if why := b.IsCostly("shop", []string{"security"}, []string{"auth/a.go"}); why != "" {
		t.Errorf("with empty lists it is read because %s", why)
	}
	for _, all := range []string{"*", "**", "/", "**/*", "./"} {
		refused(t, b.ChangeCostly(ctx, "p-ben", "shop", ByPath, []string{all}), "every file")
	}
	refused(t, b.ChangeCostly(ctx, "p-ben", "shop", "moods", nil), "no such list")
	refused(t, b.ChangeCostly(ctx, "p-ben", "shop", ByLabel, []string{strings.Repeat("a", 200)}), "too long")
}
