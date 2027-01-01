package rules

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Which changes somebody reads a second time who has not built them (docs/adr/0085): those whose ticket has one of some labels, and those that touch
// one of some paths. Everything else goes without it, because reading everything again is slow and dear. Empty lists mean that nobody reads.

// InReading is the area of these rules. ByLabel and ByPath are its two lists.
const (
	InReading = "second-reader"
	ByLabel   = "labels"
	ByPath    = "paths"
)

// shippedCostly are few, and a mistake in each of them is costly: access and keys, money, data that can be lost.
var shippedCostly = []List{
	{ID: ByLabel, Is: []string{"security", "access", "payments", "migration"}},
	{ID: ByPath, Is: []string{"auth/", "login/", "permissions/", "rights/", "secrets/", "payments/", "billing/", "migrations/"}},
}

const (
	mostInList   = 40
	longestEntry = 120
)

// List is one of the two.
type List struct {
	ID       string
	Is, Base []string // what holds, and what holds when it goes back
	Own      *Rule    // a person has set it here
}

// Costly are both lists, as they hold in a project or with "" in all.
func (b *Book) Costly(project string) (all []List) {
	for _, one := range shippedCostly {
		is := List{ID: one.ID, Is: one.Is, Base: one.Is}
		if set, there := b.own(InReading, "")[one.ID]; there && project != "" {
			is.Is, is.Base = Entries(set.Value), Entries(set.Value)
		}
		if set, there := b.own(InReading, project)[one.ID]; there {
			is.Is, is.Own = Entries(set.Value), &set
		}
		all = append(all, is)
	}
	return all
}

// IsCostly says why a change needs a second reader, or "". labels are those of its ticket, files those that it touches.
func (b *Book) IsCostly(project string, labels, files []string) string {
	return WhyCostly(b.Costly(project), labels, files)
}

// WhyCostly is the same by lists that were asked for already.
func WhyCostly(lists []List, labels, files []string) string {
	for _, one := range lists {
		for _, entry := range one.Is {
			switch one.ID {
			case ByLabel:
				if slices.ContainsFunc(labels, func(l string) bool { return strings.EqualFold(l, entry) }) {
					return fmt.Sprintf("it has the label “%s”", entry)
				}
			case ByPath:
				is, err := pattern(entry)
				if err != nil {
					continue
				}
				if i := slices.IndexFunc(files, is.MatchString); i >= 0 {
					return "it changes " + files[i]
				}
			}
		}
	}
	return ""
}

// ChangeCostly sets a list for a project, or with "" for all. What holds there without it is going back.
func (b *Book) ChangeCostly(ctx context.Context, by, project, id string, entries []string) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	all := b.Costly(project)
	i := slices.IndexFunc(all, func(one List) bool { return one.ID == id })
	if i < 0 {
		return Refusal("There is no such list.")
	}
	is, next := all[i], []string{}
	for _, entry := range entries {
		entry = strings.Join(strings.Fields(entry), " ")
		if entry == "" || slices.ContainsFunc(next, func(has string) bool { return strings.EqualFold(has, entry) }) {
			continue
		}
		if utf8.RuneCountInString(entry) > longestEntry {
			return Refusal(fmt.Sprintf("“%s …” is too long: at most %d letters.", string([]rune(entry)[:30]), longestEntry))
		}
		if id == ByPath {
			if strings.Trim(entry, "*/. ") == "" {
				return Refusal("“" + entry + "” is every file. Name a folder, like payments/, or files, like *.sql.")
			}
			if _, err := pattern(entry); err != nil {
				return Refusal("“" + entry + "” cannot be read as a path.")
			}
		}
		next = append(next, entry)
	}
	if len(next) > mostInList {
		return Refusal(fmt.Sprintf("These are too many: at most %d.", mostInList))
	}
	c := b.changes(by, project)
	switch {
	case slices.Equal(next, is.Base):
		if is.Own == nil {
			return nil
		}
		c.out(InReading, id)
	case slices.Equal(next, is.Is):
		return nil
	default:
		c.set(InReading, id, listed(next), listed(is.Is), listed(shippedCostly[i].Is))
	}
	return c.write(ctx)
}

// CostlyBack takes back both lists of a project, or with "" those of all.
func (b *Book) CostlyBack(ctx context.Context, by, project string) error {
	for _, one := range b.Costly(project) {
		if one.Own == nil {
			continue
		}
		if err := b.ChangeCostly(ctx, by, project, one.ID, one.Base); err != nil {
			return err
		}
	}
	return nil
}

func listed(entries []string) string {
	b, _ := json.Marshal(entries)
	return string(b)
}

// Entries are those of a list as it was written down.
func Entries(value string) []string {
	all := []string{}
	_ = json.Unmarshal([]byte(value), &all)
	return all
}

// pattern reads a path as a .gitignore does: “payments/” is a folder of that name anywhere with all that is in it, “*.sql” a file anywhere, and with a
// slash in the middle it begins at the top. Big and small letters are the same.
func pattern(entry string) (*regexp.Regexp, error) {
	folder := strings.HasSuffix(entry, "/")
	inside := strings.TrimSuffix(entry, "/")
	top := strings.Contains(inside, "/")
	inside = strings.TrimPrefix(path.Clean("/"+inside), "/")
	var is strings.Builder
	if is.WriteString("(?i)^"); !top {
		is.WriteString("(?:.*/)?")
	}
	for rest := inside; rest != ""; {
		part, next := "", 1
		switch {
		case strings.HasPrefix(rest, "**/"):
			part, next = "(?:.*/)?", 3
		case strings.HasPrefix(rest, "**"):
			part, next = ".*", 2
		case rest[0] == '*':
			part = "[^/]*"
		case rest[0] == '?':
			part = "[^/]"
		default:
			if next = strings.IndexAny(rest, "*?"); next < 0 {
				next = len(rest)
			}
			part = regexp.QuoteMeta(rest[:next])
		}
		is.WriteString(part)
		rest = rest[next:]
	}
	if folder {
		is.WriteString("/.*$")
	} else {
		is.WriteString("(?:/.*)?$")
	}
	return regexp.Compile(is.String())
}

// costlyText are both lists, to read below who does what. It is "" while they are as shipped.
func (b *Book) costlyText(project string) string {
	if !b.set(project, InReading) {
		return ""
	}
	says := func(entries []string) string {
		if len(entries) == 0 {
			return "none"
		}
		return "`" + strings.Join(entries, "`, `") + "`"
	}
	all := b.Costly(project)
	return "\n## What is read a second time\n\n- Tickets with one of these labels: " + says(all[0].Is) + "\n- Changes at one of these paths: " + says(all[1].Is) + "\n"
}
