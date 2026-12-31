package deploy

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const digest = "@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestWhichImagesAClusterFetches(t *testing.T) {
	for _, c := range []struct {
		said    Images
		version string
		is      Images
		from    string
	}{
		{version: "0.37.0", is: Images{"ghcr.io/agenity-org/agenity:v0.37.0", "ghcr.io/agenity-org/agenity-agent:v0.37.0"}, from: "ghcr.io"},
		{version: "v0.37.0", is: Images{"ghcr.io/agenity-org/agenity:v0.37.0", "ghcr.io/agenity-org/agenity-agent:v0.37.0"}, from: "ghcr.io"},
		// Whoever has copied them to a registry of their own says so, also for one of the two.
		{said: Images{Agents: "registry.example.org:5000/agents:1"}, version: "0.37.0",
			is: Images{"ghcr.io/agenity-org/agenity:v0.37.0", "registry.example.org:5000/agents:1"}, from: "ghcr.io registry.example.org:5000"},
		{said: Images{"registry.example.org/a" + digest, "ada/agents:1"}, version: "in-house-0.37.0-3f2a1b",
			is: Images{"registry.example.org/a" + digest, "ada/agents:1"}, from: "registry.example.org docker.io"},
	} {
		is, err := ImagesOf(c.said, c.version)
		if err != nil || is != c.is || strings.Join(is.Registries(), " ") != c.from {
			t.Errorf("%+v of %s: %+v from %v, %v", c.said, c.version, is, is.Registries(), err)
		}
	}
	for _, c := range []struct {
		said    Images
		version string
	}{
		{version: "dev"}, {version: ""}, {version: "in-house-0.37.0-3f2a1b"},
		{said: Images{Agenity: "registry.example.org/a:1"}, version: "dev"},
		{said: Images{"registry.example.org/a:latest", "registry.example.org/b:1"}, version: "0.37.0"},
		{said: Images{"registry.example.org:5000/a", "registry.example.org/b:1"}, version: "0.37.0"},
	} {
		if is, err := ImagesOf(c.said, c.version); !errors.Is(err, ErrNoImages) {
			t.Errorf("%+v of %q: %+v, %v", c.said, c.version, is, err)
		}
	}
}

func TestTheChartIsWhatLiesHere(t *testing.T) {
	images := Images{"registry.example.org/a" + digest, "registry.example.org:5000/agents:1"}
	name, tgz, err := Chart("in-house-0.99.7-3f2a1b", images)
	if err != nil || name != "agenity-0.99.7.tgz" {
		t.Fatalf("%q, %v", name, err)
	}
	small, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		t.Fatal(err)
	}
	has := map[string]string{}
	for all := tar.NewReader(small); ; {
		one, err := all.Next()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(all)
		if err != nil {
			t.Fatal(err)
		}
		has[one.Name] = string(text)
	}
	var files []string
	err = filepath.WalkDir("chart", func(file string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		inside := "agenity/" + strings.TrimPrefix(filepath.ToSlash(file), "chart/")
		files = append(files, inside)
		text, err := os.ReadFile(file)
		if is, ok := has[inside]; !ok {
			t.Errorf("%s is not in it", inside)
		} else if inside != "agenity/Chart.yaml" && inside != "agenity/values.yaml" && is != string(text) {
			t.Errorf("%s is another one in it", inside)
		}
		return err
	})
	if err != nil || len(has) != len(files) || !slices.Contains(files, "agenity/templates/_helpers.tpl") {
		t.Errorf("%d files are in it, and %d lie here, %v", len(has), len(files), err)
	}
	for file, lines := range map[string][]string{
		"agenity/Chart.yaml":  {"name: agenity\n", "\nversion: 0.99.7\n", "\nappVersion: 0.99.7\n"},
		"agenity/values.yaml": {"\n  repository: registry.example.org/a\n  tag: \"" + strings.TrimPrefix(digest, "@") + "\"\n", "\n      repository: registry.example.org:5000/agents\n      tag: \"1\"\n"},
	} {
		for _, line := range lines {
			if !strings.Contains(has[file], line) {
				t.Errorf("%s has no %q", file, line)
			}
		}
	}
	// A build with no number at all has that of the chart.
	if name, _, err = Chart("dev", images); err != nil || !strings.HasPrefix(name, "agenity-0.") {
		t.Errorf("%q, %v", name, err)
	}
}

// What a person types ends in Helm, so Helm says whether it is a chart.
func TestHelmTakesIt(t *testing.T) {
	helm, err := exec.LookPath("helm")
	if err != nil {
		t.Skip("no helm here")
	}
	images := Images{"registry.example.org/a" + digest, "registry.example.org:5000/agents:1"}
	name, tgz, err := Chart("0.99.7", images)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(file, tgz, 0o600); err != nil {
		t.Fatal(err)
	}
	installs := func(more ...string) string {
		t.Helper()
		out, err := exec.Command(helm, append([]string{"template", "agenity-babcdefghijkl", file, "--namespace", "agenity", "--set-string", "home.line=bWFkZS11cA"}, more...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	is := installs()
	for _, want := range []string{"image: " + images.Agenity + "\n", "--agent-image=" + images.Agents + "\n", "name: agenity-babcdefghijkl-pods\n", "agenity-0.99.7"} {
		if !strings.Contains(is, want) {
			t.Errorf("no %q in what it installs", want)
		}
	}
	for _, no := range []string{"kind: StatefulSet", "HTTPS_PROXY", "SSL_CERT_DIR", "ca.crt"} {
		if strings.Contains(is, no) {
			t.Errorf("%s is in what it installs", no)
		}
	}

	// What the page says to somebody whose company has rules of its own (web/src/words/clusters.js).
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, []byte("a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	is = installs("--set-string", "home.proxy=http://ada:word@proxy.example.org:3128", "--set-file", "home.ca="+ca, "--set", "elsewhere.kubernetes.admissionPolicy=false",
		"--set", "image.repository=mirror.example.org/agenity", "--set", "elsewhere.kubernetes.image.repository=mirror.example.org/agents", "--set", "image.pullSecrets[0].name=mirror")
	for _, want := range []string{"image: mirror.example.org/agenity" + digest + "\n", "--agent-image=mirror.example.org/agents:1\n", "--pull-secret=mirror\n", "name: mirror\n",
		"name: HTTPS_PROXY\n", "name: SSL_CERT_DIR", "  ca.crt: YSBjZXJ0aWZpY2F0ZQ==\n", "secretName: agenity-babcdefghijkl-pods-line\n"} {
		if !strings.Contains(is, want) {
			t.Errorf("no %q in what it installs behind the rules of a company", want)
		}
	}
	for _, no := range []string{"ValidatingAdmissionPolicy", "proxy.example.org", "ClusterRole"} {
		if strings.Contains(is, no) {
			t.Errorf("%s stands in what it installs behind the rules of a company", no)
		}
	}
}
