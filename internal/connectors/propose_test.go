package connectors

import (
	"os"
	"path/filepath"
	"testing"
)

// What an agent hands in waits beside the shelf, and is on it only after the yes of a person.
func TestAProposalIsNothingUntilAYes(t *testing.T) {
	s, dir := &Shelf{}, t.TempDir()
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	files, err := Template(Voice)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Propose(Files{FileName: []byte("kind: nothing")}, "ann"); err == nil || len(s.Proposals()) != 0 {
		t.Error("a file that is wrong was taken")
	}
	p, err := s.Propose(files, "ann")
	if err != nil || p.Name != "Example" || p.By != "ann" {
		t.Fatal(p, err)
	}
	if _, is := s.Get("example"); is {
		t.Error("it is on the shelf without a yes")
	}
	files["adapter.py"] = append(files["adapter.py"], "# better\n"...)
	better, err := s.Propose(files, "ann")
	if all := s.Proposals(); err != nil || len(all) != 1 || all[0].Sum != better.Sum {
		t.Errorf("%v, %v: the later one takes the place of the earlier", all, err)
	}
	if _, _, err := s.Proposed(p.Sum); err == nil {
		t.Error("the earlier one is still there")
	}
	if _, got, err := s.Proposed(better.Sum); err != nil || got.Sum() != files.Sum() {
		t.Error(err)
	}
	changed := filepath.Join(dir, "proposed", "example", "files", "adapter.py")
	if err := os.WriteFile(changed, []byte("something else"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Proposed(better.Sum); err == nil {
		t.Error("a folder that changed since is taken for the one that was handed in")
	}
	if is, err := s.Refuse(better.Sum); !is || err != nil || len(s.Proposals()) != 0 {
		t.Error(is, err, s.Proposals())
	}
}
