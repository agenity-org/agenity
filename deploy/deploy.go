// Package deploy has the Helm chart of Agenity in the program itself. An Agenity hands its own chart to a
// cluster somewhere else that shall call it (docs/adr/0045), so chart, images and Agenity always fit together,
// and no registry has to have the chart.
package deploy

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

//go:embed all:chart
var files embed.FS

// Images are the two that the chart starts: that of Agenity itself, and that of its agents.
type Images struct{ Agenity, Agents string }

// ErrNoImages: nobody knows an image of this Agenity that a cluster could fetch.
var ErrNoImages = errors.New("This Agenity is not a release, so it does not know which image of it a cluster could fetch. Whoever runs it says that with --image and --agent-image (AGENITY_IMAGE, AGENITY_AGENT_IMAGE), each with a fixed tag.") //nolint:staticcheck // the page shows it as it is

var number = regexp.MustCompile(`\d+\.\d+\.\d+`)

// ImagesOf are those that whoever runs this Agenity has named, else those of its release.
func ImagesOf(said Images, version string) (Images, error) {
	is := said
	if tag := strings.TrimPrefix(version, "v"); number.FindString(tag) == tag && tag != "" {
		if is.Agenity == "" {
			is.Agenity = "ghcr.io/agenity-org/agenity:v" + tag
		}
		if is.Agents == "" {
			is.Agents = "ghcr.io/agenity-org/agenity-agent:v" + tag
		}
	}
	for _, image := range []string{is.Agenity, is.Agents} {
		if name, tag := split(image); name == "" || tag == "" || tag == "latest" { // the chart takes no other one either
			return is, ErrNoImages
		}
	}
	return is, nil
}

// split is an image as the chart has it: the name, and what stands after the last colon. For a digest the
// name ends with "@sha256" then, and both together are the same again.
func split(image string) (name, tag string) {
	at := strings.LastIndex(image, ":")
	if at < strings.LastIndex(image, "/") || at < 0 {
		return image, ""
	}
	return image[:at], image[at+1:]
}

// Registries are the hosts from which a cluster fetches them.
func (i Images) Registries() (all []string) {
	for _, image := range []string{i.Agenity, i.Agents} {
		host, rest, _ := strings.Cut(image, "/")
		if rest == "" || !strings.ContainsAny(host, ".:") && host != "localhost" {
			host = "docker.io"
		}
		if !slices.Contains(all, host) {
			all = append(all, host)
		}
	}
	return all
}

// Chart is the chart as a file, as `helm package` makes it, with these images as its own. Its first name stays
// in the repository, because the names of what is installed today come from it.
func Chart(version string, images Images) (name string, tgz []byte, err error) {
	about, err := files.ReadFile("chart/Chart.yaml")
	if err != nil {
		return "", nil, err
	}
	values, err := files.ReadFile("chart/values.yaml")
	if err != nil {
		return "", nil, err
	}
	is := number.FindString(version)
	if is == "" {
		is = number.FindString(string(about))
	}
	about, err = with(about, "name: chepherd\n", "name: agenity\n", `(?m)^version: .*$`, "version: "+is, `(?m)^appVersion: .*$`, "appVersion: "+is)
	if err != nil {
		return "", nil, err
	}
	image := func(of, pinned string) (from, to string) {
		name, tag := split(pinned)
		return `(?m)^( *)repository: ` + regexp.QuoteMeta(of) + `\n *tag: "".*$`, fmt.Sprintf("${1}repository: %s\n${1}tag: %q", name, tag)
	}
	one, itsOne := image("ghcr.io/agenity-org/agenity", images.Agenity)
	two, itsTwo := image("ghcr.io/agenity-org/agenity-agent", images.Agents)
	if values, err = with(values, one, itsOne, two, itsTwo); err != nil {
		return "", nil, err
	}

	var out bytes.Buffer
	small := gzip.NewWriter(&out)
	all := tar.NewWriter(small)
	err = fs.WalkDir(files, "chart", func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := files.ReadFile(file)
		switch file {
		case "chart/Chart.yaml":
			text = about
		case "chart/values.yaml":
			text = values
		}
		return errors.Join(err, all.WriteHeader(&tar.Header{Name: path.Join("agenity", strings.TrimPrefix(file, "chart/")), Mode: 0o644, Size: int64(len(text))}),
			func() error { _, err := all.Write(text); return err }())
	})
	if err = errors.Join(err, all.Close(), small.Close()); err != nil {
		return "", nil, err
	}
	return "agenity-" + is + ".tgz", out.Bytes(), nil
}

// with replaces each of these, which has to be there exactly once.
func with(text []byte, pairs ...string) ([]byte, error) {
	for i := 0; i < len(pairs); i += 2 {
		at := regexp.MustCompile(pairs[i])
		if n := len(at.FindAll(text, -1)); n != 1 {
			return nil, fmt.Errorf("the chart has %q %d times", pairs[i], n)
		}
		text = at.ReplaceAll(text, []byte(pairs[i+1]))
	}
	return text, nil
}
