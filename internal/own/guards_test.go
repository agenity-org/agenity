package own

import (
	"cmp"
	"errors"
	"slices"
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
