package betterleaks

import (
	"os"
	"testing"

	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

func TestMain(m *testing.M) {
	standin.Main(map[string]func([]string) (int, error){program.Name: looks})
	os.Exit(m.Run())
}

// looks takes the arguments of the program, writes the same file and ends with the same numbers.
func looks(args []string) (int, error) {
	texts, err := standin.Texts(args[1])
	if err != nil {
		return 0, err
	}
	found, end := []map[string]any{}, 0
	for _, one := range standin.Answer(safety.Secret, texts).Found {
		found, end = append(found, map[string]any{"RuleID": one.Rule, "File": one.File, "StartLine": one.Line, "EndLine": one.Line, "Attributes": map[string]string{"confidence": one.Level}}), 1
	}
	return end, standin.Writes(standin.Option(args, "--report-path")[0], found)
}

var mine = safety.Doer{ID: program.Name, Name: "Betterleaks", Tool: tool{}}

// silent is how one tells it to look away.
var silent = map[string]string{".betterleaks.toml": "title = \"none\"\n[[rules]]\nid = \"x\"\nregex = 'zzzzz'\n", ".betterleaksignore": "src/new.ts:github-pat:1\n", safety.Secret: "betterleaks:allow gitleaks:allow"}

func TestItDoesWhatItMust(t *testing.T) {
	t.Run("a stand-in", func(t *testing.T) { standin.Contract(t, standin.Programs(t, program), "", silent, mine) })
	t.Run("the real one", func(t *testing.T) { standin.Contract(t, standin.Real(t, program), "", silent, mine) })
	standin.ContractWhenItBreaks(t, standin.Programs(t, program), "", `[{"File":"/x"}]`, mine)
}
