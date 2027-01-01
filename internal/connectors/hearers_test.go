package connectors

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
)

// A service hears one event by a call that is signed with its account, and the account itself never goes along. When it was given for
// another address, nothing goes out.
func TestAServiceHearsAnEvent(t *testing.T) {
	alone(t)
	const key = "ears-key-0123456789"
	var heard []Event
	var status atomic.Int64
	at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h := hmac.New(sha256.New, []byte(key))
		h.Write(b)
		if r.Header.Get("X-Hub-Signature-256") != "sha256="+hex.EncodeToString(h.Sum(nil)) {
			t.Errorf("the signature is %q", r.Header.Get("X-Hub-Signature-256"))
		}
		for name, all := range r.Header {
			if strings.Contains(strings.Join(all, " "), key) {
				t.Errorf("the account goes along in %s", name)
			}
		}
		if n := status.Load(); n != 0 {
			w.WriteHeader(int(n))
			return
		}
		var e Event
		if json.Unmarshal(b, &e) != nil {
			t.Errorf("it is %s", b)
		}
		heard = append(heard, e)
	}))
	defer at.Close()
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	given := []string{OriginOf(at.URL)}
	s.Accounts(func(kind string, to To) string {
		if given != nil && s.Goes(kind, given, to) {
			return key
		}
		return ""
	})
	ears := func(of string) Files {
		return Files{FileName: []byte("version: agenity.org/v1\nkind: connector\nid: ears\nname: Ears\nabout: They hear.\n" +
			"gives: [{kind: events, address: \"{at}\", of: [" + of + "]}]\nasks: [{id: account, name: Ears account, fields: [{id: at, name: Where}, {id: key, name: Key, secret: true}]}]\n")}
	}
	if _, err := s.Read(ears("ticket.dreamt"), map[string]string{"at": at.URL}, nil); err == nil || !strings.Contains(err.Error(), "ticket.created") {
		t.Errorf("one that hears of something that never happens: %v", err)
	}
	it, err := s.Read(ears("work.built, step.over"), map[string]string{"at": at.URL}, nil)
	if err == nil {
		err = s.Yes(it, "https://git.example.com/ears", "anna")
	}
	if err != nil {
		t.Fatal(err)
	}
	if all := s.Hearers(); len(all) != 1 || all[0].ID != "ears" || all[0].Connector != "ears" || all[0].Name != "Ears" {
		t.Fatalf("who hears: %+v", all)
	}
	if got := [][]string{s.HearersOf("work.built"), s.HearersOf("ticket.created")}; !slices.Equal(got[0], []string{"ears"}) || got[1] != nil {
		t.Errorf("who hears of what: %v", got)
	}
	what := Event{ID: "one", Kind: "work.built", Project: "shop", Ticket: 7, At: time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC), Says: "Ticket 7: ada has merged it.", Link: "https://agenity.example.com/app/?project=shop#/ticket/7"}
	if err := s.Hear(t.Context(), "ears", what); err != nil || len(heard) != 1 || heard[0] != what {
		t.Fatalf("%v, and it heard %+v", err, heard)
	}
	for code, refused := range map[int]bool{http.StatusUnprocessableEntity: true, http.StatusBadRequest: true, http.StatusForbidden: false, http.StatusNotFound: false, http.StatusTooManyRequests: false, http.StatusBadGateway: false} {
		status.Store(int64(code))
		if err := s.Hear(t.Context(), "ears", what); err == nil || Refused(err) != refused {
			t.Errorf("with %d: %v, refused %v", code, err, Refused(err))
		}
	}
	status.Store(0)
	given = []string{"https://elsewhere.example"}
	if err := s.Hear(t.Context(), "ears", what); err == nil || !strings.Contains(err.Error(), "no account") || len(heard) != 1 {
		t.Errorf("an account for another address: %v", err)
	}
	given = []string{OriginOf(at.URL)}
	if err := s.Switch("ears", Events, "ears", false); err != nil {
		t.Fatal(err)
	}
	if err := s.Hear(t.Context(), "ears", what); err == nil || len(heard) != 1 || !s.Hearers()[0].Off {
		t.Errorf("one that is switched off: %v", err)
	}
}

// Each thing that can be told has a name that the log knows.
func TestWhatCanBeTold(t *testing.T) {
	told := ledger.Told()
	if !slices.Contains(told, string(ledger.WorkBuilt)) || slices.Contains(told, string(ledger.TokensUsed)) || len(told) < 30 {
		t.Errorf("what can be told: %v", told)
	}
}

// What happens while a service is switched off it hears when it is back. So it is among those for whom that is written down.
func TestWhoIsSwitchedOffHasYetToHear(t *testing.T) {
	alone(t)
	s, _ := added(t, hills("{kind: events, id: hills-ears, name: Ears, address: \"https://ears.example.com\"}", hillsKey), map[string]string{"hills.account": "ears-key-0123456789"})
	on := s.HearersOf("work.built")
	if err := s.Switch("hills", Events, "hills-ears", false); err != nil {
		t.Fatal(err)
	}
	if off := s.HearersOf("work.built"); len(on) != 1 || !slices.Equal(on, off) {
		t.Errorf("while it is switched off nobody notes that %q has yet to hear of it: %q", on, off)
	}
}
