package rules

import (
	"context"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/texts"
)

// The texts that steer the work (docs/adr/0080): internal/texts says what each of them is and brings the shipped ones, and here is what
// persons have written in their place.

// InTexts is the area of these rules, with the ID of the text as the key.
const InTexts = "texts"

// TextIn is a text as it holds in a layer.
type TextIn struct {
	texts.Text
	Is  string
	Set *Setting // it was changed in this layer, and what holds without that
	Org *Rule    // in a project where it was not: it was changed for all projects
}

// Text is a text as it holds in a project, or with "" in all, with its marks.
func (b *Book) Text(project string, id texts.ID) string {
	t, is := texts.Of(id)
	if !is {
		return ""
	}
	if b != nil {
		b.mu.RLock()
		defer b.mu.RUnlock()
		for _, at := range []string{project, ""} {
			if at == "" && t.Only || at != "" && t.All {
				continue
			}
			if rule, set := b.all[place{InTexts, at, string(id)}]; set && (t.ID.Shipped() == "" || t.Lacks(rule.Value) == "") { // a newer version can need another mark
				return rule.Value
			}
		}
	}
	return id.Shipped()
}

// Texts are all of them as they hold in a project, or with "" in all.
func (b *Book) Texts(project string) (all []TextIn) {
	own, org := b.own(InTexts, project), b.own(InTexts, "")
	for _, t := range texts.Register {
		if t.Only && project == "" {
			continue
		}
		one := TextIn{Text: t, Is: b.Text(project, t.ID)}
		if rule, is := own[string(t.ID)]; is && rule.Value == one.Is && (project == "" || !t.All) {
			base := t.ID.Shipped()
			if project != "" && !t.Only {
				base = b.Text("", t.ID)
			}
			one.Set = &Setting{Is: rule.Value, Base: base, Rule: rule}
		} else if rule, is := org[string(t.ID)]; is && project != "" && rule.Value == one.Is {
			one.Org = &rule
		}
		all = append(all, one)
	}
	return all
}

func (b *Book) textIn(project, id string) (one TextIn, err error) {
	if t, is := texts.Of(texts.ID(id)); is && t.Only && project == "" {
		return one, Refusal("This one belongs to a project. Choose the project first.")
	}
	all := b.Texts(project)
	i := slices.IndexFunc(all, func(t TextIn) bool { return string(t.ID) == id })
	switch {
	case i < 0:
		return one, Refusal("There is no such text.")
	case all[i].All && project != "":
		return one, Refusal("This one holds for all projects, so it is changed for all of them.")
	}
	return all[i], nil
}

// ChangeText puts the text of a person in the place of the one that holds, for a project or with "" for all. What holds without it is going
// back.
func (b *Book) ChangeText(ctx context.Context, by, project, id, text string) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	one, err := b.textIn(project, id)
	if err != nil {
		return err
	}
	if text = plainText(text); text == one.Is {
		return nil
	}
	if why := one.Lacks(text); why != "" {
		return Refusal(why)
	}
	base := one.Is
	if one.Set != nil {
		base = one.Set.Base
	}
	c := b.changes(by, project)
	if text == base {
		c.out(InTexts, id)
	} else {
		c.set(InTexts, id, text, one.Is, one.ID.Shipped())
	}
	return c.write(ctx)
}

// plainText is a text as it is kept: what a page or a file puts at its end changes nothing.
func plainText(text string) string {
	return strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(text, "\r\n", "\n"), ""))
}

// TextBack takes the text of a layer back, or with no ID all of them.
func (b *Book) TextBack(ctx context.Context, by, project, id string) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	c := b.changes(by, project)
	if id == "" {
		for _, one := range b.Texts(project) {
			if one.Set != nil {
				c.out(InTexts, string(one.ID))
			}
		}
		return c.write(ctx)
	}
	one, err := b.textIn(project, id)
	if err != nil {
		return err
	}
	if one.Set == nil {
		return Refusal("This one was not changed here.")
	}
	c.out(InTexts, id)
	return c.write(ctx)
}

// TakesText takes over a text that a person had written at another place before. Nobody is named for it, its length counts no more, and what
// was written here since then stays.
func (b *Book) TakesText(ctx context.Context, project string, id texts.ID, text string) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	if text = plainText(text); text == "" || text == b.Text(project, id) {
		return nil
	}
	if _, set := b.own(InTexts, project)[string(id)]; set {
		return nil
	}
	c := b.changes("", project)
	c.set(InTexts, string(id), text, "", id.Shipped())
	return c.write(ctx)
}

// TextsText are the texts of a project that are not as shipped, to read.
func (b *Book) TextsText(project string) string {
	var t strings.Builder
	t.WriteString("# The texts that steer the work\n\nAgenity writes this file. The page Rules counts, under “Texts”: what is changed here changes nothing there. " +
		"Only what is not as shipped stands here. What is in braces is filled in when somebody reads it.\n")
	for _, one := range b.Texts(project) {
		if one.Is != one.ID.Shipped() {
			t.WriteString("\n## " + one.Name + "\n\n" + one.Who + ".\n\n" + quoted(one.Is) + "\n")
		}
	}
	return t.String()
}

// quoted keeps the headings of a text apart from those of the file.
func quoted(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight("> "+line, " ")
	}
	return strings.Join(lines, "\n")
}
