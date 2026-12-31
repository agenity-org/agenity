package drive

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// aCopy gives a copy to whoever has the credential, after so many requests that go wrong.
func aCopy(t *testing.T, text string, wrong int32) *httptest.Server {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") != "Bearer its-own":
			http.Error(w, "who are you?", http.StatusUnauthorized)
		case n.Add(1) == 1 && wrong > 0: // the line is cut in the middle of it
			w.Header().Set("Content-Length", "1000")
			z := gzip.NewWriter(w)
			_, _ = z.Write([]byte(text[:len(text)/2]))
			_ = z.Flush()
			panic(http.ErrAbortHandler)
		case n.Load() <= wrong:
			http.Error(w, "not ready", http.StatusServiceUnavailable)
		case text == "":
			http.NotFound(w, r)
		default:
			z := gzip.NewWriter(w)
			_, _ = z.Write([]byte(text))
			_ = z.Close()
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// The program gets the whole copy, whatever went wrong before, and nothing of it stays beside the program.
func TestTheProgramGetsTheCopyOfItsConversation(t *testing.T) {
	dir, home := t.TempDir(), t.TempDir()
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "CHEPHERD_TOKEN=its-own"}
	text := strings.Repeat("My dog is called Rufus. ", 5000)
	b := &Brings{From: aCopy(t, text, 3).URL, With: [][]string{
		{"sh", "-c", "echo nothing to delete >&2; exit 4"},
		{"sh", "-c", `cp "$0" "$HOME/has"`, TheCopy},
	}}
	if err := b.gives(t.Context(), dir, env); err != nil {
		t.Fatal(err)
	}
	if has, _ := os.ReadFile(filepath.Join(home, "has")); string(has) != text {
		t.Errorf("it has %d of %d bytes", len(has), len(text))
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("there stays %v", left)
	}
}

func TestTheProgramDoesNotGetTheCopy(t *testing.T) {
	was := bringsWithin
	bringsWithin = 1500 * time.Millisecond
	t.Cleanup(func() { bringsWithin = was })
	touch := [][]string{{"sh", "-c", `touch "$HOME/called"`}}
	for _, c := range []struct {
		name, text, token string
		wrong             int32
		with              [][]string
		want              string // "" is no fault
	}{
		{"there is none", "", "its-own", 0, touch, ""},
		{"it is somebody else", "secret", "of-another", 0, touch, "401"},
		{"Agenity does not come back", "text", "its-own", 1000, touch, "503"},
		{"the program refuses it", "text", "its-own", 0, [][]string{{"sh", "-c", "echo no such version >&2; exit 1"}}, "no such version"},
		{"the program hangs", "text", "its-own", 0, [][]string{{"sh", "-c", "sleep 60 & wait"}}, "killed"},
		{"there is no such program", "text", "its-own", 0, [][]string{{"/no/such/program"}}, "no such file"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, home := t.TempDir(), t.TempDir()
			env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "CHEPHERD_TOKEN=" + c.token}
			began := time.Now()
			err := (&Brings{From: aCopy(t, c.text, c.wrong).URL, With: c.with}).gives(t.Context(), dir, env)
			if (err != nil) != (c.want != "") || err != nil && !strings.Contains(err.Error(), c.want) {
				t.Errorf("it says %v", err)
			}
			if took := time.Since(began); took > 10*time.Second {
				t.Errorf("the program waits %s for that", took)
			}
			if _, err := os.Stat(filepath.Join(home, "called")); err == nil {
				t.Error("the program was given something all the same")
			}
			if left, _ := os.ReadDir(dir); len(left) != 0 {
				t.Errorf("there stays %v", left)
			}
		})
	}
}

// The copy is there before the program begins, and a program that does not get it begins all the same.
func TestTheCopyComesBeforeTheProgram(t *testing.T) {
	for name, fault := range map[string]error{"it comes": nil, "it does not": errors.New("Error: Bad Request\n    at import (main.js:7)")} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			at := filepath.Join(dir, "order")
			ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
			defer stop()
			in, _ := io.Pipe()
			c := &Carrier{Dir: filepath.Join(dir, "said"), Command: []string{"sh", "-c", `echo program >> "$0"; sleep 60`, at}, Env: os.Environ(), In: in, Out: io.Discard,
				First: func(context.Context) error {
					time.Sleep(200 * time.Millisecond)
					return joinErr(fault, os.WriteFile(at, []byte("copy\n"), 0o600))
				}}
			go func() {
				for ctx.Err() == nil {
					if b, _ := os.ReadFile(at); strings.Contains(string(b), "program") {
						stop()
					}
					time.Sleep(10 * time.Millisecond)
				}
			}()
			if _, err := c.Run(ctx); err != nil {
				t.Fatal(err)
			}
			if b, _ := os.ReadFile(at); string(b) != "copy\nprogram\n" {
				t.Errorf("the order was %q", b)
			}
			s, err := openStore(c.Dir)
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			in2, said := &lines{s: s}, ""
			defer in2.close()
			for in2.seek(1); ; {
				if n, text, err := in2.read(); err != nil {
					t.Fatal(err)
				} else if text[0] == lineBegan {
					break
				} else {
					said += fmt.Sprintf("%d %s|", n, text)
				}
			}
			if want := map[bool]string{false: "", true: "1 SError: Bad Request|2 S    at import (main.js:7)|"}[fault != nil]; said != want {
				t.Errorf("before the program begins stands %q, want %q", said, want)
			}
		})
	}
}

func joinErr(first, second error) error {
	if first != nil {
		return first
	}
	return second
}
