package trouble

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

type lite int

func (l lite) Code() int     { return int(l) }
func (l lite) Error() string { return fmt.Sprintf("disk I/O error (%d)", int(l)) }

func TestAFullDiskIsOneSentence(t *testing.T) {
	for name, c := range map[string]struct {
		err         error
		full, store bool
	}{
		"nothing":                   {nil, false, false},
		"the words of Agenity":      {errors.New("this name is taken"), false, false},
		"the file system":           {&fs.PathError{Op: "write", Path: "/x", Err: syscall.ENOSPC}, true, true},
		"over a quota":              {fmt.Errorf("it cannot be kept: %w", syscall.EDQUOT), true, true},
		"another file":              {&fs.PathError{Op: "open", Path: "/x", Err: syscall.EACCES}, false, false},
		"SQLite is full":            {fmt.Errorf("sqlite ledger Append: %w", lite(13)), true, true},
		"SQLite cannot write":       {fmt.Errorf("sqlite ledger Append: %w", lite(778)), true, true},
		"SQLite cannot make sure":   {lite(1034), true, true},
		"SQLite cannot read":        {lite(266), false, true},
		"SQLite waits":              {lite(5), false, true},
		"PostgreSQL is full":        {fmt.Errorf("postgres ledger Append: %w", &pgconn.PgError{Code: "53100"}), true, true},
		"PostgreSQL has another no": {&pgconn.PgError{Code: "40001"}, false, true},
	} {
		if IsFull(c.err) != c.full || OfTheStore(c.err) != c.store {
			t.Errorf("%s: full %v, of the store %v", name, IsFull(c.err), OfTheStore(c.err))
		}
	}
	if got := NotKept(lite(778)); got != Full {
		t.Errorf("a full disk: %q", got)
	}
	if got := NotKept(lite(5)); got != "Agenity could not write this down. "+Later {
		t.Errorf("something else: %q", got)
	}
}

// A sentence that only names the log helps nobody who reads it on a page: not who has no log, and not who could try again.
func TestNoAnswerOnlyNamesTheLog(t *testing.T) {
	only := regexp.MustCompile(`"[^"\n]*[Tt]he log (of Agenity )?says (why|which|in which)`)
	seen := 0
	err := filepath.WalkDir("..", func(path string, f fs.DirEntry, err error) error {
		if err != nil || f.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		seen++
		text, err := os.ReadFile(path)
		if found := only.Find(text); found != nil {
			t.Errorf("%s: %s. Say what the person can do (trouble.Says)", path, found)
		}
		return err
	})
	if err != nil || seen < 100 {
		t.Fatal(seen, err)
	}
}
