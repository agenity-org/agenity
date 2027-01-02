package connectors

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/forge"
)

// What docs/PLUGINS.md shows is a file that Agenity reads, and it names each kind, form and variable that there is.
func TestThePageAboutConnectors(t *testing.T) {
	b, err := os.ReadFile("../../docs/PLUGINS.md")
	if err != nil {
		t.Fatal(err)
	}
	var read int
	for _, block := range strings.Split(string(b), "```yaml\n")[1:] {
		text, _, _ := strings.Cut(block, "```")
		if ids, is, err := connected([]byte(text)); is {
			if read++; err != nil || !slices.Equal(ids, []string{"dale"}) {
				t.Errorf("connected from the start: %v, %v", ids, err)
			}
			continue
		}
		c, err := Parse([]byte(text))
		if read++; err != nil || c.Name != "Dale" || len(c.Gives) != 1 || len(c.Faults) != 1 && !c.Gives[0].Voice.near() && c.Gives[0].Kind != Browser {
			t.Errorf("the file on the page: %v, %+v", err, c)
		}
	}
	if read != 4 {
		t.Errorf("%d files were read", read)
	}
	names := []string{accountVariable, "AGENITY_KIND", "AGENITY_SERVICE", "AGENITY_ADDRESS", "AGENITY_FIELD_", "AGENITY_REPOSITORY", "AGENITY_CONNECTORS_DIR"}
	for facts := range reflect.TypeFor[forge.Facts]().Fields() { // those that a file with an adapter may have
		if name := facts.Tag.Get("yaml"); !slices.Contains([]string{"hosts", "whole_host", "scheme", "headers", "unchanged", "public", "looks", "ssh", "registry", "workflow"}, name) {
			names = append(names, name)
		}
	}
	for _, k := range Kinds {
		names = append(append(names, k.ID), Forms(k.ID)...)
	}
	for _, name := range names {
		if !strings.Contains(string(b), "`"+name) {
			t.Errorf("the page does not say %s", name)
		}
	}
}
