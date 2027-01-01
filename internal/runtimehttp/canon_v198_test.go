package runtimehttp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/agenity-org/agenity/internal/canon"
)

// newTestServerWithCanon builds a minimal Server with just canon
// wired (no runtime, no vault) so the HTTP routes can be
// exercised in isolation without a full chepherd boot.
func newTestServerWithCanon(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	c, err := canon.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	return &Server{canon: c}
}

func TestCanonRoot_GetReturnsBlankBeforeFirstPut(t *testing.T) {
	s := newTestServerWithCanon(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/canon", nil)
	rr := httptest.NewRecorder()
	s.canonRoot(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	var got canon.Canon
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != 0 {
		t.Errorf("version = %d, want 0 before any Put", got.Version)
	}
}

func TestCanonRoot_PutBumpsVersion(t *testing.T) {
	s := newTestServerWithCanon(t)
	body := `{"body":"first canon","title":"Operator Canon","updated_by":"alice"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/canon", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()
	s.canonRoot(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	var got canon.Canon
	_ = json.Unmarshal(rr.Body.Bytes(), &got)
	if got.Version != 1 || got.Body != "first canon" || got.UpdatedBy != "operator" { // who writes it, never what the body says
		t.Fatalf("unexpected canon: %+v", got)
	}
}

func TestCanonHistoryAndRollback(t *testing.T) {
	s := newTestServerWithCanon(t)
	// Put three versions
	for i, body := range []string{"v1", "v2", "v3"} {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/canon",
			bytes.NewBufferString(`{"body":"`+body+`"}`))
		rr := httptest.NewRecorder()
		s.canonRoot(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("Put %d: status %d", i+1, rr.Code)
		}
	}
	// History should have v1 + v2 (current is v3, not in history)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/canon/history", nil)
	rr := httptest.NewRecorder()
	s.canonHistory(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("history: %d", rr.Code)
	}
	var hist []canon.Canon
	_ = json.Unmarshal(rr.Body.Bytes(), &hist)
	if len(hist) < 2 {
		t.Fatalf("expected ≥2 history entries, got %d", len(hist))
	}
	// Rollback to v1
	req = httptest.NewRequest(http.MethodPost, "/api/v1/canon/rollback",
		bytes.NewBufferString(`{"to_version":1,"actor":"bob"}`))
	rr = httptest.NewRecorder()
	s.canonRollback(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("rollback: %d body=%s", rr.Code, rr.Body.String())
	}
	var rolled canon.Canon
	_ = json.Unmarshal(rr.Body.Bytes(), &rolled)
	if rolled.Body != "v1" || rolled.Version != 4 {
		t.Fatalf("rollback wrong: %+v", rolled)
	}
}

func TestCanonRollback_NotFound(t *testing.T) {
	s := newTestServerWithCanon(t)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/canon",
		bytes.NewBufferString(`{"body":"v1"}`))
	rr := httptest.NewRecorder()
	s.canonRoot(rr, req)

	req = httptest.NewRequest(http.MethodPost, "/api/v1/canon/rollback",
		bytes.NewBufferString(`{"to_version":99}`))
	rr = httptest.NewRecorder()
	s.canonRollback(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("rollback non-existent version: status %d, want 404", rr.Code)
	}
}

func TestCanonRoot_RejectsBadJSON(t *testing.T) {
	s := newTestServerWithCanon(t)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/canon",
		bytes.NewBufferString(`{not json`))
	rr := httptest.NewRecorder()
	s.canonRoot(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("bad json: status %d, want 400", rr.Code)
	}
}
