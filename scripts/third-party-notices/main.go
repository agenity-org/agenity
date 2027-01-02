// Command third-party-notices writes THIRD_PARTY_NOTICES: the licence of everything
// that a release holds besides Agenity's own code. These are the Go modules that are
// linked into the program, Go itself, the npm packages in the built dashboard, the
// program that listens, the letters there, and what the tools in connectors/ bring along. It fails
// when one of them comes without a licence text.
//
// In the root of the repository, after `npm run build` in web:
//
//	go run ./scripts/third-party-notices
//
// With -check it writes nothing. It fails when the program holds no dashboard, or a
// module that the file does not name:
//
//	go run ./scripts/third-party-notices -check PROGRAM
package main

import (
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
)

const notices = "THIRD_PARTY_NOTICES"

// part is somebody else's work in a release.
type part struct {
	name, version string
	folders       []string // where its licence texts are, its own folder first
}

func (p part) title() string { return "==== " + strings.TrimSpace(p.name+" "+p.version) + "\n" }

func main() {
	program := flag.String("check", "", "check this `program` against "+notices)
	flag.Parse()
	do := write
	if *program != "" {
		do = func() error { return check(*program) }
	}
	if err := do(); err != nil {
		fmt.Fprintln(os.Stderr, "third-party-notices:", err)
		os.Exit(1)
	}
}

func write() error {
	modules, err := goModules()
	if err != nil {
		return err
	}
	packages, err := npmPackages("web/node_modules")
	if err != nil {
		return err
	}
	// The letters of the page and what tools in connectors/ bring along came as they are, and no list knows them.
	asTheyAre := []part{
		{"Archivo", "6.0.2 of @fontsource-variable/archivo", []string{"web/src/fonts"}},
	}
	brought, err := partsOfTools("connectors")
	if err != nil {
		return err
	}
	text, err := noticesOf(slices.Concat(modules, packages, asTheyAre, brought))
	if err != nil {
		return err
	}
	return os.WriteFile(notices, []byte(text), 0o644)
}

// partsOfTools are those of others that tools of the image and programs in the page bring along: each has its licences in a folder "licences", where a file ABOUT
// says in one line what they are for.
func partsOfTools(connectors string) (all []part, err error) {
	folders, err := filepath.Glob(filepath.Join(connectors, "*", "licences"))
	for _, folder := range folders {
		about, err := os.ReadFile(filepath.Join(folder, "ABOUT"))
		if err != nil {
			return nil, err
		}
		all = append(all, part{name: strings.TrimSpace(string(about)), folders: []string{folder}})
	}
	return all, err
}

// goModules are Go itself and the modules that are linked into the program, on any of
// the systems that .goreleaser.yml builds for.
func goModules() ([]part, error) {
	root, err := output(nil, "go", "env", "GOROOT")
	if err != nil {
		return nil, err
	}
	modules := map[string]part{}
	for _, system := range []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"} {
		goos, goarch, _ := strings.Cut(system, "/")
		out, err := output([]string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=0"}, "go", "list", "-deps",
			"-f", `{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}|{{$.Dir}}{{end}}{{end}}`, ".")
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			f := strings.Split(line, "|")
			m, known := modules[f[0]]
			if !known {
				m = part{f[0], f[1], []string{f[2]}}
			}
			// A folder in a module may have a licence of its own.
			for dir := f[3]; len(dir) > len(f[2]); dir = filepath.Dir(dir) {
				if !slices.Contains(m.folders, dir) {
					m.folders = append(m.folders, dir)
				}
			}
			modules[f[0]] = m
		}
	}
	parts := []part{{"Go", runtime.Version(), []string{strings.TrimSpace(root)}}}
	for _, name := range slices.Sorted(maps.Keys(modules)) {
		parts = append(parts, modules[name])
	}
	return parts, nil
}

func output(env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env, cmd.Stderr = append(os.Environ(), env...), os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w", strings.Join(cmd.Args[:2], " "), err)
	}
	return string(out), nil
}

// npmPackages are the packages in the built dashboard. web/astro.config.mjs lists them
// during the build: nobody else knows what is left of web/node_modules in the page. The
// list lacks what the two builders add themselves and not from a file: Astro its script
// for the islands, Vite its loader for parts of the page.
func npmPackages(nodeModules string) ([]part, error) {
	var folders []string
	if err := readJSON(filepath.Join(nodeModules, "packages-in-the-page.json"), &folders); err != nil {
		return nil, fmt.Errorf("which packages the dashboard holds is not known, run `npm run build` in web: %w", err)
	}
	if len(folders) == 0 {
		return nil, errors.New("the build of the dashboard has listed no package")
	}
	folders = append(folders, "astro", "vite")
	slices.Sort(folders)
	folders = slices.Compact(folders)
	var parts []part
	for _, folder := range folders {
		folder = filepath.Join(nodeModules, folder)
		var p struct{ Name, Version string }
		if err := readJSON(filepath.Join(folder, "package.json"), &p); err != nil {
			return nil, err
		}
		parts = append(parts, part{p.Name, p.Version, []string{folder}})
	}
	return parts, nil
}

func readJSON(file string, into any) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, into)
}

func noticesOf(parts []part) (string, error) {
	var text strings.Builder
	text.WriteString("Agenity contains the following software of others, each under its own licence.\n")
	for _, p := range parts {
		text.WriteString("\n" + p.title())
		licensed := false
		for _, folder := range p.folders {
			files, err := os.ReadDir(folder)
			if err != nil {
				return "", err
			}
			for _, f := range files {
				if !isNotice.MatchString(f.Name()) || isCode.MatchString(f.Name()) || f.IsDir() {
					continue
				}
				b, err := os.ReadFile(filepath.Join(folder, f.Name()))
				if err != nil {
					return "", err
				}
				if folder == p.folders[0] && isLicence.MatchString(f.Name()) && len(strings.TrimSpace(string(b))) > 0 {
					licensed = true
				}
				name, err := filepath.Rel(p.folders[0], filepath.Join(folder, f.Name()))
				if err != nil {
					return "", err
				}
				text.WriteString("\n-- " + filepath.ToSlash(name) + "\n\n" + strings.TrimSpace(string(b)) + "\n")
			}
		}
		if !licensed {
			return "", fmt.Errorf("%s %s has no licence text in %s", p.name, p.version, p.folders[0])
		}
	}
	return text.String(), nil
}

// A NOTICE has to go along with the licence, but it is none.
var (
	isLicence = regexp.MustCompile(`(?i)^(licen[cs]e|copying|unlicense)([-._].*)?$`)
	isNotice  = regexp.MustCompile(`(?i)^(licen[cs]e|copying|unlicense|notice|copyright)([-._].*)?$`)
	isCode    = regexp.MustCompile(`\.(go|[cm]?[jt]s|json)$`)
)

func check(program string) error {
	info, err := buildinfo.ReadFile(program)
	if err != nil {
		return err
	}
	if !slices.Contains(info.Settings, debug.BuildSetting{Key: "-tags", Value: "dashboard"}) {
		return fmt.Errorf("%s is built without the tag dashboard", program)
	}
	text, err := os.ReadFile(notices)
	if err != nil {
		return err
	}
	return missing(info, string(text))
}

// missing says which modules of the program the text does not name.
func missing(info *buildinfo.BuildInfo, text string) error {
	var err error
	for _, m := range info.Deps {
		if p := (part{name: m.Path, version: m.Version}); !strings.Contains(text, "\n"+p.title()) {
			err = errors.Join(err, fmt.Errorf("%s does not name %s %s", notices, m.Path, m.Version))
		}
	}
	return err
}
