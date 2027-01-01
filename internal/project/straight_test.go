package project

import (
	"crypto/ed25519"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/phones"
	"github.com/agenity-org/agenity/internal/rooms"
)

// What a member sends is kept only as far as it can mean something.
func TestAMemberCannotFillTheMemory(t *testing.T) {
	_, git, ada, id := straight(t)
	joins(t, ada, id, newHome(t, "", "token-ben", git), "ben", true)
	ada.now.mu.Lock()
	l := ada.now.led[id]
	ben := l.Members[0].ID
	ada.now.mu.Unlock()
	for n, to := range []string{strings.Repeat("<", 255000), strings.Repeat("a", 200), "no name"} {
		if err := ada.now.hear(l, ben, Message{N: int64(n + 1), To: to, Text: "x"}); err == nil {
			t.Errorf("a name of %d letters is kept", len(to))
		}
	}
	ok(t, ada.now.hear(l, ben, Message{N: 9, To: "nobody", Text: "x"})) // it could be somebody
}

// A ticket is done when its lead says so, also when the work was merged before.
func TestWhatIsMergedAlreadyNeedsTheYesToo(t *testing.T) {
	_, git, ada, id := straight(t)
	who := newHome(t, "", "token-ben", git)
	joins(t, ada, id, who, "ben", true)
	ada.free(1)
	must[Taken](t)(who.now.Take(ctx, boss, "", 1))
	if has := who.only().Work; len(has) != 1 || has[0].Number != 1 || has[0].Who != "ben" || has[0].Until.IsZero() { // at once: Ada can go away now
		t.Fatalf("Ben has taken it, and sees %+v", has)
	}
	commit := git.Push("ben", "ticket-1")
	pull, err := who.now.HandIn(ctx, boss, "", 1, "", "Oiled.")
	ok(t, err)
	ada.hears("has handed in ticket #1")
	ok(t, ada.now.Accept(ctx, boss, "shop", 1, commit, "main", ""))
	until(t, "1 is closed", func() bool { return git.See(1).Closed })

	two := git.Add(boardtest.Issue{Title: "Pay the taxes", Text: "All of them."}).Number
	ada.free(two)
	ada.now.mu.Lock()
	l := ada.now.led[id]
	ben, last := l.Members[0].ID, l.Members[0].Heard
	ada.now.mu.Unlock()
	_, err = ada.now.give(ctx, l, ben, two)
	ok(t, err)
	ok(t, ada.now.hear(l, ben, Message{N: last + 1, Step: &Step{Do: handIn, Number: two, Pull: pull.Number}}))
	ada.hears("is merged into “main” already")
	if git.See(two).Closed {
		t.Fatal("it is closed without the yes of the lead")
	}
	ok(t, ada.now.Accept(ctx, boss, "shop", two, commit, "main", ""))
	until(t, "it is closed", func() bool { return git.See(two).Closed })
}

// address is one of an Agenity, where others come straight to it.
type address struct {
	*httptest.Server
	now atomic.Pointer[rooms.Front]
}

// at gives an Agenity an address of its own. It starts again for it.
func at(h *home) *address {
	h.t.Helper()
	a := &address{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.now.Load().ServeHTTP(w, r) }))
	h.t.Cleanup(a.CloseClientConnections)
	a.again(h)
	return a
}

// again starts the Agenity of this address again. Its rooms are empty then, as those of a program are.
func (a *address) again(h *home) {
	h.t.Helper()
	h.now.Close()
	a.now.Store(rooms.NewFront())
	h.o.Front, h.o.Address = a.now.Load(), a.URL
	h.start()
	a.CloseClientConnections()
}

// straight is a project of Ada that no hub knows of, and the address where others come to it.
func straight(t testing.TB) (a *address, git *boardtest.Host, ada *home, id string) {
	t.Helper()
	_, git, ada, id = project(t)
	ada.o.Hub = ""
	return at(ada), git, ada, id
}

func roomOf(h *home, id string) string {
	h.now.mu.Lock()
	defer h.now.mu.Unlock()
	return rooms.Of(h.now.led[id].now.host.Fingerprint())
}

func keyOf(h *home) ed25519.PrivateKey {
	h.now.mu.Lock()
	defer h.now.mu.Unlock()
	for _, j := range h.now.joined {
		return j.private()
	}
	h.t.Fatal("it is in no project")
	return nil
}

// comesIn says whether this key gets a line to the owner of a room.
func comesIn(t testing.TB, a *address, room string, key ed25519.PrivateKey) bool {
	t.Helper()
	c, err := rooms.Room{Hub: a.URL, Name: room, Key: key}.Dial(ctx)
	if err == nil {
		_ = c.Close()
	} else if !errors.Is(err, rooms.ErrNotThere) && !errors.Is(err, rooms.ErrFarewell) {
		t.Errorf("a no should say nothing: %v", err)
	}
	return err == nil
}

// Nobody has a hub here. What a project is for happens all the same.
func TestOthersComeStraightToAnAgenityWithAnAddress(t *testing.T) {
	a, git, ada, id := straight(t)
	ben, cem := newHome(t, "", "token-ben", git), newHome(t, "", "token-cem", git)
	invitation := link(t, ada, id)
	if !strings.HasPrefix(invitation, a.URL+"/join#") || strings.Contains(invitation, "shop") {
		t.Errorf("the link: %s", invitation)
	}
	i := must[Invited](t)(ben.now.Look(ctx, invitation))
	_, err := cem.now.Look(ctx, invitation)
	refuses(t, err, "Ask for a new one")
	ok(t, ben.now.Join(ctx, i.ID, "ben", "crew", true))
	ada.hears("“ben” has joined")
	joins(t, ada, id, cem, "cem", true)

	ada.free(1)
	must[Taken](t)(ben.now.Take(ctx, boss, "", 1))
	must[bool](t)(first(cem.now.Send(boss, "ada@shop", "Is there more?")))
	ada.hears("Is there more?")

	// Ada's Agenity is away, which Ben hears in plain words from the first moment, and starts again.
	// Both come back by themselves, and what Ben says waits until then.
	ada.now.Close()
	a.CloseClientConnections()
	until(t, "Ben sees that she is away", func() bool { return ben.only().Trouble != "" })
	for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if s := ben.only(); !strings.Contains(s.Trouble, "The Agenity of “ada”") && s.Trouble != "" {
			t.Fatalf("Ben sees %q", s.Trouble)
		}
	}
	a.again(ada)
	git.Push("ben", "ticket-1")
	until(t, "Ben hands in", func() bool { _, err := ben.now.HandIn(ctx, boss, "", 1, "", "Oiled."); return err == nil })
	ada.hears("has handed in ticket #1")
	must[bool](t)(first(ada.now.Send(boss, "cem@shop", "There is a window.")))
	cem.hears("There is a window.")

	// Cem is taken out. His line ends at once, and his key opens nothing any more.
	key, room := keyOf(cem), roomOf(ada, id)
	if !comesIn(t, a, room, key) {
		t.Error("the key of Cem opens nothing while he is in the project")
	}
	all := ada.only().People
	ok(t, ada.now.Remove(id, all[slices.IndexFunc(all, func(p Person) bool { return p.Name == "cem" })].ID))
	was := time.Now()
	until(t, "Cem is out", func() bool { return cem.only().State == over })
	if took := time.Since(was); took > 5*time.Second {
		t.Errorf("Cem hears it after %s", took)
	}
	until(t, "his key opens nothing", func() bool { return !comesIn(t, a, room, key) })
	if _, known, _ := cem.now.Send(boss, "ada@shop", "I am still here"); known || ada.times("still here") > 0 {
		t.Error("Cem still writes to the lead")
	}
	_, err = cem.now.Take(ctx, boss, "", 1)
	if err == nil {
		t.Error("Cem still gets a ticket")
	}
	must[bool](t)(first(ada.now.Send(boss, "ben@shop", "Thank you.")))
	ben.hears("Thank you.")

	// And an invitation that is taken back opens nothing either.
	l, inv, err := ada.now.Invite(ctx, id)
	ok(t, err)
	ok(t, ada.now.Remove(id, inv.ID))
	until(t, "it is not good any more", func() bool {
		_, err := newHome(t, "", "", nil).now.Look(ctx, l)
		return err != nil && strings.Contains(err.Error(), "taken back")
	})
}

// One address has the rooms of all projects and of the phones. Whoever is in one of them knows
// nothing of the others, and a stranger does not learn that there is any.
func TestAKeyOpensItsOwnRoomAndNoOther(t *testing.T) {
	a, git, ada, id := straight(t)
	known, err := phones.New(phones.Options{Dir: t.TempDir(), Address: a.URL, Front: a.now.Load()})
	ok(t, err)
	t.Cleanup(known.Close)
	code, _, _, err := known.Invite(ctx)
	ok(t, err)
	_, code, _ = strings.Cut(code, "#")
	phone := must[line.Door](t)(doorOf("#" + code))

	second := must[string](t)(ada.now.Create("secret", "https://github.com/example/secret", "crew", "ada", true))
	ben, cem := newHome(t, "", "token-ben", git), newHome(t, "", "token-cem", git)
	joins(t, ada, id, ben, "ben", true)
	i := must[Invited](t)(cem.now.Look(ctx, link(t, ada, second)))
	ok(t, cem.now.Join(ctx, i.ID, "cem", "crew", true))

	_, stranger, _ := ed25519.GenerateKey(nil)
	all := map[string]string{"shop": roomOf(ada, id), "secret": roomOf(ada, second), "the phones": rooms.Of(phone.Key)}
	for whose, k := range map[string]struct {
		key  ed25519.PrivateKey
		into string
	}{"Ben": {keyOf(ben), "shop"}, "Cem": {keyOf(cem), "secret"}, "a phone": {rooms.KeyOf(phone.Token), "the phones"}, "a stranger": {stranger, ""}} {
		for name, room := range all {
			if got, want := comesIn(t, a, room, k.key), name == k.into; got != want {
				t.Errorf("%s comes into the room of %s: %v", whose, name, got)
			}
		}
	}
	for _, path := range []string{"", "/line", "/relay", "/frames"} {
		answers := map[string]bool{}
		for _, room := range []string{all["shop"], all["the phones"], strings.Repeat("a", len(all["shop"]))} {
			resp, err := http.Get(a.URL + "/v2/rooms/" + room + path)
			ok(t, err)
			_ = resp.Body.Close()
			answers[resp.Status] = true
		}
		if len(answers) != 1 {
			t.Errorf("%q: a stranger sees which rooms there are: %v", path, answers)
		}
	}
	if s := ben.only(); s.Name != "shop" || len(s.People) != 2 {
		t.Errorf("Ben sees more than his project: %+v", s)
	}
}

// Who came in over the hub goes on there after the Agenity of the lead has got an address. The two
// ways do not hold each other up.
func TestWhoCameOverTheHubStaysInTheProject(t *testing.T) {
	h, git, ada, id := project(t)
	ben, cem := newHome(t, "", "token-ben", git), newHome(t, "", "token-cem", git)
	joins(t, ada, id, ben, "ben", true)
	open := link(t, ada, id) // over the hub, and nobody has used it yet

	a := at(ada)
	if l := link(t, ada, id); !strings.HasPrefix(l, a.URL+"/join#") {
		t.Errorf("a new invitation: %s", l)
	}
	i := must[Invited](t)(cem.now.Look(ctx, open))
	ok(t, cem.now.Leave(i.ID))
	joins(t, ada, id, cem, "cem", true)
	must[bool](t)(first(cem.now.Send(boss, "ben@shop", "Good morning.")))
	ben.hears("Good morning.")
	until(t, "the address knows Cem's own key", func() bool { return comesIn(t, a, roomOf(ada, id), keyOf(cem)) })
	if comesIn(t, a, roomOf(ada, id), keyOf(ben)) {
		t.Error("Ben comes in on a way that is not his")
	}

	h.now.Store(nil) // the hub is away
	h.CloseClientConnections()
	until(t, "Ada sees that somebody cannot come", func() bool { return strings.Contains(ada.only().Trouble, "hub") })
	was := time.Now()
	link(t, ada, id)
	must[bool](t)(first(ada.now.Send(boss, "cem@shop", "You are straight here.")))
	cem.hears("You are straight here.")
	if took := time.Since(was); took > 5*time.Second {
		t.Errorf("without the hub it takes %s", took)
	}
	all := ada.only().People
	for _, p := range all[1:] {
		ok(t, ada.now.Remove(id, p.ID))
	}
	until(t, "Cem is out", func() bool { return cem.only().State == over })
	until(t, "nobody comes over the hub, so it is no trouble", func() bool { return ada.only().Trouble == "" })
	h.now.Store(rooms.NewHub())
	until(t, "Ben hears it when the hub is back", func() bool { return ben.only().State == over })
}

// Nobody can reach it: the person hears what to do.
func TestAnAgenityThatNobodyCanReach(t *testing.T) {
	closed := newHub(t)
	only := rooms.NewHub()
	only.May = func(*http.Request) bool { return false }
	closed.now.Store(only)
	for hub, words := range map[string]string{"": "--direct-address", closed.URL: "The hub that it has now does not let it in"} {
		h := newHome(t, hub, "", nil)
		id := must[string](t)(h.now.Create("shop", "https://github.com/example/shop", "crew", "ada", true))
		_, _, err := h.now.Invite(ctx, id)
		refuses(t, err, "Others cannot reach this Agenity yet")
		refuses(t, err, words)
		if s := h.only(); len(s.Invitations) != 0 {
			t.Errorf("there is an invitation all the same: %+v", s.Invitations)
		}
	}

	// It had an address, and has none any more. Who came straight cannot come now.
	_, git, ada, id := straight(t)
	ben := newHome(t, "", "token-ben", git)
	joins(t, ada, id, ben, "ben", true)
	ada.o.Front, ada.o.Address = nil, ""
	ada.restart()
	if s := ada.only(); !strings.Contains(s.Trouble, "invite them again") {
		t.Errorf("Ada sees %q", s.Trouble)
	}

	for _, o := range []Options{{Address: "https://agenity.example.org"}, {Front: rooms.NewFront()}, {Front: rooms.NewFront(), Address: "agenity.example.org"}} {
		o.Dir, o.Board = t.TempDir(), func(string) (*board.Board, error) { return nil, errors.New("none") }
		if p, err := New(o); err == nil {
			p.Close()
			t.Errorf("it starts with %q and front %v", o.Address, o.Front != nil)
		}
	}
}
