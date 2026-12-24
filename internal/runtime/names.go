package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxNameBytes leaves room for what is put around a name. A file name may have
// 255 bytes, and the longest one we make is <name>-<19 digits>.json.tmp.
const maxNameBytes = 200

// CheckName says why an agent, a team or a role cannot have this name, or returns
// nil. A name becomes part of paths, of a container's name and of command lines, so
// every way by which one comes in asks here. podman and docker take fewer names
// for a container and say so themselves.
func CheckName(name string) error {
	why := ""
	switch {
	case name == "":
		return errors.New("a name is required")
	case len(name) > maxNameBytes:
		why = fmt.Sprintf("it has more than %d bytes", maxNameBytes)
	case strings.ContainsAny(name, `/\`):
		why = `it contains "/" or "\"`
	case strings.Contains(name, ".."):
		why = `it contains ".."`
	case name[0] == '.' || name[0] == '-':
		why = "it begins with a dot or a dash"
	case !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl):
		why = "it contains a control character"
	default:
		return nil
	}
	return fmt.Errorf("%.40q cannot be the name of an agent, a team or a role: %s", name, why)
}

// IsPerson says whether the name stands for the person: what is sent to it lies in
// the person's inbox, and a message from it counts as the person's.
func IsPerson(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return name == "operator" || name == "human"
}

// lookAlikes are the letters that look like a Latin one of "operator" or "human".
var lookAlikes = strings.NewReplacer("а", "a", "α", "a", "е", "e", "ε", "e", "һ", "h", "н", "h", "η", "h", "м", "m", "μ", "m",
	"ν", "n", "о", "o", "ο", "o", "р", "p", "ρ", "p", "т", "t", "τ", "t")

// looksLikePerson says whether somebody who reads the name can take it for one of
// those above, apart from the case, from signs around it, and from what is not seen.
func looksLikePerson(name string) bool {
	name = strings.Map(func(c rune) rune {
		if unicode.In(c, unicode.Cf, unicode.Mn, unicode.Other_Default_Ignorable_Code_Point) {
			return -1
		}
		return unicode.ToLower(c)
	}, name)
	return IsPerson(strings.TrimFunc(lookAlikes.Replace(name), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) }))
}

// CheckRole is CheckName for a role, which may be missing.
func CheckRole(role string) error {
	if role == "" {
		return nil
	}
	return CheckName(role)
}

// AllowedNames gives names that were saved before they were checked the ones
// under which they come back: a name that is allowed stays, and another one
// becomes the nearest that is allowed and that none of the others has.
func AllowedNames(saved []string) map[string]string {
	return allowedNames(saved, func(old, name string) bool { return false })
}

// allowedNames also asks whether somebody who is not saved has the name.
func allowedNames(saved []string, elses func(old, name string) bool) map[string]string {
	now, taken := map[string]string{}, map[string]bool{}
	for _, name := range saved {
		if CheckName(name) == nil {
			now[name], taken[name] = name, true
		}
	}
	for _, name := range saved {
		if now[name] != "" {
			continue
		}
		near := strings.Map(func(c rune) rune {
			if c == '/' || c == '\\' || c == utf8.RuneError || unicode.IsControl(c) {
				return '-'
			}
			return c
		}, name)
		for strings.Contains(near, "..") {
			near = strings.ReplaceAll(near, "..", ".")
		}
		near = strings.TrimLeft(near, ".-")
		for len(near) > maxNameBytes-len("-9999") {
			_, last := utf8.DecodeLastRuneInString(near)
			near = near[:len(near)-last]
		}
		if near == "" {
			near = "unnamed"
		}
		free := near
		for n := 2; taken[free] || elses(name, free); n++ {
			free = fmt.Sprintf("%s-%d", near, n)
		}
		now[name], taken[free] = free, true
	}
	return now
}

// AgentsComeBack is AllowedNames for saved agents. An agent that gets another
// name keeps its home, where its conversations are, and gets nobody else's: a
// name with a home is taken. The file "was" beside the home holds the old name,
// for a daemon that ends before the new one is saved.
func (r *Runtime) AgentsComeBack(saved []string) map[string]string {
	dir := func(name string) string { return filepath.Join(r.stateDir, "agents", name) }
	now := allowedNames(saved, func(old, name string) bool {
		if _, err := os.Lstat(dir(name)); err != nil {
			return false
		}
		was, err := os.ReadFile(filepath.Join(dir(name), "was"))
		return err != nil || string(was) != old
	})
	for old, name := range now {
		if old == name {
			continue
		}
		fmt.Fprintf(os.Stderr, "[chepherd-names] the agent %q comes back as %q: its name is not allowed any more\n", old, name)
		if _, err := os.Lstat(dir(name)); err == nil {
			continue // it did so before
		}
		if r.hadOwnFolder(old) { // else nothing there is touched
			if err := os.Rename(dir(old), dir(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				fmt.Fprintf(os.Stderr, "[chepherd-names] %q starts with an empty home: %v\n", name, err)
			}
		}
		err := os.MkdirAll(dir(name), 0o700)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir(name), "was"), []byte(old), 0o600)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-names] the old name of %q is not kept: %v\n", name, err)
		}
	}
	return now
}

// hadOwnFolder says whether an agent with this old name had a folder in agents/
// that lay neither somewhere else nor in the one of another agent.
func (r *Runtime) hadOwnFolder(old string) bool {
	if !filepath.IsLocal(old) || filepath.Clean(old) != old {
		return false
	}
	for up := filepath.Dir(old); up != "."; up = filepath.Dir(up) {
		if _, err := os.Lstat(filepath.Join(r.stateDir, "agents", up, "home")); err == nil {
			return false
		}
	}
	return true
}
