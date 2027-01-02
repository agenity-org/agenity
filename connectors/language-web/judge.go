package languageweb

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// What of the files of a package decides whether its check says yes, see docs/adr/0049.

// plainVersion is one that a registry has, or the project itself. All else names a folder, a server or another package.
var plainVersion = regexp.MustCompile(`^workspace:|^[\s\dxX*.^~<>=|v-]*(-[\w.]+)?(\+[\w.]+)?[\s\dxX*.^~<>=|v-]*$|^(latest|next)$`)

func packageParts(text string, does kits.Work) map[string]string {
	var all map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &all) != nil {
		return map[string]string{"": text}
	}
	parts := map[string]string{}
	var scripts map[string]string
	_ = json.Unmarshal(all["scripts"], &scripts)
	in, next := map[string]bool{}, []string{"prepare", "install", "preinstall", "postinstall"}
	for name := range scripts {
		if kits.Word(name).MatchString(does.Says) {
			next = append(next, name)
		}
	}
	for len(next) > 0 {
		name := next[0]
		next = next[1:]
		says, is := scripts[name]
		if in[name] || !is {
			continue
		}
		in[name], parts["scripts."+name] = true, says
		next = append(next, "pre"+name, "post"+name)
		for other := range scripts {
			if kits.Word(other).MatchString(says) {
				next = append(next, other)
			}
		}
	}
	for _, name := range []string{"jest", "vitest", "mocha", "ava", "eslintConfig", "eslintIgnore", "prettier", "stylelint", "overrides", "resolutions", "pnpm", "imports"} {
		if says := all[name]; len(says) > 0 {
			parts[name] = string(says)
		}
	}
	for _, of := range []string{"dependencies", "devDependencies", "optionalDependencies"} {
		var needs map[string]string
		_ = json.Unmarshal(all[of], &needs)
		for name, version := range needs {
			if !plainVersion.MatchString(version) {
				parts[of+"."+name] = version
			}
		}
	}
	return parts
}

// calledScripts are those of a package that commands come to.
func calledScripts(text, says string) (all string) {
	for part, does := range packageParts(text, kits.Work{Says: says}) {
		if strings.HasPrefix(part, "scripts.") {
			all += does + "\n"
		}
	}
	return all
}

var ofTests = regexp.MustCompile(`\btest\b`)

func whereItTests(text string, _ kits.Work) map[string]string {
	if !ofTests.MatchString(mask(text)) {
		return nil
	}
	return map[string]string{"": text}
}
