package colleague

import (
	"encoding/json"
	"slices"
	"testing"
)

// What an agent has made comes as a file in version 1.0 of A2A and in the one before, or as a text with the name of a file.
// Its words stay words, and what lies at another address stays there.
func TestWhatComesWithAnAnswer(t *testing.T) {
	var is task
	if err := json.Unmarshal([]byte(`{"id":"1","status":{"state":"TASK_STATE_COMPLETED"},"artifacts":[
		{"artifactId":"a","parts":[{"text":"All is well."}]},
		{"artifactId":"b","name":"Load of the week","description":"By hour.","parts":[
			{"text":"Two peaks."},
			{"raw":"PGgxPkxvYWQ8L2gxPg==","filename":"load.html","mediaType":"text/html; charset=utf-8"},
			{"raw":"aA==","mediaType":"image/png"}]},
		{"artifactId":"c","parts":[{"kind":"file","file":{"name":"rows.csv","mimeType":"text/csv","bytes":"YSxi"}}]},
		{"artifactId":"d","parts":[{"text":"# Notes","filename":"notes.md"}, {"url":"https://files.example/big.pdf","filename":"big.pdf"}]}]}`), &is); err != nil {
		t.Fatal(err)
	}
	a := is.answer()
	if a.Words != "All is well.\nTwo peaks." {
		t.Errorf("its words are %q", a.Words)
	}
	if len(a.Made) != 3 {
		t.Fatalf("it has made %+v", a.Made)
	}
	names := func(m Made) (all []string) {
		for _, f := range m.Files {
			all = append(all, f.Name+"="+string(f.Content))
		}
		return all
	}
	if m := a.Made[0]; m.Title != "Load of the week" || m.Says != "By hour." || !slices.Equal(names(m), []string{"load.html=<h1>Load</h1>", "file.png=h"}) {
		t.Errorf("the first is %+v", m)
	}
	if m := a.Made[1]; !slices.Equal(names(m), []string{"rows.csv=a,b"}) {
		t.Errorf("the second is %+v", m)
	}
	if m := a.Made[2]; !slices.Equal(names(m), []string{"notes.md=# Notes"}) || !slices.Equal(m.Elsewhere, []string{"big.pdf"}) {
		t.Errorf("the third is %+v", m)
	}
}
