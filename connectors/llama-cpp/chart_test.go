// Package llamacpp holds the tests of its folder. The program has no code of ours.
package llamacpp

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/register"
)

// The Helm chart sets up the program of this voice on a cluster. It has to be the one that the file of the connector names.
func TestTheChartHasTheSameSmallVoice(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	t.Setenv("CHEPHERD_CONNECTORS_DIR", t.TempDir())
	if err := connectors.Here.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	v, _ := register.Current().Voice("small")
	at, ok := v.Place(register.InCluster)
	if !ok || at.Program == nil {
		t.Fatal("the small voice has no program for a cluster")
	}
	read := func(path string) string {
		b, err := os.ReadFile("../../deploy/chart/" + path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := read("files/voice-small.ini"); got != at.Program.Settings.Text {
		t.Errorf("files/voice-small.ini is\n%s\nwant\n%s", got, at.Program.Settings.Text)
	}
	var values struct {
		Voice struct {
			Small struct{ Image string }
		}
	}
	if err := yaml.Unmarshal([]byte(read("values.yaml")), &values); err != nil {
		t.Fatal(err)
	}
	if got := values.Voice.Small.Image; got != at.Program.Image {
		t.Errorf("the image is %s, want %s", got, at.Program.Image)
	}
	template := read("templates/voice.yaml")
	put := strings.NewReplacer("{host}", "0.0.0.0", "{port}", "8080", "{cores}", "4")
	for _, a := range at.Program.Args {
		if a = put.Replace(a); !strings.Contains(template, a) {
			t.Errorf("the chart starts it without %s", a)
		}
	}
	for name, value := range at.Program.Env {
		if !strings.Contains(template, "{name: "+name+", value: "+value+"}") {
			t.Errorf("the chart starts it without %s=%s", name, value)
		}
	}
}
