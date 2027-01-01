package people

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSomebodyIsNotedBeforeTheyCome(t *testing.T) {
	dir := t.TempDir()
	p := open(t, dir, "")
	one, err := p.Prepare("  Grace   Hopper ", " grace@example.org ")
	if err != nil {
		t.Fatal(err)
	}
	for when, at := range map[string]*People{"now": p, "after a restart": open(t, dir, "")} {
		is, known := at.Get(one.ID)
		if !known || is.Name != "Grace Hopper" || is.Mail != "grace@example.org" || is.MailChecked || !is.Awaited {
			t.Errorf("%s she is %+v", when, is)
		}
		if at.IsHere(one.ID) || at.Several() || !at.Alone() || !at.Awaits(one.ID) {
			t.Errorf("%s she counts before she has come", when)
		}
		if _, err := at.Visit(one.ID); !errors.Is(err, ErrOut) {
			t.Errorf("%s somebody is taken for her: %v", when, err)
		}
		if _, has := at.ByAddress("grace@example.org"); has {
			t.Errorf("%s the address that somebody has written decides who it is", when)
		}
	}
	// Only her own link lets her in, and not somebody else.
	if err := p.LetBack(one.ID); !errors.Is(err, ErrNobody) {
		t.Errorf("somebody lets her in without a link: %v", err)
	}
	if err := p.Block(one.ID, time.Time{}); !errors.Is(err, ErrAwaited) {
		t.Errorf("she is blocked: %v", err)
	}
	code, _, err := p.Invite(one.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := p.InviteAwaited(one.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	token, id, err := p.ComeIn(code, "", "Firefox")
	if err != nil || id != one.ID {
		t.Fatalf("%q came in: %v", id, err)
	}
	for when, at := range map[string]*People{"now": p, "after a restart": open(t, dir, "")} {
		v, in := at.BySession(token)
		is, _ := at.Get(one.ID)
		if !in || v.Person != one.ID || !at.IsHere(one.ID) || !at.Several() || at.Alone() || at.Awaits(one.ID) || is.Name != "Grace Hopper" || !is.Out.IsZero() || is.Seen.IsZero() {
			t.Errorf("%s she is %+v (%v)", when, is, in)
		}
	}
	// Now somebody is her, and no link of before makes somebody else her too.
	for _, code := range []string{code, other} {
		if _, _, err := p.ComeIn(code, "", ""); !errors.Is(err, ErrLink) {
			t.Errorf("a link of before works: %v", err)
		}
	}
	for _, whom := range []string{one.ID, p.First(), ""} {
		if _, _, err := p.InviteAwaited(whom, ""); !errors.Is(err, ErrNobody) {
			t.Errorf("a link for %q, whom nobody awaits: %v", whom, err)
		}
	}
}

func TestWhatSomebodyIsCalledWhoComes(t *testing.T) {
	p := open(t, t.TempDir(), "")
	grace, err := p.Prepare("Grace", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Prepare("grace", ""); !errors.Is(err, ErrName) {
		t.Errorf("two with one name: %v", err)
	}
	for _, no := range [][2]string{{" ", ""}, {"Eve", "eve"}, {"Eve", "@example.org"}, {"Eve", "eve@example.org, dan@example.org"}, {"Eve", strings.Repeat("e", 250) + "@example.org"}} {
		if one, err := p.Prepare(no[0], no[1]); err == nil {
			t.Errorf("%q with %q is %+v", no[0], no[1], one)
		}
	}
	eve, err := p.Prepare("Eve", "")
	if err != nil {
		t.Fatal(err)
	}
	// Whoever comes may take another name, and not the one of somebody else.
	code, _, _ := p.Invite(eve.ID, "")
	if _, _, err := p.ComeIn(code, "Grace", ""); !errors.Is(err, ErrName) {
		t.Errorf("she takes the name of somebody else: %v", err)
	}
	if _, _, err := p.ComeIn(code, "Eve Online", ""); err != nil || p.NameOf(eve.ID) != "Eve Online" {
		t.Errorf("she is %q: %v", p.NameOf(eve.ID), err)
	}

	name, mail, taken, none := "Grace H.", "grace@example.org", "eve online", ""
	if err := p.Describe(grace.ID, &name, &mail); err != nil {
		t.Fatal(err)
	}
	if is, _ := p.Get(grace.ID); is.Name != name || is.Mail != mail || is.MailChecked || !is.Awaited {
		t.Errorf("she is %+v", is)
	}
	if err := p.Describe(grace.ID, &taken, nil); !errors.Is(err, ErrName) {
		t.Errorf("she gets the name of somebody else: %v", err)
	}
	if err := p.Describe(grace.ID, nil, &none); err != nil {
		t.Error(err)
	}
	if is, _ := p.Get(grace.ID); is.Name != name || is.Mail != "" {
		t.Errorf("she is %+v", is)
	}
	if err := p.Describe("p-none", &name, nil); !errors.Is(err, ErrNobody) {
		t.Errorf("somebody whom there is not: %v", err)
	}
	at, err := p.BySignIn(SignIn{Issuer: "https://idp", Subject: "dan", Name: "Dan"}, nothing)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Describe(at.Person, &name, nil); !errors.Is(err, ErrCompany) {
		t.Errorf("another name than the company says: %v", err)
	}
}

// Who was noted and never came leaves nothing: their name is free again, and their link ends.
func TestWhoNeverCameIsRemoved(t *testing.T) {
	dir := t.TempDir()
	p := open(t, dir, "")
	one, err := p.Prepare("Grace", "")
	if err != nil {
		t.Fatal(err)
	}
	code, _, _ := p.Invite(one.ID, "")
	if err := p.TakeOut(one.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.ComeIn(code, "Grace", ""); !errors.Is(err, ErrLink) {
		t.Errorf("her link goes on: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, file)); strings.Contains(string(b), "Grace") {
		t.Errorf("she stands in the file: %s", b)
	}
	if _, err := p.Prepare("Grace", ""); err != nil {
		t.Errorf("her name is not free: %v", err)
	}
}
