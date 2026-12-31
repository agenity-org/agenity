package credential

import (
	"slices"
	"strings"
)

// A list of logins is a table. The name of the secret stands at the top of a column, and the values stand below it with no
// name beside them. All that Agenity reads writes a table as Markdown does: "| ada | sunflower |".

type tableRow struct {
	from, to int
	cells    []string // folded
}

// inTables finds the rows that give a secret away.
func inTables(text string) (places [][2]int) {
	var rows []tableRow
	at := 0
	for _, line := range append(strings.SplitAfter(text, "\n"), "") {
		if row := (tableRow{at, at + len(line), cellsOf(line)}); len(row.cells) > 0 {
			rows = append(rows, row)
		} else {
			places = append(places, givenIn(rows)...)
			rows = nil
		}
		at += len(line)
	}
	return places
}

func cellsOf(line string) []string {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "|") {
		return nil
	}
	cells := strings.Split(strings.TrimSuffix(line[1:], "|"), "|")
	for i, c := range cells {
		cells[i] = strings.TrimSpace(fold(c))
	}
	return cells
}

// givenIn looks at the rows of one table.
func givenIn(rows []tableRow) (places [][2]int) {
	named, hasTop := map[int]name{}, len(rows) > 1 && isLine(rows[1])
	for i, row := range rows {
		gives := false
		for c, cell := range row.cells {
			if n, is := named[c]; is && i > 0 {
				words := tokens(cell)
				gives = gives || n.isWrittenAs(words, true) && (hasTop || words[0].isCode()) // without a line below the top nobody knows what is one
			}
		}
		if n, is := nameIn(row.cells[0]); is && len(row.cells) == 2 && (i > 0 || !hasTop) { // "| Password | sunflower |"
			gives = gives || n.isWrittenAs(tokens(row.cells[1]), true)
		}
		if gives {
			places = append(places, [2]int{row.from, row.to})
		}
		if i > 0 && hasTop {
			continue
		}
		for c, cell := range row.cells {
			if n, is := nameIn(cell); is {
				named[c] = n
			}
		}
	}
	return places
}

// isLine is for the line below the top of a table: "|---|:--|".
func isLine(row tableRow) bool {
	return !slices.ContainsFunc(row.cells, func(c string) bool { return c == "" || strings.Trim(c, "-:") != "" })
}

// nameIn says whether a cell is the name of a secret that people have, and nothing else: "Password", "New password (till)".
func nameIn(cell string) (name, bool) {
	for _, names := range []struct {
		all  []int
		sure bool
	}{{sure.FindStringSubmatchIndex(cell), true}, {maybe.FindStringSubmatchIndex(cell), false}} {
		m := names.all
		if m == nil {
			continue
		}
		n := name{before: cell[:m[2]], is: cell[m[2]:m[3]], after: cell[m[3]:], sure: names.sure}
		after := strings.TrimLeft(n.after, " *_`:")
		if (spoken.MatchString(n.is) || n.isPIN()) && len(tokens(n.before)) <= 3 && (after == "" || after[0] == '(') {
			return n, true
		}
	}
	return name{}, false
}
