package languagepython

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// Some tests by their names, and a program that is broken for them on purpose (docs/adr/0049, 4).

// brokenPython stands in the place of each module. Its fault is none that a test expects: whoever waits
// for any Exception does not get it. It says that it was loaded, see read.
const brokenPython = `"""` + kits.BrokenWords + `"""


class AgenityBroken(BaseException):
    pass


def _breaks(*args, **more):
    raise AgenityBroken("` + kits.BrokenWords + `")


class _Nothing:
    __call__ = __iter__ = __next__ = __len__ = __bool__ = __contains__ = __getitem__ = _breaks
    __enter__ = __aenter__ = __await__ = __aiter__ = __int__ = __float__ = __index__ = _breaks
    __eq__ = __ne__ = __str__ = __format__ = __lt__ = __le__ = __gt__ = __ge__ = __add__ = __radd__ = _breaks

    __hash__ = object.__hash__

    def __mro_entries__(self, bases):
        return (object,)

    def __getattr__(self, name):
        return __getattr__(name)


def __getattr__(name):
    if name.startswith("__") and name.endswith("__"):
        raise AttributeError(name)
    return _Nothing()


print("` + loaded + `" + __name__, flush=True)
`

const loaded = kits.BrokenWords + ": "

func breaks(p kits.Program) []kits.Broken {
	broken := map[string]string{}
	for name, text := range p.Texts {
		if isSource(name) && p.Product(name) && strings.TrimSpace(mask(text)) != "" {
			broken[name] = brokenPython
		}
	}
	return []kits.Broken{{Files: broken}}
}

func fromHere(p kits.Program, dir string) bool {
	return p.HasOne(dir, "pyproject.toml", "requirements.txt", "pytest.ini", "setup.py", "setup.cfg", "tox.ini")
}

func call(a kits.Asked) []string {
	var files []string
	for _, one := range a.Ones {
		files = append(files, kits.Within(a.Dir, one.File))
	}
	slices.Sort(files)
	// It writes to where it is read, so a module can say that it was loaded.
	return slices.Concat(pytestOf(a.Check(), a.Texts["uv.lock"] != ""), []string{"-q", "-s", "-rA", "--tb=line", "--color=no", "--maxfail=0", "--continue-on-collection-errors"}, slices.Compact(files))
}

// calledSo is a word of a command that needs no shell.
var calledSo = regexp.MustCompile(`^[\w./@:+=-]+$`)

// pytestOf is how the check calls pytest, up to its name: `uv run --no-sync pytest`, `python -m pytest`.
func pytestOf(says string, locked bool) []string {
	for _, one := range regexp.MustCompile("[\"'\\n;&|()\\[\\]`]+").Split(says, -1) {
		words := strings.Fields(one)
		at := slices.IndexFunc(words, func(word string) bool { return path.Base(word) == "pytest" || path.Base(word) == "py.test" })
		for at > 0 && strings.Contains(words[0], "=") { // a variable, which stays with the check
			words, at = words[1:], at-1
		}
		if at < 0 || slices.ContainsFunc(words[:at+1], func(word string) bool { return !calledSo.MatchString(word) }) {
			continue
		}
		return words[:at+1]
	}
	if locked {
		return []string{"uv", "run", "--no-sync", "pytest"}
	}
	return []string{"python", "-m", "pytest"}
}

var (
	said    = regexp.MustCompile(`(?m)^(PASSED|FAILED|ERROR|XPASS) (\S+?\.py)::(\S+)`)
	imports = regexp.MustCompile(`(?m)^\s*(?:from\s+([\w.]+)\s+import|import\s+([\w.]+))`)
)

func read(a kits.Asked, text string) (heard kits.Heard) {
	broken := strings.Contains(text, loaded) // a module that lies here has said so
	for _, m := range said.FindAllStringSubmatch(text, -1) {
		is := map[string]kits.Colour{"PASSED": kits.Green, "XPASS": kits.Green, "FAILED": kits.Red, "ERROR": kits.Red}[m[1]]
		name, _, _ := strings.Cut(m[3], "[")
		name = name[strings.LastIndex(name, ":")+1:]
		heard.Tells(a, is, func(one kits.Test) bool { return one.Name == name && strings.HasSuffix("/"+one.File, "/"+m[2]) })
	}
	if broken {
		return heard
	}
	modules := map[string]bool{}
	for _, name := range a.Broken {
		for part := range strings.SplitSeq(strings.TrimSuffix(name, path.Ext(name)), "/") {
			modules[part] = true
		}
	}
	for i, is := range heard.Colours { // it looks at a module that is installed, and not at the one that lies here
		for _, m := range imports.FindAllStringSubmatch(a.Texts[a.Ones[i].File], -1) {
			if name, _, _ := strings.Cut(m[1]+m[2], "."); is == kits.Green && modules[name] && !slices.Contains(heard.Spared, i) {
				heard.Spared = append(heard.Spared, i)
			}
		}
	}
	return heard
}
