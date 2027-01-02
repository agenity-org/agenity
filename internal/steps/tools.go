package steps

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Tool is a program that a connector brings into the box of a step, such as one that lays a version onto a cluster (docs/adr/0101).
type Tool struct {
	Name string
	// Sum is of a program that did not come with Agenity. A person has accepted a step with the one that there was then.
	Sum string
	// Off says why no step gets it now, "" when they do.
	Off string
}

func (s *Steps) tool(repo, name string) (is Tool, all []string, there bool) {
	if s.Tools == nil {
		return is, nil, false
	}
	for _, one := range s.Tools(repo) {
		if all = append(all, one.Name); one.Name == name {
			is, there = one, true
		}
	}
	return is, all, there
}

// pins writes down with which programs a step is accepted. One that is switched off can be: nothing runs by that.
func (s *Steps) pins(step *Step) error {
	step.ToolSums = nil
	for _, name := range step.Tools {
		is, all, there := s.tool(step.Repo, name)
		switch {
		case !there && len(all) == 0:
			return fmt.Errorf("the step needs the program %s, and no connector brings one", name)
		case !there:
			return fmt.Errorf("the step needs the program %s, and no connector brings it. There are: %s", name, strings.Join(all, ", "))
		case is.Sum != "":
			if step.ToolSums == nil {
				step.ToolSums = map[string]string{}
			}
			step.ToolSums[name] = is.Sum
		}
	}
	return nil
}

// equipped says why a step cannot run with the programs that there are now, nil when it can.
func (s *Steps) equipped(step Step) error {
	for _, name := range step.Tools {
		switch is, _, there := s.tool(step.Repo, name); {
		case !there:
			return fmt.Errorf("the step %s needs the program %s, and no connector brings it now", step.Name, name)
		case is.Off != "":
			return fmt.Errorf("the step %s needs the program %s, and %s", step.Name, name, is.Off)
		case is.Sum != step.ToolSums[name]:
			return fmt.Errorf("the program %s is another one than when the step %s was accepted. A person has to read the step and accept it once more", name, step.Name)
		}
	}
	return nil
}

// Check says why a template cannot become a step once a person has filled it in, nil when it can.
func (t Template) Check() error {
	try := t.Step
	try.Repo, try.Settings, try.Keys = "https://git.example.org/owner/name", slices.Clone(try.Settings), slices.Clone(try.Keys)
	try.Minutes, try.Place = cmp.Or(try.Minutes, 10), cmp.Or(try.Place, try.Name) // as Accept does
	for i := range try.Settings {
		if try.Settings[i].Text == "" {
			try.Settings[i].Text = "example.org"
		}
	}
	for i := range try.Keys {
		try.Keys[i].From = Source{Kind: FromGit}
	}
	if try = try.filled(); strings.ContainsAny(try.Does+try.Place, "{}") {
		return errors.New("what stands in { } is the name of one of its settings")
	}
	return try.Check()
}
