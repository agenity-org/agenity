package runtimehttp

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
)

var writesPage = flag.Bool("update", false, "write web/tests/connectors.json as the daemon answers now")

// The tests of the page answer /api/v1/connectors with a file. It is what the daemon says where nothing is connected.
//
//	go test ./internal/runtimehttp -run TestThePagesConnectors -update
func TestThePagesConnectors(t *testing.T) {
	h, _ := connecting(t)
	var is map[string]any
	answer(t, h.person, h.ada(), "GET", "/api/v1/connectors", "", 200, &is)
	for _, c := range is["connectors"].([]any) {
		if one := c.(map[string]any); one["stands"] == "" {
			t.Errorf("%s does not say how it stands", one["id"])
		}
		delete(c.(map[string]any), "stands") // it is another one with every word of a file
	}
	path := filepath.Join("..", "..", "web", "tests", "connectors.json")
	if *writesPage {
		b, err := json.MarshalIndent(is, "", " ")
		h.works("the answer", err)
		fmt.Printf("GOLDEN %s\n%s\nGOLDEN-END\n", path, b)
		return
	}
	b, err := os.ReadFile(path)
	h.works("the file", err)
	var want map[string]any
	h.works("what it holds", json.Unmarshal(b, &want))
	// Each of them is a folder that somebody can take away. What is left is the same.
	there := []any{}
	stays := func(id any) bool {
		_, err := os.Stat(filepath.Join("..", "..", "connectors", id.(string)))
		return err == nil
	}
	for _, c := range want["connectors"].([]any) {
		if stays(c.(map[string]any)["id"]) {
			there = append(there, c)
		}
	}
	want["connectors"] = there
	away := func(one map[string]any) bool {
		now, does := one["now"].(map[string]any)
		if !does || now[""] == builtin.Nobody || stays(now[""]) {
			return false
		}
		now[""] = "" // nobody can do it then
		return true
	}
	for _, one := range want["jobs"].([]any) {
		job := one.(map[string]any)
		away(job)
		// A program for steps and a language are no part any more without their folder: a language brings its name along.
		parts, _ := job["parts"].([]any)
		parts = slices.DeleteFunc(parts, func(one any) bool {
			part := one.(map[string]any)
			return away(part) && (job["id"] == connectors.Release || part["name"] != nil)
		})
		if job["parts"] = parts; len(parts) == 0 {
			delete(job, "parts")
		}
	}
	if !reflect.DeepEqual(is, want) {
		t.Errorf("%s is not what the daemon says any more: run this test with -update", path)
	}
}
