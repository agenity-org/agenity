// Package builtin is for the tools that are part of the image of Agenity and do a job that another tool can do as well. Each is a folder
// in connectors/, whose code registers itself under the id of its connector.yaml. Whoever needs the job asks for what is registered, and
// names none of them. See docs/adr/0096-what-agenity-brings-along-is-a-connector-too.md.
package builtin

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"gopkg.in/yaml.v3"
)

// What can be chosen for a job beside a connector.
const (
	Nobody = "nobody" // the job is not done
	Gone   = "gone"   // who was chosen is not there any more
)

// Tools are those of one job. T is the port of that job.
type Tools[T any] struct {
	by    map[string]T
	names map[string]string
}

// Register adds a tool. file is its connector.yaml. It is called in an init(), so nobody reads at the same time.
func (t *Tools[T]) Register(file []byte, one T) {
	var is struct {
		ID   string `yaml:"id"`
		Name string `yaml:"name"`
	}
	if err := yaml.Unmarshal(file, &is); err != nil || is.ID == "" {
		panic(fmt.Sprintf("a tool has a connector.yaml without an id: %v", err))
	}
	if t.Has(is.ID) {
		panic("two tools are called " + is.ID)
	}
	if t.by == nil {
		t.by, t.names = map[string]T{}, map[string]string{}
	}
	t.by[is.ID], t.names[is.ID] = one, cmp.Or(is.Name, is.ID)
}

// Of is the tool of this connector.
func (t *Tools[T]) Of(id string) (one T, is bool) { one, is = t.by[id]; return one, is }

// Name is what people call it.
func (t *Tools[T]) Name(id string) string { return t.names[id] }

// Has says whether the image has the tool of this connector.
func (t *Tools[T]) Has(id string) bool { _, is := t.by[id]; return is }

// IDs are those of all of them, sorted.
func (t *Tools[T]) IDs() []string { return slices.Sorted(maps.Keys(t.by)) }
