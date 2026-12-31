package e2e

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A registry is a folder, with a file for each name and each digest. $TROUBLE is what it says in place of an answer.
const skopeoAsked = `#!/bin/bash
at() { echo "$REGISTRY/$(tr /:@ ___ <<< "${1#docker://}")"; }
case $1 in
inspect)
  [ -z "$TROUBLE" ] || { echo "$TROUBLE" >&2; exit 1; }
  cat "$(at "$3")" 2>/dev/null || { echo "reading manifest: manifest unknown" >&2; exit 1; };;
copy) echo "name ${4##*:}" >> "$CALLS"; cp "$(at "$3")" "$(at "$4")";;
esac
`

// A docker whose builder makes an image of what it reads. While it builds, somebody else gives the name $MEANWHILE to
// an image of his own.
const dockerAsked = `#!/bin/bash
[ "$2" = build ] || exit 0
echo "makes ${*:3}" >> "$CALLS"
while [ $# -gt 1 ]; do case $1 in --metadata-file) made=$2;; esac; shift; done
[ "$1" = - ] || exit 1
cat > "$CALLS.text"
printf '{"layers":[{"digest":"sha256:aa","size":900000000},{"digest":"sha256:%s","size":400000000}]}' "$(sha256sum < "$CALLS.text" | cut -c1-64)" > "$REGISTRY/new"
digest=sha256:$(sha256sum < "$REGISTRY/new" | cut -c1-64)
mv "$REGISTRY/new" "$REGISTRY/registry_agent_${digest/:/_}"
echo "{\"containerimage.digest\":\"$digest\"}" > "$made"
[ -z "$MEANWHILE" ] || echo '{"layers":[]}' > "$REGISTRY/registry_agent_$MEANWHILE"
`

const podmanBuilds = `#!/bin/bash
[ "$1 $2 $3" = "build --pull -f" ] && cp "$4" "$CALLS.recipe"
`

// A cosign that finds a signature only where it has written one.
const cosignAsked = `#!/bin/bash
image=$(tr /:@ ___ <<< "${!#}")
echo "$1" >> "$CALLS"
case $1 in
sign) touch "$REGISTRY/$image.sig";;
verify) [[ "$*" == *"/some/repository/"*"@refs/(heads/main|tags/v"* ]] && [ -e "$REGISTRY/$image.sig" ];;
esac
`

// agentImage is a folder with the script and the recipe, and a registry beside it.
type agentImage struct {
	t                         *testing.T
	clone, bin, calls, stored string
}

func newAgentImage(t *testing.T) *agentImage {
	t.Helper()
	for _, program := range []string{"jq", "sha256sum"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Skip("no " + program + " here")
		}
	}
	a := &agentImage{t: t, clone: t.TempDir(), bin: t.TempDir(), stored: t.TempDir()}
	a.calls = filepath.Join(a.bin, "calls")
	for _, name := range []string{"scripts/agent-image.sh", "Dockerfile.agent"} {
		a.write(filepath.Join(a.clone, name), a.read(filepath.Join(repository(t), name)))
	}
	for name, text := range map[string]string{"skopeo": skopeoAsked, "docker": dockerAsked, "podman": podmanBuilds, "cosign": cosignAsked} {
		a.write(filepath.Join(a.bin, name), text)
	}
	return a
}

func (a *agentImage) write(at, text string) {
	a.t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte(text), 0o755)); err != nil {
		a.t.Fatal(err)
	}
}

func (a *agentImage) read(at string) string {
	a.t.Helper()
	text, err := os.ReadFile(at)
	if err != nil {
		a.t.Fatal(err)
	}
	return string(text)
}

// edit changes the recipe: the first old in it becomes new.
func (a *agentImage) edit(old, new string) {
	a.t.Helper()
	at := filepath.Join(a.clone, "Dockerfile.agent")
	text := a.read(at)
	if !strings.Contains(text, old) {
		a.t.Fatalf("no %q in the recipe", old)
	}
	a.write(at, strings.Replace(text, old, new, 1))
}

// run gives what the script says on its output and what it did since the last call.
func (a *agentImage) run(env string, args ...string) (said, did string, err error) {
	a.t.Helper()
	_ = os.Remove(a.calls)
	cmd := exec.Command("bash", append([]string{filepath.Join(a.clone, "scripts", "agent-image.sh")}, args...)...)
	cmd.Env = append(os.Environ(), "PATH="+a.bin+":"+os.Getenv("PATH"), "TMPDIR="+a.t.TempDir(), "CALLS="+a.calls, "REGISTRY="+a.stored,
		"TROUBLE=", "MEANWHILE=", "SIGNED=", "GITHUB_REPOSITORY=some/repository", "AT_MOST=", "MONTH=2026-12", env)
	var trouble strings.Builder
	cmd.Stderr = &trouble
	out, err := cmd.Output()
	a.t.Logf("%q: %v\n%s%s", args, err, out, trouble.String())
	calls, _ := os.ReadFile(a.calls)
	return strings.TrimSpace(string(out)), string(calls), err
}

func (a *agentImage) tools(env string) (address, did string) {
	a.t.Helper()
	address, did, err := a.run(env, "tools", "registry/agent")
	if err != nil || !regexp.MustCompile(`^registry/agent@sha256:[0-9a-f]{64}$`).MatchString(address) {
		a.t.Fatalf("it says %q, %v", address, err)
	}
	return address, did
}

// The tools are made for a new month, a new version and a new way to install one, and for nothing else.
func TestTheToolsOfAnAgentsImageAreMadeOnce(t *testing.T) {
	a := newAgentImage(t)
	first, did := a.tools("X=")
	if strings.Count(did, "makes ") != 1 || strings.Count(did, "name tools-2026-12-") != 2 {
		t.Fatalf("the first time it did:\n%s", did)
	}
	text := a.read(a.calls + ".text")
	if !strings.HasPrefix(text, "FROM ubuntu:") || strings.Contains(text, "#") || strings.Contains(text, "FROM tools") {
		t.Errorf("the tools are built from:\n%s", text)
	}
	if again, did := a.tools("X="); again != first || did != "" {
		t.Errorf("the second time it says %s and not %s, and did:\n%s", again, first, did)
	}
	a.edit("# mise runs the commands", "# Now mise runs the commands")
	a.edit("COPY --chmod=755 scripts/lean-coder.py", "COPY --chmod=555 scripts/lean-coder.py")
	if again, did := a.tools("X="); again != first || did != "" {
		t.Errorf("a comment and the part on top make other tools: %s and not %s, and it did:\n%s", again, first, did)
	}
	if _, did := a.tools("MONTH=2027-01"); strings.Count(did, "makes ") != 1 || !strings.Contains(did, "name tools-2027-01-") {
		t.Errorf("in a new month it did:\n%s", did)
	}
	a.edit("ARG CLAUDE_VERSION=2.", "ARG CLAUDE_VERSION=3.")
	next, did := a.tools("X=")
	if next == first || !strings.Contains(did, "--cache-from type=registry,ref=registry/agent:tools-2026-12-a") {
		t.Errorf("with a new version it says %s, and did:\n%s", next, did)
	}
	if _, did, err := a.run("X=", "anew", "registry/agent"); err != nil || !strings.Contains(did, "--no-cache") || strings.Contains(did, "--cache-from") || strings.Count(did, "name ") != 2 {
		t.Errorf("made anew: %v, it did:\n%s", err, did)
	}
}

// A registry that does not answer is not one without the tools: made again, they would be fetched by every computer again.
func TestARegistryInTroubleMakesNoNewTools(t *testing.T) {
	a := newAgentImage(t)
	said, did, err := a.run("TROUBLE=received unexpected HTTP status: 503 Service Unavailable", "tools", "registry/agent")
	if err == nil || said != "" || did != "" {
		t.Errorf("it says %q, %v, and did:\n%s", said, err, did)
	}
}

// Main and a release build at the same time. Both stand on the tools of whoever was first.
func TestTwoReleasesAtOnceStandOnTheSameTools(t *testing.T) {
	a := newAgentImage(t)
	_, did := a.tools("X=")
	name := regexp.MustCompile(`name (tools-2026-12-[0-9a-f]{12}-\w+)`).FindStringSubmatch(did)
	if name == nil {
		t.Fatalf("no name with the text of the tools in:\n%s", did)
	}
	if err := os.Remove(filepath.Join(a.stored, "registry_agent_"+name[1])); err != nil {
		t.Fatal(err)
	}
	theirs, did := a.tools("MEANWHILE=" + name[1])
	if own, _ := a.tools("X="); own != theirs || strings.Contains(did, "name ") || !strings.Contains(did, "makes ") {
		t.Errorf("it stands on %s, the name leads to %s, and it did:\n%s", theirs, own, did)
	}
}

// Who may write to the package, and is not a workflow of the repository, puts nothing into a release.
func TestToolsWithoutASignatureAreNotTaken(t *testing.T) {
	a := newAgentImage(t)
	if _, did := a.tools("SIGNED=yes"); !strings.Contains(did, "sign\nname ") || !strings.HasSuffix(did, "verify\n") {
		t.Errorf("they are not signed before they have their name, or not looked at: it did\n%s", did)
	}
	if _, did := a.tools("SIGNED=yes"); did != "verify\n" {
		t.Errorf("the second time it did:\n%s", did)
	}
	signed, err := filepath.Glob(filepath.Join(a.stored, "*.sig"))
	if err != nil || len(signed) != 1 {
		t.Fatalf("signed is %q, %v", signed, err)
	}
	if err := os.Remove(signed[0]); err != nil {
		t.Fatal(err)
	}
	if said, _, err := a.run("SIGNED=yes", "tools", "registry/agent"); err == nil || said != "" {
		t.Errorf("without a signature it says %q, %v", said, err)
	}
}

// On the tools of the registry the recipe is the same but for them.
func TestAnAgentsImageStandsOnTheToolsByDigest(t *testing.T) {
	a := newAgentImage(t)
	if _, _, err := a.run("X=", "build", "registry/agent@sha256:12", "agents"); err != nil {
		t.Fatal(err)
	}
	whole, built := a.read(filepath.Join(a.clone, "Dockerfile.agent")), a.read(a.calls+".recipe")
	builder, rest, _ := strings.Cut(whole, "\nFROM ubuntu:22.04 AS tools\n")
	_, top, _ := strings.Cut(rest, "\nFROM tools\n")
	if top == "" || built != builder+"\nFROM registry/agent@sha256:12\n"+top {
		t.Errorf("it is built from:\n%s", built)
	}
}

// What a computer fetches is what the layers say. Tools packed a second time are other layers, whatever is in them.
func TestTheCostOfAnAgentsImage(t *testing.T) {
	a := newAgentImage(t)
	const system, tools = `{"digest":"sha256:1","size":900000000}`, `{"digest":"sha256:2","size":400000000}`
	for name, layers := range map[string]string{
		"tools": system + "," + tools, "v1": system + "," + tools + `,{"digest":"sha256:3","size":18000000}`,
		"v2": system + "," + tools + `,{"digest":"sha256:4","size":19000000}`, "packed": system + `,{"digest":"sha256:5","size":400000000},{"digest":"sha256:4","size":19000000}`,
		"less": system,
	} {
		a.write(filepath.Join(a.stored, "agent_"+name), `{"layers":[`+layers+`]}`)
	}
	said, _, err := a.run("AT_MOST=60", "cost", "agent:v2", "agent:tools", "agent:v1")
	if err != nil || !strings.Contains(said, "1319 MB packed, of which 19 MB") || !strings.Contains(said, "agent:v1 (1318 MB) fetches 19 MB") {
		t.Errorf("it says %q, %v", said, err)
	}
	if said, _, err := a.run("AT_MOST=60", "cost", "agent:v2", "agent:tools", "agent:less"); err == nil || !strings.Contains(said, "fetches 419 MB") {
		t.Errorf("too much is not red: %q", said)
	}
	for _, image := range []string{"agent:packed", "agent:less"} {
		if said, _, err := a.run("X=", "cost", image, "agent:tools"); err == nil {
			t.Errorf("%s is said to stand on the tools: %q", image, said)
		}
	}
}
