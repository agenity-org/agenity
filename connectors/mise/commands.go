package mise

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// What stands in mise.toml.

// writes writes the commands into the file, or adds to the one that is there what it lacks.
func writes(w kits.Writing) (done kits.Wrote, err error) {
	text := w.There
	if text == "" {
		text = "# The seven commands of this project. Agenity, a pipeline and you call the same ones: mise run check.\n" +
			"# What stands behind them is yours. A command that ends with " + strconv.Itoa(kits.None) + " says that there is none yet.\n"
	}
	ownTools := !hasTable(w.There, "tools")
	if ownTools {
		text += "\n[tools]\n"
		for _, t := range w.Tools {
			name := t.Name
			if !plainKey.MatchString(name) {
				name = quoted(name)
			}
			text += name + " = " + quoted(t.Version) + "\n"
		}
	}
	added := false
	for _, c := range w.Commands {
		if !hasTask(w.There, c.Name) {
			text, added = text+"\n"+task(c), true
		}
	}
	if added || ownTools {
		done.File = text
	}
	if w.Locked {
		return done, nil
	}
	if !ownTools {
		done.Notes = append(done.Notes, "The tools in "+commands+" are yours and have no lock file yet: run `mise lock` and commit "+lock+".")
		return done, nil
	}
	its := ""
	for _, t := range w.Tools {
		if t.Lock == "" {
			why := "No checksum of " + t.Name + " " + t.Version + " is known here"
			if t.Theirs {
				why = "The project names its own version of " + t.Name + ", " + t.Version
			}
			done.Notes = append(done.Notes, why+": run `agenity mise lock` and commit "+lock+", so that everybody gets the same one.")
			return done, nil
		}
		if its == "" {
			its = t.Lock
		} else if _, more, found := strings.Cut(t.Lock, "\n[["); found && !strings.Contains(its, "\n[["+more) {
			its += "\n[[" + more
		}
	}
	done.Lock = its
	return done, nil
}

func task(c kits.Command) string {
	name := c.Name
	if strings.Contains(name, ":") {
		name = quoted(name)
	}
	text := "[tasks." + name + "]\ndescription = " + quoted(c.Does) + "\n"
	if c.Lacks != "" {
		return text + "run = " + quoted("echo '"+c.Lacks+"' >&2; exit "+strconv.Itoa(kits.None)) + "\n"
	}
	if c.Needs != "" {
		text += "depends = [" + quoted(c.Needs) + "]\n"
	}
	if len(c.Run) == 1 {
		text += "run = " + quoted(c.Run[0]) + "\n"
	} else {
		text += "run = [\n"
		for _, r := range c.Run {
			text += "  " + quoted(r) + ",\n"
		}
		text += "]\n"
	}
	list := func(name string, all []string) {
		if len(all) > 0 {
			for i := range all {
				all[i] = quoted(all[i])
			}
			text += name + " = [" + strings.Join(all, ", ") + "]\n"
		}
	}
	list("sources", slices.Clone(c.Sources))
	list("outputs", slices.Clone(c.Outputs))
	return text
}

var plainKey = regexp.MustCompile(`^[\w-]+$`)

// quoted is a string of TOML. In these commands there is no sign that Go writes in another way.
func quoted(s string) string { return strconv.Quote(s) }

func hasTable(text, name string) bool {
	return regexp.MustCompile(`(?m)^\s*\[` + regexp.QuoteMeta(name) + `(\.[^\]]*)?\]`).MatchString(text)
}

// hasTask says whether mise.toml has a command. It can also stand as one line under [tasks].
func hasTask(text, name string) bool {
	n := `("` + regexp.QuoteMeta(name) + `"|'` + regexp.QuoteMeta(name) + `'`
	if !strings.Contains(name, ":") {
		n += `|` + regexp.QuoteMeta(name)
	}
	n += `)`
	if regexp.MustCompile(`(?m)^\s*\[\s*tasks\s*\.\s*` + n + `\s*\]`).MatchString(text) {
		return true
	}
	_, under, found := strings.Cut("\n"+text, "\n[tasks]")
	if end := strings.Index(under, "\n["); end >= 0 {
		under = under[:end]
	}
	return found && regexp.MustCompile(`(?m)^\s*`+n+`\s*(\.\s*run\s*)?=`).MatchString(under)
}

var (
	quotes     = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|'([^']*)'`)
	oneByOne   = regexp.MustCompile(`&&|\|\||;|\\n|\n`)
	onlySpeaks = regexp.MustCompile("^(true|:|exit 0|(echo|printf)\\b[^|>$(`]*)$")
)

// idle is for a check like `true` or `echo ok`, which needs no try.
func idle(text, command string) bool {
	_, task, found := strings.Cut(text, "[tasks."+command+"]")
	if !found {
		return false
	}
	if end := strings.Index(task, "\n["); end >= 0 {
		task = task[:end]
	}
	_, run, found := strings.Cut(task, "\nrun")
	if !found || strings.Contains(task, "\ndepends") {
		return false
	}
	words := 0
	for _, quote := range quotes.FindAllStringSubmatch(run, -1) {
		for _, one := range oneByOne.Split(quote[1]+quote[2], -1) {
			if one = strings.TrimSpace(one); one != "" && !onlySpeaks.MatchString(one) {
				return false
			}
			words++
		}
	}
	return words > 0
}

// none is a command that only says that there is none yet, see lacking.
var none = regexp.MustCompile(`^\s*(description\s*=[^\n]*\n)?\s*run\s*=\s*"echo '[^'\n]*' >&2; exit ` + strconv.Itoa(kits.None) + `"\s*$`)

// begins are the commands of a round that the text has. All that they reach decides with them.
func begins(text string) (all []string) {
	its := kits.Sections(text)
	for _, name := range []string{"setup", "check", "walk"} {
		if hasTask(text, name) && !none.MatchString(its["tasks."+name]) {
			all = append(all, name)
		}
	}
	return all
}

// reached are the tasks that a round comes to from these: a task that another one names runs with it.
func reached(all map[string]string, begins []string) map[string]bool {
	is := map[string]bool{}
	next := slices.Clone(begins)
	for len(next) > 0 {
		name := next[0]
		next = next[1:]
		if is[name] {
			continue
		}
		is[name] = true
		body := all["tasks."+name] + all["tasks"] + all[""] // a task can stand in one line there too
		for table := range all {
			other, task := strings.CutPrefix(table, "tasks.")
			if task && !is[other] && (strings.Contains(body, "*") || kits.Word(other).MatchString(body)) {
				next = append(next, other)
			}
		}
	}
	return is
}

var plainTool = regexp.MustCompile(`^\s*"?[\w-]+"?\s*=\s*"[\w.+-]+"\s*(#.*)?$`)

var taskAlias = regexp.MustCompile(`(?m)^\s*alias(es)?\s*=`) // it can be the name of another task

// parts are those that decide: all but the tasks that no round comes to, and tools of a plain version. A newer Go is no other judge, and one out of a
// folder of the project is.
func parts(text string, begins []string) map[string]string {
	all := kits.Sections(text)
	in := reached(all, begins)
	parts := map[string]string{}
	for table, body := range all {
		name, task := strings.CutPrefix(table, "tasks.")
		of, _, _ := strings.Cut(name, ".") // tasks.build.env is a part of build
		switch {
		case table == "tools":
			var left []string
			for line := range strings.Lines(body) {
				if !plainTool.MatchString(strings.TrimRight(line, "\n")) {
					left = append(left, line)
				}
			}
			if body = strings.Join(left, ""); body == "" {
				continue
			}
		case task && !in[name] && !in[of] && !taskAlias.MatchString(body), table == "tasks" && body == "":
			continue
		case task:
			table = name
		}
		parts[table] = body
	}
	return parts
}
