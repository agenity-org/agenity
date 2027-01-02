package sources_test

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/folders"
	"github.com/agenity-org/agenity/internal/webdav"
	"github.com/agenity-org/agenity/internal/webdav/webdavtest"
)

// meadow is a house with a server of files that somebody has connected.
type meadow struct {
	*house
	there    *webdavtest.Server
	accounts map[string]string // that each person has given for it
	off      bool
}

func newMeadow(t *testing.T) *meadow {
	t.Helper()
	m := &meadow{there: webdavtest.New(t, "ann:good-and-long", "omar:another-one"), accounts: map[string]string{"ann": "ann:good-and-long", "omar": "omar:another-one"}}
	m.house = newHouse(t)
	m.services = folders.Services{
		On: func() []connectors.DocumentServer {
			if m.off {
				return nil
			}
			return []connectors.DocumentServer{{ID: "meadow", Connector: "meadow", Name: "Meadow"}}
		},
		Way: func(service, person string) (webdav.Server, error) {
			switch {
			case m.off || service != "meadow":
				return webdav.Server{}, connectors.ErrNotOn
			case m.accounts[person] == "":
				return webdav.Server{}, connectors.ErrNoAccount
			}
			return webdav.Server{Address: m.there.Address, Key: m.accounts[person], Client: &http.Client{Timeout: 20 * time.Second}}, nil
		},
		Now: func() time.Time { return m.now },
	}
	m.starts()
	m.there.Put("/plans/Supply Agreement.md", "# Supply Agreement\n\nThe flour costs 41 dirhams.")
	m.there.Put("/plans/2027/minutes @home #1.md", "# Minutes\n\nWe spoke of the oleander.")
	m.there.Put("/private/diary.md", "# Diary\n\nThe heliotrope is mine.")
	return m
}

// adds connects a person, and lets them choose folders.
func (m *meadow) adds(person string, chosen ...string) (id string) {
	m.Helper()
	id, err := m.Add(m.Context(), person, "meadow")
	m.must(err)
	for _, f := range chosen {
		m.chooses(person, id, f)
	}
	return id
}

// later is the next round that goes through the folders.
func (m *meadow) later(person string) {
	m.Helper()
	m.now = m.now.Add(5 * time.Minute)
	m.round(person)
}

// known are the documents that stand in the table, whoever may open them.
func (m *meadow) known(person string) (files int) {
	m.Helper()
	for _, p := range m.view(person).Places {
		files += p.Files
	}
	return files
}

func TestFoldersOfAConnectedService(t *testing.T) {
	m := newMeadow(t)
	if all := m.Services("ann"); !slices.Equal(all, []sources.Service{{ID: "meadow", Connector: "meadow", Name: "Meadow", Account: true}}) || m.Services("eve")[0].Account {
		t.Errorf("%+v, %+v", all, m.Services("eve"))
	}
	id := m.adds("ann")
	if again := m.adds("ann"); again != id || !slices.Equal(m.noted, []string{"connected ann"}) {
		t.Errorf("a second time it is the same one: %s and %s, %q", id, again, m.noted)
	}
	if v := m.view("ann"); v.Kind != sources.Given || v.Account != "Meadow" || v.Service != "meadow" || len(v.Places) != 0 {
		t.Fatalf("nothing is chosen beforehand: %+v", v)
	}
	drives, err := m.Drives(t.Context(), "ann", id, "")
	m.must(err)
	all, err := m.Folders(t.Context(), "ann", id, drives[0].ID, "")
	m.must(err)
	if len(drives) != 1 || drives[0].Title != "Meadow" || fmt.Sprint(all) != "[{/plans/ plans  -1} {/private/ private  -1}]" {
		t.Errorf("%+v, %+v", drives, all)
	}
	m.chooses("ann", id, "/plans/")
	if !m.finds("ann", "flour") || !m.finds("ann", "oleander") || m.finds("ann", "heliotrope") {
		t.Error("what lies in the folder is found, and what lies beside it is not")
	}
	if p := m.view("ann").Places[0]; p.Files != 2 || p.Unread != 0 || p.New || p.Title != "plans" || p.Whole {
		t.Errorf("the folder: %+v", p)
	}
	o, err := m.memory.Open(t.Context(), memory.Reader{Project: shop, Person: "ann"}, m.document("ann", "oleander"))
	if err != nil || o.Title != "Minutes" || o.Link != "" {
		t.Errorf("it opens: %+v, %v", o, err)
	}
	if m.finds("omar", "flour") || m.finds("", "flour") {
		t.Error("somebody else finds it")
	}
	for what, err := range map[string]error{
		"with the connection of somebody else": m.Choose(t.Context(), "omar", id, sources.Place{Project: shop, Drive: id, Folder: "/plans/"}),
		"a library that is none":               m.Choose(t.Context(), "ann", id, sources.Place{Project: shop, Drive: "d", Folder: "/plans/"}),
	} {
		if !errors.Is(err, sources.ErrNotTheirs) {
			t.Errorf("%s: %v", what, err)
		}
	}
	m.chooses("ann", id, "") // all that is there
	if !m.finds("ann", "heliotrope") || m.view("ann").Places[1].Title != "" && m.view("ann").Places[1].Title != "/" {
		t.Errorf("all of it: %+v", m.view("ann").Places)
	}
	if _, err := m.Add(t.Context(), "ann", "pond"); sources.StateOf(err) != sources.Off {
		t.Errorf("one that nobody has connected: %v", err)
	}
	if _, err := m.Add(t.Context(), "eve", "meadow"); sources.StateOf(err) != sources.NoAccount || len(m.owns) != 1 {
		t.Errorf("without an account: %v, %v", err, m.owns)
	}
}

// document is the ID of the one document in which a person finds these words.
func (m *meadow) document(person, words string) string {
	m.Helper()
	a, err := m.memory.Search(m.Context(), memory.Reader{Project: shop, Person: person}, memory.Question{Words: words})
	m.must(err)
	for _, hit := range a.Results {
		if id, _, _ := strings.Cut(hit.ID, "#"); strings.HasPrefix(id, "document:") {
			return id
		}
	}
	m.Fatalf("%s finds no %s", person, words)
	return ""
}

// The ID of a document stands wherever somebody names it, also where others read along. It does not say where the document lies and what
// it is called, and it stays as long as the document does.
func TestTheIDOfADocumentDoesNotSayWhereItLies(t *testing.T) {
	m := newMeadow(t)
	const at = "/plans/2027/minutes @home #1.md"
	id := m.adds("ann", "/plans/")
	m.adds("omar", "/plans/")
	is := m.document("ann", "oleander")
	if short, whole := strings.CutPrefix(is, "document:"+sources.Given+"/"+id+"/"); !whole || len(short) != 16 || strings.Trim(short, "abcdefghijklmnopqrstuvwxyz234567") != "" {
		t.Errorf("it is %q", is)
	}
	if of := m.document("omar", "oleander"); of[strings.LastIndex(of, "/"):] == is[strings.LastIndex(is, "/"):] {
		t.Errorf("omar has connected it himself, and both are %q", is)
	}
	o, err := m.memory.Open(t.Context(), memory.Reader{Project: shop, Person: "ann"}, is)
	m.must(err)
	if all := fmt.Sprintf("%+v", o); strings.Contains(all, "/plans") || strings.Contains(all, "2027/") {
		t.Errorf("an agent that opens it reads where it lies: %s", all)
	}

	m.there.Put(at, "# Minutes\n\nWe spoke of the narcissus, at length.")
	m.later("ann")
	if now := m.document("ann", "narcissus"); now != is {
		t.Errorf("it was written anew, and is %q and not %q", now, is)
	}
	m.starts()
	m.there.Put(at, "# Minutes\n\nWe spoke of the hyacinth and of much else.")
	m.round("ann")
	if now := m.document("ann", "hyacinth"); now != is {
		t.Errorf("after a start it is %q and not %q", now, is)
	}
	m.there.Move(at, "/plans/minutes.md")
	m.later("ann")
	if now := m.document("ann", "hyacinth"); now == is || m.known("ann") != 2 {
		t.Errorf("it lies elsewhere, and is still %q", now)
	}
}

// What is more than Agenity reads stays so, also after a start: nobody begins the same long way again and again. Its person says when,
// or chooses something else.
func TestAFolderWithTooMuchInIt(t *testing.T) {
	m := newMeadow(t)
	id := m.adds("ann", "/plans/")
	is := func(when, state string, asked bool) {
		t.Helper()
		m.there.Count("PROPFIND")
		for range 3 {
			m.now = m.now.Add(25 * time.Hour)
			m.round("ann")
		}
		if n := m.there.Count("PROPFIND"); (n > 0) != asked {
			t.Errorf("%s: %d questions", when, n)
		}
		for _, p := range m.view("ann").Places {
			if p.State != state {
				t.Errorf("%s: %+v", when, p)
			}
		}
	}
	m.there.Answers(http.StatusInsufficientStorage)
	is("it has become too large", sources.TooMany, true)
	is("nobody has said anything", sources.TooMany, false)
	m.starts()
	is("after a start", sources.TooMany, false)
	m.must(m.Look(t.Context(), "ann", id))
	is("she wants it looked at, and it is still too large", sources.TooMany, true)
	m.there.Answers(0)
	is("it is smaller, and nobody has said so", sources.TooMany, false)
	m.must(m.Look(t.Context(), "ann", id))
	is("she wants it looked at", "", true)

	m.there.Answers(http.StatusInsufficientStorage)
	is("too large once more", sources.TooMany, true)
	m.there.Answers(0)
	m.must(m.Choose(t.Context(), "ann", id, sources.Place{Project: shop, Drive: id, Folder: "/private/", Title: "private"}))
	is("she chooses another folder there", "", true)
	if !m.finds("ann", "heliotrope") || !m.finds("ann", "flour") {
		t.Error("and finds what lies in both")
	}

	m.there.Answers(http.StatusInsufficientStorage)
	is("too large a third time", sources.TooMany, true)
	m.there.Answers(0)
	if _, err := m.Leave(t.Context(), "ann", id, m.view("ann").Places[1].ID); err != nil {
		t.Fatal(err)
	}
	is("she takes one of the two away", "", true)
}

// A path is the only name that a file has there. One that is moved is read where it is now, and is there once.
func TestAFileAndAFolderThatMove(t *testing.T) {
	m := newMeadow(t)
	for n := range 8 {
		m.there.Put(fmt.Sprintf("/plans/2027/week %d.md", n), fmt.Sprintf("# Week %d\n\nThe marigold of week number%d.", n, n))
	}
	id := m.adds("ann", "/plans/")
	m.there.Move("/plans/Supply Agreement.md", "/plans/2027/Supply Agreement.md")
	if m.finds("ann", "flour") {
		t.Error("it does not lie there any more, and nobody can open it there")
	}
	m.later("ann")
	if !m.finds("ann", "flour") || m.known("ann") != 10 {
		t.Errorf("it is found where it lies now, once: %d", m.known("ann"))
	}
	m.there.Move("/plans/2027", "/plans/all weeks")
	m.later("ann")
	if p := m.view("ann").Places[0]; p.State != "" || p.Files != 10 || !m.finds("ann", "number7") {
		t.Errorf("a folder with much in it has another name, and nobody is asked whether it is gone: %+v", p)
	}
	m.there.Move("/plans/all weeks/Supply Agreement.md", "/private/Supply Agreement.md")
	m.later("ann")
	if m.finds("ann", "flour") || m.known("ann") != 9 {
		t.Errorf("one that was moved out of the folder is gone: %d", m.known("ann"))
	}
	m.there.Move("/plans/all weeks", "/private/all weeks")
	m.later("ann")
	p := m.view("ann").Places[0]
	if p.State != sources.Many || p.Goes != 9 || p.Files != 9 {
		t.Errorf("so many at once are a question: %+v", p)
	}
	m.must(m.Answer(t.Context(), "ann", id, p.ID, true))
	m.round("ann")
	if p := m.view("ann").Places[0]; p.State != "" || p.Files != 0 {
		t.Errorf("she says that they are gone: %+v", p)
	}
}

func TestAFileThatGoesOrChanges(t *testing.T) {
	m := newMeadow(t)
	m.there.Put("/plans/.trash/old.md", "# Old\n\nThe hyacinth.")
	m.adds("ann", "/plans/")
	if m.finds("ann", "hyacinth") || m.known("ann") != 2 {
		t.Error("a waste basket is read")
	}
	m.there.Remove("/plans/Supply Agreement.md")
	if m.finds("ann", "flour") {
		t.Error("it is gone there, and found here")
	}
	m.there.Put("/plans/2027/minutes @home #1.md", "# Minutes\n\nWe spoke of the narcissus, at length.")
	m.later("ann")
	if m.finds("ann", "oleander") || !m.finds("ann", "narcissus") || m.known("ann") != 1 {
		t.Errorf("it is read again: %d", m.known("ann"))
	}
	m.there.Remove("/plans")
	m.later("ann")
	if p := m.view("ann").Places[0]; p.State != sources.Vanished || p.Files != 1 {
		t.Errorf("the folder itself is gone, and that is a question: %+v", p)
	}
	m.there.Put("/plans/2027/minutes @home #1.md", "# Minutes\n\nWe spoke of the narcissus, at length.")
	m.later("ann")
	if p := m.view("ann").Places[0]; p.State != "" || !m.finds("ann", "narcissus") {
		t.Errorf("it is there again: %+v", p)
	}
}

// What somebody finds is what the service opens with their own account at that moment.
func TestAFolderThatNobodyMaySee(t *testing.T) {
	m := newMeadow(t)
	m.there.Hide("omar", "/plans/2027/")
	m.adds("ann", "/plans/")
	m.adds("omar", "/plans/")
	if !m.finds("ann", "oleander") || m.finds("omar", "oleander") || !m.finds("omar", "flour") {
		t.Error("omar may not open that folder there")
	}
	if a, err := m.memory.Search(t.Context(), memory.Reader{Project: shop, Person: "ann omar"}, memory.Question{Words: "oleander"}); err != nil || len(a.Results) != 0 {
		t.Errorf("omar reads along: %+v, %v", a, err)
	}
	m.there.Hide("ann", "/plans/2027/")
	if m.finds("ann", "oleander") {
		t.Error("she cannot open it any more, and finds it before the next round")
	}
	m.later("ann")
	if m.known("ann") != 1 || !m.finds("ann", "flour") {
		t.Errorf("what she may not open goes: %d", m.known("ann"))
	}
	m.there.Hide("ann", "/plans/")
	m.later("ann")
	if p := m.view("ann").Places[0]; p.State != sources.Vanished {
		t.Errorf("%+v", p)
	}
	if !m.finds("omar", "flour") {
		t.Error("with omar nothing has changed")
	}
}

// Whatever does not work there: nothing is taken for gone.
func TestAServiceThatDoesNotAnswer(t *testing.T) {
	m := newMeadow(t)
	id := m.adds("ann", "/plans/")
	asks := func() (silent string) {
		a, err := m.memory.Search(t.Context(), memory.Reader{Project: shop, Person: "ann"}, memory.Question{Words: "flour"})
		m.must(err)
		if len(a.Results) != 0 {
			t.Errorf("nobody can tell whether she may open it, and she finds %+v", a.Results)
		}
		return fmt.Sprint(a.Silent)
	}
	for code, state := range map[int]string{http.StatusBadGateway: sources.Silent, http.StatusServiceUnavailable: sources.Busy, http.StatusOK: sources.Silent, http.StatusUnauthorized: sources.NoAccount} {
		m.now = m.now.Add(time.Hour)
		m.there.Answers(code)
		if err := m.Round(t.Context(), id); sources.StateOf(err) != state || m.view("ann").State != state || m.known("ann") != 2 {
			t.Errorf("%d: %v, %+v", code, err, m.view("ann"))
		}
		if code != http.StatusOK { // a page in place of a file says yes to the question whether it is there, and has nothing of it
			if silent := asks(); !strings.Contains(silent, "Meadow") {
				t.Errorf("%d: %s", code, silent)
			}
		}
		m.there.Answers(0)
		m.now = m.now.Add(time.Hour)
		m.round("ann")
		if v := m.view("ann"); v.State != "" || !m.finds("ann", "flour") || m.there.Count(http.MethodGet) > 2 {
			t.Errorf("after %d it goes on, and reads nothing again: %+v", code, v)
		}
	}
	m.off = true
	m.later2(id, sources.Off)
	if silent := asks(); !strings.Contains(silent, "switched off") {
		t.Error(silent)
	}
	m.off = false
	m.accounts["ann"] = ""
	m.later2(id, sources.NoAccount)
	m.accounts["ann"], m.rests = "ann:good-and-long", true
	if silent := asks(); !strings.Contains(silent, "rests") || m.view("ann").State != sources.Resting {
		t.Error(silent)
	}
	if _, err := m.Add(t.Context(), "omar", "meadow"); sources.StateOf(err) != sources.Resting {
		t.Error(err)
	}
}

// later2 is a round that ends in a state.
func (m *meadow) later2(id, state string) {
	m.Helper()
	m.now = m.now.Add(5 * time.Minute)
	if err := m.Round(m.Context(), id); sources.StateOf(err) != state || m.view("ann").State != state || m.known("ann") != 2 {
		m.Errorf("%v, %+v", err, m.view("ann"))
	}
}

// Some servers lock an account after a few wrong passwords, so one that was refused is not shown again and again.
func TestAnAccountThatIsRefused(t *testing.T) {
	m := newMeadow(t)
	id := m.adds("ann", "/plans/")
	m.there.Accounts("ann:a-new-one")
	m.later2(id, sources.NoAccount)
	for _, method := range []string{"PROPFIND", http.MethodHead, http.MethodGet} {
		m.there.Count(method)
	}
	for range 3 {
		m.later2(id, sources.NoAccount)
		m.finds("ann", "flour")
	}
	if n := m.there.Count("PROPFIND") + m.there.Count(http.MethodHead); n != 0 {
		t.Errorf("it is shown %d times more", n)
	}
	m.must(m.Look(t.Context(), "ann", id))
	m.later2(id, sources.NoAccount)
	if n := m.there.Count("PROPFIND"); n != 2 {
		t.Errorf("she wants it tried again, in the folder and in the one above it: %d", n)
	}
	m.accounts["ann"] = "ann:a-new-one"
	m.later("ann")
	if v := m.view("ann"); v.State != "" || !m.finds("ann", "flour") {
		t.Errorf("another account goes at once: %+v", v)
	}
}

// Nobody tells what has changed there, so the folders are gone through again after a while, and not at each round.
func TestThePaceOfAWalk(t *testing.T) {
	m := newMeadow(t)
	id := m.adds("ann", "/plans/")
	m.there.Count("PROPFIND")
	read := m.view("ann").Read
	m.now = m.now.Add(time.Minute)
	m.round("ann")
	if n := m.there.Count("PROPFIND"); n != 0 || !m.view("ann").Read.Equal(read) {
		t.Errorf("it is not time yet: %d, %s", n, m.view("ann").Read)
	}
	m.must(m.Look(t.Context(), "ann", id))
	m.round("ann")
	if n := m.there.Count("PROPFIND"); n != 2 || !m.view("ann").Read.After(read) {
		t.Errorf("she wants it now, and each folder is asked for once: %d", n)
	}
	m.chooses("ann", id, "/plans/2027/")
	if n := m.there.Count("PROPFIND"); n != 2 || m.known("ann") != 3 {
		t.Errorf("a folder in another one comes with it: %d, %d", n, m.known("ann"))
	}
	m.must(m.Choose(t.Context(), "ann", id, sources.Place{Project: shop, Drive: id, Folder: "/private", Title: "private"}))
	m.round("ann")
	if !m.finds("ann", "heliotrope") {
		t.Error("a folder that she has chosen just now is read at once")
	}
}

func TestAServiceThatIsTakenAway(t *testing.T) {
	m := newMeadow(t)
	ann, omar := m.adds("ann", "/plans/"), m.adds("omar", "/plans/")
	r, err := m.Disconnect(t.Context(), "ann", ann)
	if err != nil || r.Documents != 2 || r.Key || m.finds("ann", "flour") || !m.finds("omar", "flour") {
		t.Errorf("%+v, %v", r, err)
	}
	if with, err := m.With(t.Context(), "pond", "meadow"); err != nil || !slices.Equal(with, []string{"omar"}) {
		t.Errorf("%q, %v", with, err)
	}
	m.must(m.Gone(t.Context(), "pond"))
	m.must(m.Gone(t.Context(), "mead"))
	m.must(m.Gone(t.Context(), "meadow", "meadow/barn", "meadow"))
	if !m.finds("omar", "flour") {
		t.Error("another connector is gone, or another service of this one")
	}
	m.must(m.Gone(t.Context(), "meadow"))
	all, err := m.store.Connections(t.Context())
	if err != nil || len(all) != 0 || len(m.owns) != 0 || m.finds("omar", "flour") {
		t.Errorf("%+v, %v, %v of %s", all, err, m.owns, omar)
	}
}
