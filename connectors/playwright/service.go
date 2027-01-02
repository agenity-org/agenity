// Package playwright says which files the Chromium of a version of Playwright is. How a project names its version, and what Playwright
// writes when it misses something, stands in connector.yaml.
package playwright

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha512"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/agenity-org/agenity/internal/browsers"
)

//go:embed connector.yaml
var file []byte

func init() { browsers.Built.Register(file, usual) }

// stores are where the files lie. Of each kind the second one is asked only when the first fails.
type stores struct {
	packages string   // the registry of npm
	google   []string // Chrome for Testing, by its version
	builds   []string // what Playwright builds itself, by its number
}

var usual = stores{
	packages: "https://registry.npmjs.org/",
	google:   []string{"https://storage.googleapis.com/chrome-for-testing-public/", "https://cdn.playwright.dev/builds/cft/"},
	builds:   []string{"https://playwright.download.prss.microsoft.com/dbazure/download/playwright/", "https://cdn.playwright.dev/dbazure/download/playwright/"},
}

// mostPacked is what the package of Playwright unpacks to at most.
const mostPacked = 256 << 20

var aVersion = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)

// kinds are the parts. Playwright looks for each in a folder of its name and number.
var kinds = []struct {
	name, folder string
	is           *regexp.Regexp // its file
}{
	{"chromium", "chromium-", regexp.MustCompile(`^(?:(?:linux64|linux-arm64)/chrome|builds/chromium/%s/chromium)-linux(?:64|-arm64)?\.zip$`)},
	{"chromium-headless-shell", "chromium_headless_shell-", regexp.MustCompile(`^(?:(?:linux64|linux-arm64)/chrome|builds/chromium/%s/chromium)-headless-shell-linux(?:64|-arm64)?\.zip$`)},
	{"ffmpeg", "ffmpeg-", regexp.MustCompile(`^builds/ffmpeg/%s/ffmpeg-linux(?:-arm64)?\.zip$`)},
}

// placeOf is the name that Playwright has for a Linux with such a processor. The files are the same for every Linux.
var placeOf = map[string]string{"amd64": "ubuntu22.04-x64", "arm64": "ubuntu22.04-arm64"}

// Files reads out of the package of Playwright what it would fetch itself: the numbers stand in a file of their own,
// the addresses in its program, which is read and not run. The package has a sum in the registry.
func (s stores) Files(ctx context.Context, reads browsers.Reads, version, processor string) ([]browsers.File, error) {
	if !aVersion.MatchString(version) {
		return nil, fmt.Errorf("%q is no version of Playwright", version)
	}
	if placeOf[processor] == "" {
		return nil, fmt.Errorf("there is no Chromium for the processor %q", processor)
	}
	about, err := reads(ctx, s.packages+"playwright-core/"+version)
	if err != nil {
		return nil, err
	}
	var is struct{ Dist struct{ Integrity string } }
	if err := json.Unmarshal(about, &is); err != nil {
		return nil, err
	}
	sum, has := strings.CutPrefix(is.Dist.Integrity, "sha512-")
	if !has {
		return nil, errors.New("the registry gives no sum for playwright-core " + version)
	}
	packed, err := reads(ctx, s.packages+"playwright-core/-/playwright-core-"+version+".tgz")
	if err != nil {
		return nil, err
	}
	if got := sha512.Sum512(packed); base64.StdEncoding.EncodeToString(got[:]) != sum {
		return nil, errors.New("playwright-core " + version + " is not what the registry says: its sum is another one")
	}
	return s.parts(packed, placeOf[processor])
}

func (s stores) parts(packed []byte, place string) (all []browsers.File, err error) {
	unzipped, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	var list struct {
		Browsers []struct {
			Name, Revision, BrowserVersion string
			RevisionOverrides              map[string]string
		}
	}
	address := regexp.MustCompile(`["']` + regexp.QuoteMeta(place) + `["']:\s*(?:cftUrl\()?["']([^"'\n]+)["']`)
	named := map[string]string{} // by the kind
	files := tar.NewReader(io.LimitReader(unzipped, mostPacked))
	for {
		head, err := files.Next()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if head.Name == "package/browsers.json" {
			if err := json.NewDecoder(files).Decode(&list); err != nil {
				return nil, err
			}
			continue
		}
		if !strings.HasPrefix(head.Name, "package/lib/") || !strings.HasSuffix(head.Name, ".js") {
			continue
		}
		text, err := io.ReadAll(files)
		if err != nil {
			return nil, err
		}
		for _, is := range address.FindAllSubmatch(text, -1) {
			for _, kind := range kinds {
				if named[kind.name] == "" && kind.is.Match(is[1]) {
					named[kind.name] = string(is[1])
				}
			}
		}
	}
	number := func(name string) (revision, version string) {
		for _, one := range list.Browsers {
			if one.Name == name {
				return cmp.Or(one.RevisionOverrides[place], one.Revision), one.BrowserVersion
			}
		}
		return "", ""
	}
	for _, kind := range kinds {
		revision, version := number(kind.name)
		if revision == "" && kind.name == "chromium-headless-shell" { // it had no line of its own before 1.51
			revision, version = number("chromium")
		}
		file := named[kind.name]
		if file == "" && kind.name == "chromium-headless-shell" { // it came with 1.49
			continue
		}
		if file == "" || !regexp.MustCompile(`^\d+$`).MatchString(revision) {
			return nil, fmt.Errorf("this version of Playwright does not say in a way that Agenity knows where its %s lies", kind.name)
		}
		one := browsers.File{Folder: kind.folder + revision}
		if strings.HasPrefix(file, "builds/") {
			one.From = below(s.builds, fmt.Sprintf(file, revision))
		} else if regexp.MustCompile(`^\d+(\.\d+){3}$`).MatchString(version) {
			one.From = below(s.google, version+"/"+file)
		} else {
			return nil, fmt.Errorf("this version of Playwright names no version of its %s", kind.name)
		}
		all = append(all, one)
	}
	return all, nil
}

func below(stores []string, name string) (all []string) {
	for _, one := range stores {
		all = append(all, one+name)
	}
	return all
}
