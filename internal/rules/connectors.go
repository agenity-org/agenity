package rules

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
)

// Where a connector is used, and which of its tools somebody lets a project use without being asked again (docs/adr/0086). Both follow
// a project to its new name and end with it, as all rules do.

// InUsed is the area of the first, with the connector as the key: it counts in that project, or as a rule of the organization in every
// one. InTools is that of the second, with "server tool" as the key and the sum of the tool as the value.
const (
	InUsed  = "connector-used"
	InTools = "connector-tools"
)

// ToolYes is that a tool may be used in a project without a question.
type ToolYes struct {
	Project, Server, Tool string
	Rule                  // its Value is the sum of the tool to which somebody said yes
}

func aTool(server, tool string) string { return server + " " + tool }

// ofConnector says whether a server is one of this connector.
func ofConnector(server, connector string) bool {
	id, _, _ := strings.Cut(server, "/")
	return id == connector
}

var errNoBook = errors.New("the rules of this Agenity cannot be read")

// UsedIn is where a connector is used: in every project, and in which ones somebody has named.
func (b *Book) UsedIn(connector string) (every bool, in []string) {
	if b == nil {
		return false, nil
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for at := range b.all {
		switch {
		case at.area != InUsed || at.key != connector:
		case at.project == "":
			every = true
		default:
			in = append(in, at.project)
		}
	}
	slices.Sort(in)
	return every, in
}

// Uses says whether the agents of a project use a connector. Who is in no project uses none.
func (b *Book) Uses(project, connector string) bool {
	if project == "" {
		return false
	}
	every, in := b.UsedIn(connector)
	return every || slices.Contains(in, project)
}

// UseIn lets a project use a connector, or with "" every project, or takes that away. What was allowed of its tools ends where it is not
// used any more.
func (b *Book) UseIn(ctx context.Context, by, project, connector string, on bool) error {
	if b == nil {
		return errNoBook
	}
	b.turn.Lock()
	defer b.turn.Unlock()
	set, gone := map[string]Rule{}, []string{}
	if on {
		set[connector] = Rule{Value: yes, By: by, At: b.now()}
	} else {
		gone = append(gone, connector)
	}
	if err := b.write(ctx, InUsed, project, set, gone); err != nil || on {
		return err
	}
	return b.endTools(ctx, func(y ToolYes) bool { return ofConnector(y.Server, connector) && !b.Uses(y.Project, connector) })
}

// ToolYeses are those that hold for the tools of a connector, by project and tool.
func (b *Book) ToolYeses(connector string) []ToolYes {
	all := slices.DeleteFunc(b.toolYeses(), func(y ToolYes) bool { return !ofConnector(y.Server, connector) })
	slices.SortFunc(all, func(x, y ToolYes) int {
		return cmp.Or(strings.Compare(x.Project, y.Project), strings.Compare(x.Tool, y.Tool), strings.Compare(x.Server, y.Server))
	})
	return all
}

func (b *Book) toolYeses() (all []ToolYes) {
	if b == nil {
		return nil
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for at, one := range b.all {
		if at.area == InTools {
			server, tool, _ := strings.Cut(at.key, " ")
			all = append(all, ToolYes{at.project, server, tool, one})
		}
	}
	return all
}

// MayUse says whether somebody has allowed this tool, as it is now, in a project for good. A yes for it as it was before ends here.
func (b *Book) MayUse(ctx context.Context, project, server, tool, sum string) bool {
	is, known := b.own(InTools, project)[aTool(server, tool)]
	if known && is.Value != sum {
		_ = b.EndTool(ctx, project, server, tool) // it does not count either way
	}
	return known && is.Value == sum
}

// AllowTool notes that yes. It holds for one sum.
func (b *Book) AllowTool(ctx context.Context, by, project, server, tool, sum string) error {
	if b == nil || project == "" || sum == "" {
		return errors.New("nobody knows for which project this is")
	}
	b.turn.Lock()
	defer b.turn.Unlock()
	return b.write(ctx, InTools, project, map[string]Rule{aTool(server, tool): {Value: sum, By: by, At: b.now()}}, nil)
}

// EndTool takes it back.
func (b *Book) EndTool(ctx context.Context, project, server, tool string) error {
	if b == nil {
		return errNoBook
	}
	b.turn.Lock()
	defer b.turn.Unlock()
	return b.write(ctx, InTools, project, nil, []string{aTool(server, tool)})
}

// ConnectorGone ends all that stands here about a connector: one that somebody adds later under the same name begins anew. A job that it
// did is done by nobody until somebody chooses again.
func (b *Book) ConnectorGone(ctx context.Context, connector string) error {
	if b == nil {
		return nil
	}
	b.turn.Lock()
	defer b.turn.Unlock()
	every, in := b.UsedIn(connector)
	if every {
		in = append(in, "")
	}
	var no error
	for _, project := range in {
		no = errors.Join(no, b.write(ctx, InUsed, project, nil, []string{connector}))
	}
	return errors.Join(no, b.jobsWithout(ctx, connector), b.endTools(ctx, func(y ToolYes) bool { return ofConnector(y.Server, connector) }))
}

// endTools takes back what was allowed. The caller holds turn.
func (b *Book) endTools(ctx context.Context, which func(ToolYes) bool) (no error) {
	gone := map[string][]string{}
	for _, y := range b.toolYeses() {
		if which(y) {
			gone[y.Project] = append(gone[y.Project], aTool(y.Server, y.Tool))
		}
	}
	for _, project := range slices.Sorted(maps.Keys(gone)) {
		no = errors.Join(no, b.write(ctx, InTools, project, nil, gone[project]))
	}
	return no
}
