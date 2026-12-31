package own

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestWhatIsNeverNoted(t *testing.T) {
	for _, no := range []string{
		"The token is ghp_abcdefghij0123456789", "use sk-ant-REDACTED", "AKIAABCDEFGHIJKLMNOP", "-----BEGIN PRIVATE KEY-----",
		"My card is 4111 1111 1111 1111.", "4111-1111-1111-1111", "Pay to DE89 3704 0044 0532 0130 00", "TR330006100519786457841326",
		"Call +90 532 123 45 67 always", "My account is 12345678", "Hesap numaram 1234567", "رقم حسابي 1234567", "٤١١١ ١١١١ ١١١١ ١١١١",
		"My password is hunter2", "Password: S3cret!", "das Passwort ist geheim1", "şifrem 4711", "كلمة السر هي a1b2", "The PIN is 4711",
		"deploy with 9f86d081884c7d659a2feaa0c55ad015",
	} {
		if !Secret(no) {
			t.Errorf("%q would be noted", no)
		}
	}
	for _, yes := range []string{
		"Write amounts without cents.", "I am free from 2026-12-31 10:00.", "Never more than 1,200 letters.", "Passwords have to be long.", "Call me Leyla.",
		"Use https://git.example.org/ada/shop for that.", "Answer in Turkish, çok teşekkürler.", "اكتب المبالغ بدون فلس", "My password manager asks too often.",
		"internationalization-first", "Meetings are at 9:30, 14:00 and 17:15.",
	} {
		if Secret(yes) {
			t.Errorf("%q would not be noted", yes)
		}
	}
}

// Nobody writes a secret into it, on no way, and the disk never sees it.
func TestNoSecretIsNotedOrKept(t *testing.T) {
	_, keys := aRing()
	o := Open(t.TempDir(), []Secrets{keys})
	is := must[Thing](t)(o.Note("", Thing{Text: "Write amounts without cents."}))
	const no = "The password of the till is sunflower."
	page := func(name, text string) error {
		return o.Keep("", Thing{ID: "k", Text: "The page", Files: []File{{Name: "a.png"}, {Name: name}}}, [][]byte{[]byte(no), []byte(text)})
	}
	for what, err := range map[string]error{
		"noted":                 second(o.Note("", Thing{Text: no})),
		"noted for an agent":    second(o.Note("", Thing{Text: no, By: "a-1"})),
		"in other words":        second(o.Change("", is.ID, &[]string{no}[0], nil, nil)),
		"kept":                  o.Keep("", Thing{ID: "k", Text: "Done. " + no}, nil),
		"kept in a text":        page("a.md", "# The till\n\n"+no),
		"kept in a page":        page("a.html", "<p>The password of the till is <b>sunflower</b>.</p>"),
		"kept in its title":     page("a.html", "<title>Password: sunflower</title><p>Till</p>"),
		"kept in a <h1> of one": page("a.html", "<h1>Password: sunflower</h1><p>Till</p>"),
	} {
		if !errors.Is(err, ErrSecret) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if all := must[[]Thing](t)(o.All("")); len(all) != 1 || all[0].Text != is.Text {
		t.Errorf("there is %+v", all)
	}
	if err := page("a.md", "The password of the till is stored in the vault."); err != nil { // and what nobody can read in a picture
		t.Error(err)
	}
}

func second[T any](_ T, err error) error { return err }

// A version before has noted what is seen now. It goes at the next start, nobody finds it any more, and the message is
// marked. What the person has kept with its files is their own document and stays, but nobody finds the line in it.
func TestWhatWasNotedBeforeGoes(t *testing.T) {
	state := t.TempDir()
	_, keys := aRing()
	o := Open(state, []Secrets{keys})
	good := must[Thing](t)(o.Note("ada", Thing{Text: "Write amounts without cents."}))
	v := must[*vault](t)(o.made("ada"))
	for _, old := range []Thing{
		{ID: "s1", Kind: Said, Text: "The password of the till is sunflower.", Message: "m-1", At: time.Now()},
		{ID: "k1", Kind: Kept, Text: "The handbook. The password of the safe is lavender.", Files: []File{{Name: "a.md", Size: 60}}},
	} {
		var with [][]byte
		if old.Kind == Kept {
			with = [][]byte{[]byte("The till opens at nine.\n\nThe password of the bank is marigold.\n")}
		}
		if err := o.put(v, old, with); err != nil {
			t.Fatal(err)
		}
	}
	o = Open(state, []Secrets{keys})
	who := Who{Person: "ada"}
	if ids := o.finds(t, who, "looks as if it held a password"); !slices.Contains(ids, "s1") { // so the index is there already
		t.Fatalf("before that they find %v", ids)
	}
	if gone, err := o.Cleans([]string{"", "ada", "nobody"}); gone != 1 || err != nil {
		t.Fatalf("%d are gone, %v", gone, err)
	}
	for range 2 {
		all := must[[]Thing](t)(o.All("ada"))
		if len(all) != 2 || slices.ContainsFunc(all, func(a Thing) bool { return a.ID == "s1" }) || !slices.ContainsFunc(all, func(a Thing) bool { return a.ID == good.ID }) {
			t.Errorf("there is %+v", all)
		}
		if marked := must[map[string]bool](t)(o.Refused("ada")); !marked["m-1"] || len(marked) != 1 {
			t.Errorf("marked are %v", marked)
		}
		if marked := must[map[string]bool](t)(o.Refused("")); len(marked) != 0 {
			t.Errorf("for somebody else %v", marked)
		}
		for _, no := range []string{"sunflower", "marigold", "lavender"} {
			if ids := o.finds(t, who, no); len(ids) != 0 {
				t.Errorf("%s: found %v", no, ids)
			}
		}
		if a, b := o.finds(t, who, "looks as if it held a password"), o.finds(t, who, "when does the till open"); !slices.Equal(a, []string{"k1"}) || !slices.Equal(b, []string{"k1"}) {
			t.Errorf("found %v and %v", a, b)
		}
		o = Open(state, []Secrets{keys})
		if gone, err := o.Cleans([]string{"", "ada"}); gone != 0 || err != nil {
			t.Errorf("again %d, %v", gone, err)
		}
	}
	if _, text, err := o.File("ada", "k1", 0); err != nil || !strings.Contains(string(text), "marigold") {
		t.Errorf("their own document: %q, %v", text, err)
	}
}

func TestWhatWasRefusedGoesAlongToo(t *testing.T) {
	state := t.TempDir()
	_, keys := aRing()
	o := Open(state, []Secrets{keys})
	for i := range mostNamed + 1 {
		if err := errors.Join(o.Refuses("", fmt.Sprint("m-", i)), o.Refuses("", fmt.Sprint("m-", i))); err != nil {
			t.Fatal(err)
		}
	}
	if err := o.Settles([]string{""}, func(id string, _ time.Time) string { return cmp.Or(id, "ada") }); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		first, ada := must[map[string]bool](t)(o.Refused("")), must[map[string]bool](t)(o.Refused("ada"))
		if len(first) != 0 || len(ada) != mostNamed || ada["m-0"] || !ada["m-1"] {
			t.Errorf("the first person has %d, and she %d", len(first), len(ada))
		}
		o = Open(state, []Secrets{keys})
	}
}

func TestWhereItHolds(t *testing.T) {
	for _, yes := range []string{
		"In all my projects, short answers.", "for every project: no emojis", "Everywhere the same.", "In all projects write tests first", "I want it like that in any project",
		"In allen Projekten auf Deutsch.", "Bütün projelerde Türkçe yaz.", "her projede kısa yaz", "في كل المشاريع اكتب بالعربية", "في جميع مشاريعي",
	} {
		if !Everywhere(yes) {
			t.Errorf("%q holds in one project only", yes)
		}
	}
	for _, no := range []string{
		"Always write tests first.", "Never use red.", "This project is for everybody.", "All tickets of the project need a size.", "Projects take time.", "Every project manager gets a copy.", "",
	} {
		if Everywhere(no) {
			t.Errorf("%q holds everywhere", no)
		}
	}
}

func TestOffTheRecord(t *testing.T) {
	_, keys := aRing()
	state := t.TempDir()
	o := Open(state, []Secrets{keys})
	off := func(at time.Time) bool { t.Helper(); return must[bool](t)(o.Off("", at)) }
	before := time.Now()
	if off(before) {
		t.Error("off from the beginning")
	}
	if err := o.OffRecord("", false); err != nil { // it is not off
		t.Error(err)
	}
	time.Sleep(time.Millisecond)
	if err := errors.Join(o.OffRecord("", true), o.OffRecord("", true)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	during := time.Now()
	for range 2 {
		if off(before) || !off(during) || !off(time.Now()) {
			t.Errorf("before %v, now %v", off(before), off(during))
		}
		if is, err := o.Off("bob", during); is || err != nil {
			t.Errorf("for somebody else: %v, %v", is, err)
		}
		o = Open(state, []Secrets{keys})
	}
	// Who forgets all stays off the record.
	must[*Receipt](t)(o.ForgetAll(""))
	if !off(time.Now()) {
		t.Error("after all was forgotten the agents note again")
	}
	during = time.Now()
	time.Sleep(time.Millisecond)
	if err := o.OffRecord("", false); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	if err := o.Settles([]string{""}, func(id string, _ time.Time) string { return cmp.Or(id, "ada") }); err != nil {
		t.Fatal(err)
	}
	if is := []bool{must[bool](t)(o.Off("ada", during)), must[bool](t)(o.Off("ada", time.Now()))}; !slices.Equal(is, []bool{true, false}) {
		t.Errorf("then and now: %v", is)
	}
}
