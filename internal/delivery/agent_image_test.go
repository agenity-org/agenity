package delivery

import (
	"regexp"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
)

// The recipe of the image that agents run in has a part with the tools and one on top (docs/adr/0055). The tools are
// named by their text alone, so nothing of this folder may go in there. What is installed on top would be fetched by
// every computer with every version.
func TestTheToolsOfTheAgentsImageStandAlone(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	recipe := read(t, "../../Dockerfile.agent")
	parts := regexp.MustCompile(`(?m)^FROM .*$`).FindAllStringIndex(recipe, -1)
	if len(parts) != 3 || !strings.HasSuffix(recipe[parts[1][0]:parts[1][1]], " AS tools") || recipe[parts[2][0]:parts[2][1]] != "FROM tools" {
		t.Fatalf("the parts of the recipe are not Agenity's program, the tools, and what comes on top: %d", len(parts))
	}
	instructions := func(text string) string { return regexp.MustCompile(`(?m)^\s*#.*\n`).ReplaceAllString(text, "") }
	tools, top := instructions(recipe[parts[1][0]:parts[2][0]]), instructions(recipe[parts[2][0]:])
	if from := regexp.MustCompile(`(?m)^(COPY|ADD|ONBUILD)\b.*|--mount\S*`).FindString(tools); from != "" {
		t.Errorf("the tools take something that is not in their text: %s", from)
	}
	if installs := regexp.MustCompile(`\b(apt|apt-get|dpkg|npm|npx|pip|pip3|curl|wget|git clone)\b.*|(?m)^ADD\b.*`).FindString(top); installs != "" {
		t.Errorf("this belongs to the tools, or each version brings it to each computer again: %s", installs)
	}
	for _, want := range []string{
		"\nARG MISE_VERSION=" + toRun.Version + "\n",
		" x86_64) arch=x64 sum=" + sums()[0] + " ;;",
		" aarch64) arch=arm64 sum=" + sums()[1] + " ;;",
		"sha256sum -c -", "\nENV AGENITY_MISE=/usr/local/bin/mise\n",
	} {
		if !strings.Contains(tools, want) {
			t.Errorf("mise in the image is not the one that Agenity brings: no %q", want)
		}
	}
}
