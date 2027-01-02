package connectors

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/webdav/webdavtest"
)

const folderFile = "version: agenity.org/v1\nkind: connector\nid: meadow\nname: Meadow\nabout: Folders for a test.\n" +
	"gives: [{kind: documents, form: webdav, address: \"{at}\"}]\nasks: [{id: account, name: Meadow account, fields: [{id: at, name: Where}, {id: key, name: Key, secret: true}]}]\n"

// What somebody finds at a service with documents is what their own account opens there, for the address that it was given for.
func TestTheWayToDocumentsIsThatOfWhoeverLooks(t *testing.T) {
	alone(t)
	there := webdavtest.New(t, "ann:good-and-long")
	there.Put("/plans/a.md", "one")
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	it, err := s.Read(Files{FileName: []byte(folderFile)}, map[string]string{"at": there.Address}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Yes(it, "a folder", "ann"); err != nil {
		t.Fatal(err)
	}
	s.Accounts(func(string, To) string { return "ann:good-and-long" }) // there is one of somebody
	all := s.DocumentServers()
	if len(all) != 1 || all[0] != (DocumentServer{"meadow", "meadow", "Meadow"}) {
		t.Fatalf("%+v", all)
	}
	var asked []string
	theirs := func(kind string, to To) string {
		asked = append(asked, kind+" "+strings.Join(to.origins(), " "))
		return "ann:good-and-long"
	}
	way, err := s.DocumentsAt("meadow", theirs)
	if err != nil {
		t.Fatal(err)
	}
	if in, err := way.List(t.Context(), "/"); err != nil || len(in) != 1 || in[0].Path != "/plans/" {
		t.Errorf("%v, %v", in, err)
	}
	if !slices.Equal(asked, []string{"meadow.account " + OriginOf(there.Address)}) {
		t.Errorf("the account goes with where it is for: %q", asked)
	}
	for name, theirs := range map[string]func(string, To) string{"somebody without one": func(string, To) string { return "" }, "nobody": nil} {
		if _, err := s.DocumentsAt("meadow", theirs); !errors.Is(err, ErrNoAccount) {
			t.Errorf("%s comes with the account of somebody else: %v", name, err)
		}
	}
	if err := s.Switch("meadow", Documents, "meadow", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DocumentsAt("meadow", theirs); !errors.Is(err, ErrNotOn) || len(s.DocumentServers()) != 0 {
		t.Errorf("it is switched off: %v", err)
	}
	if _, err := s.DocumentsAt("other", theirs); !errors.Is(err, ErrNotOn) {
		t.Error(err)
	}
}
