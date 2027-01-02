package runtimehttp

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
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
	for _, one := range want["jobs"].([]any) {
		if now, does := one.(map[string]any)["now"].(map[string]any); does && !stays(now[""]) {
			now[""] = "" // nobody can do it then
		}
	}
	if !reflect.DeepEqual(is, want) {
		t.Errorf("%s is not what the daemon says any more: run this test with -update", path)
	}
}
