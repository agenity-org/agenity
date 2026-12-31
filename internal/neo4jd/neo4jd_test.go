package neo4jd

import (
	"context"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/memory/graph"
)

func script(t *testing.T, name, text string) string {
	t.Helper()
	at := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(at, []byte("#!/bin/sh\n"+text), 0o700); err != nil {
		t.Fatal(err)
	}
	return at
}

// a stand-in for Neo4j: it stays until it is told to end, and its admin program writes and reads one file.
func standIn(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	password := filepath.Join(dir, "password")
	if err := os.WriteFile(password, []byte("made-up-word\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "copies"), 0o700); err != nil {
		t.Fatal(err)
	}
	return &Server{Settings: Settings{
		Start:    []string{script(t, "neo4j", "cat \"$NEO4J_AUTH_PATH\" > "+data+".auth\necho x >> "+data+".starts\ntrap 'exit 0' TERM\nwhile :; do sleep 0.02; done\n")},
		Admin:    script(t, "admin", "to=\"${4#--*=}\"\ncase $2 in dump) cp "+data+" \"$to/neo4j.dump\";; load) cp \"$to/neo4j.dump\" "+data+";; esac\n"),
		Bolt:     "127.0.0.1:1",
		Password: password, Auth: filepath.Join(dir, "auth"),
		Copies: filepath.Join(dir, "copies"), Keeps: 2,
		Say: t.Logf,
	}}, data
}

func names(t *testing.T, s *Server) []string {
	t.Helper()
	all, err := os.ReadDir(s.Copies)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range all {
		names = append(names, e.Name())
	}
	return names
}

func eventually(t *testing.T, what string, is func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !is(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never: " + what)
		}
	}
}

func reads(at string) string { b, _ := os.ReadFile(at); return string(b) }

func write(t *testing.T, at, text string) {
	t.Helper()
	if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestACopyIsMadeWhenItsTimeWasMissed(t *testing.T) {
	s, data := standIn(t)
	write(t, data, "now")
	for _, old := range []string{"2026-01-01T02-00-00Z", "2026-01-02T02-00-00Z", "2026-01-03T02-00-00Z.part", "2026-01-04T02-00-00Z", "somebody's"} {
		if err := os.MkdirAll(filepath.Join(s.Copies, old), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	s.At = time.Until(time.Now().UTC().Truncate(day)) + 48*time.Hour - time.Hour // not while this test runs
	ended := make(chan error, 1)
	go func() { ended <- s.Run(ctx) }()
	eventually(t, "it starts", func() bool { return reads(data+".starts") == "x\n" })
	have := names(t, s)
	if len(have) != 3 || have[0] != "2026-01-04T02-00-00Z" || have[2] != "somebody's" || reads(filepath.Join(s.Copies, have[1], "neo4j.dump")) != "now" {
		t.Errorf("the copies are %q: the new one and the newest of the old ones are to stay, and what is not one", have)
	}
	eventually(t, "it gets the password", func() bool { return reads(data+".auth") == "neo4j/made-up-word" })
	stop()
	if err := <-ended; err != nil {
		t.Errorf("it was told to end, and gave: %v", err)
	}
}

func TestItGoesOnAfterTheCopyOfTheDay(t *testing.T) {
	s, data := standIn(t)
	write(t, data, "now")
	due := make(chan time.Time, 1)
	due <- time.Now()
	if err := s.serve(t.Context(), due); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	if s.ServeHTTP(w, nil); w.Code != 200 {
		t.Error("it is not dead while a copy is made")
	}
	s.copies(t.Context())
	if have := names(t, s); len(have) != 1 {
		t.Errorf("the copies are %q", have)
	}
}

func TestItEndsWithNeo4j(t *testing.T) {
	s, _ := standIn(t)
	s.Start = []string{script(t, "neo4j", "exit 3\n")}
	if err := s.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("Neo4j ended, and this says %v", err)
	}
	s.since = time.Now().Add(-time.Hour)
	w := httptest.NewRecorder()
	if s.ServeHTTP(w, nil); w.Code != 503 {
		t.Error("one that has not answered for an hour is not alive")
	}
}

func TestACopyIsPlayedBackOnce(t *testing.T) {
	s, data := standIn(t)
	write(t, data, "of the day")
	if _, err := s.copy(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.Back = names(t, s)[0]
	time.Sleep(1100 * time.Millisecond) // a copy is named by its second
	write(t, data, "spoiled")
	for range 2 {
		if err := s.playBack(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := reads(data); got != "of the day" && got != "of the day, and more" {
			t.Fatalf("there is %q", got)
		}
		write(t, data, "of the day, and more")
	}
	have := names(t, s)
	if len(have) != 2 || reads(filepath.Join(s.Copies, have[1], "neo4j.dump")) != "spoiled" {
		t.Errorf("the copies are %q: what was there before has to be one of them", have)
	}
	for _, bad := range []string{"../../etc", "2025-01-01T02-00-00Z"} {
		if s.Back = bad; s.playBack(t.Context()) == nil {
			t.Errorf("%q was played back", bad)
		}
	}
}

func TestTheNextTime(t *testing.T) {
	at := 2 * time.Hour
	for now, want := range map[string]string{
		"2026-12-31T01:59:59Z":      "2026-12-31T02:00:00Z",
		"2026-12-31T02:00:00Z":      "2027-01-01T02:00:00Z",
		"2026-12-31T05:00:00+04:00": "2026-12-31T02:00:00Z",
	} {
		n, err := time.Parse(time.RFC3339, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := next(n, at).Format(time.RFC3339); got != want {
			t.Errorf("after %s comes %s and not %s", now, got, want)
		}
	}
}

// The same with the real program: AGENITY_TEST_NEO4J is its folder, and JAVA_HOME its Java.
func TestTheRealNeo4jIsCopiedAndPlayedBack(t *testing.T) {
	home := os.Getenv("AGENITY_TEST_NEO4J")
	if home == "" {
		t.Skip("AGENITY_TEST_NEO4J is not set")
	}
	dir := t.TempDir()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	bolt := l.Addr().String()
	l.Close()
	var conf strings.Builder
	for _, d := range []string{"conf", "data", "logs", "run", "import", "copies"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains([]string{"conf", "copies"}, d) {
			fmt.Fprintf(&conf, "server.directories.%s=%s\n", d, filepath.Join(dir, d))
		}
	}
	fmt.Fprintf(&conf, "server.directories.transaction.logs.root=%s\nserver.bolt.listen_address=%s\nserver.http.enabled=false\nserver.https.enabled=false\n"+
		"dbms.usage_report.enabled=false\nserver.memory.heap.max_size=512m\nserver.memory.pagecache.size=64m\n", filepath.Join(dir, "data", "transactions"), bolt)
	write(t, filepath.Join(dir, "conf", "neo4j.conf"), conf.String())
	write(t, filepath.Join(dir, "password"), "made-up-word")
	t.Setenv("NEO4J_HOME", home)
	t.Setenv("NEO4J_CONF", filepath.Join(dir, "conf"))
	settings := Settings{
		// As the image does it: the password at the first start, and then the server.
		Start: []string{script(t, "start", `p="$(cat "$NEO4J_AUTH_PATH")"
"$NEO4J_HOME/bin/neo4j-admin" dbms set-initial-password "${p#neo4j/}" >/dev/null 2>&1
exec "$NEO4J_HOME/bin/neo4j" console
`)},
		Admin: filepath.Join(home, "bin", "neo4j-admin"), Bolt: bolt,
		Password: filepath.Join(dir, "password"), Auth: filepath.Join(dir, "auth"),
		Copies: filepath.Join(dir, "copies"), Keeps: 7, At: time.Until(time.Now().UTC().Truncate(day)) + 48*time.Hour - time.Hour, Say: t.Logf,
	}
	// The same Store all the time, as while Agenity runs.
	store, err := graph.Open(graph.Options{Address: "bolt://" + bolt, Password: settings.Password})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close(t.Context())
	upTo := func() int64 {
		t.Helper()
		n, err := store.Begin(t.Context(), "one")
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	take := func(upTo int64, address string) {
		t.Helper()
		says := []memory.Says{{ID: upTo, Kind: memory.Names, Target: "name:somebody"}}
		if err := store.Take(t.Context(), "one", upTo, []memory.Held{{Address: address, Source: upTo, Set: 1, Kind: "document", Says: says}}, nil); err != nil {
			t.Fatal(err)
		}
	}
	runs := func(s *Server, due chan time.Time, do func()) {
		t.Helper()
		ended := make(chan error, 1)
		go func() { ended <- s.serve(t.Context(), due) }()
		eventually(t, "it answers", func() bool {
			select {
			case err := <-ended:
				t.Fatalf("it ended: %v", err)
			default:
			}
			_, err := store.Begin(t.Context(), "one")
			return err == nil
		})
		do()
		due <- time.Now()
		if err := <-ended; err != nil {
			t.Fatal(err)
		}
	}
	s, due := &Server{Settings: settings}, make(chan time.Time, 1)
	if err := s.password(); err != nil {
		t.Fatal(err)
	}
	runs(s, due, func() { take(1, "file:first.md") })
	began := time.Now()
	if _, err := s.copy(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Logf("copied in %s", time.Since(began))
	runs(s, due, func() {
		if upTo() != 1 {
			t.Error("the copy changed what is there")
		}
		take(2, "file:second.md")
	})
	s.Back = names(t, s)[0]
	if err := s.playBack(t.Context()); err != nil {
		t.Fatal(err)
	}
	runs(s, due, func() {
		if got := upTo(); got != 1 {
			t.Errorf("it has everything up to %d and not up to 1, as the copy", got)
		}
		take(3, "file:third.md") // and it goes on
	})
}
