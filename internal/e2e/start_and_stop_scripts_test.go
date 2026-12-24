package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// podman without containers: each one is a file in $BOX, named like it, that holds the
// name of the container whose network it uses. As the real one it does not remove a
// container whose network others use. $ENDS is what the daemon does when it is stopped:
// "all" (it ends its agents), "alone" (an older version), "never", or "broken": podman
// itself does not work.
const podmanStandIn = `#!/bin/bash
cd "$BOX" || exit 1
users() { grep -lx "$1" * 2>/dev/null; }
[ "$ENDS" != broken ] || { echo "Error: podman does not work here" >&2; exit 125; }
case "$1 $2" in
"container inspect") [ -e "$3" ];;
"stop --time")
  echo stop >> "$CALLS"
  [ "$ENDS" = never ] && exit 125
  [ "$ENDS" = all ] && rm -f $(users "$4") "$4"
  exit 0;;
"port chepherd") printf '8080/tcp -> 127.0.0.1:8083\n9090/tcp -> 127.0.0.1:9090\n'; exit 0;;
"ps -aq")
  [ "$3 $4" = '--filter name=^chepherd$' ] || exit 125
  [ ! -e chepherd ] || echo 0123456789ab; exit 0;;
"ps -a")
  [ "$3 $4 $5 $6" = "--filter network=container:chepherd --format {{.Names}}" ] || exit 125
  users chepherd; exit 0;;
"rm -f")
  echo rm >> "$CALLS"
  shift 2; code=0
  for c in "$@"; do
    [ "$c" = -i ] && continue
    if [ "$ENDS" = never ] || [ -n "$(users "$c")" ]; then
      echo "Error: container $c has dependent containers which must be removed before it: container already exists" >&2; code=125
    else rm -f "$c"; fi
  done
  exit $code;;
run*)
  [[ " $* " == *" --name chepherd "* ]] || exit 0
  [ -e chepherd ] && { echo 'Error: the container name "chepherd" is already in use' >&2; exit 125; }
  echo new > chepherd;;
*) exit 0;;
esac
`

// While agents ran, stop.sh said that Agenity was not running and left it, and start.sh
// could not replace it.
func TestTheScriptsStopAnAgenityWithAgents(t *testing.T) {
	scripts := filepath.Join(cloneWithDashboard(t), "scripts")
	running := map[string]string{"chepherd": "old", "chepherd-agent-1-ann": "chepherd", "chepherd-agent-1-bob": "chepherd", "of-the-person": ""}
	for _, c := range []struct {
		name, script, ends string
		before             map[string]string
		code               int
		says               string
		after              []string
	}{
		{"stop, this version", "stop.sh", "all", running, 0, "chepherd stopped", []string{"of-the-person"}},
		// A container of the person in that network has to go too, and is named.
		{"stop, an older version", "stop.sh", "alone", running, 0, "used the network of chepherd: chepherd-agent-1-ann chepherd-agent-1-bob\nchepherd stopped", []string{"of-the-person"}},
		{"stop, podman does not work", "stop.sh", "broken", running, 125, "podman does not work here", []string{"chepherd", "chepherd-agent-1-ann", "chepherd-agent-1-bob", "of-the-person"}},
		{"stop, nothing runs", "stop.sh", "all", map[string]string{"of-the-person": ""}, 0, "chepherd was not running", []string{"of-the-person"}},
		{"stop, podman cannot", "stop.sh", "never", running, 1, "chepherd could not be stopped", []string{"chepherd", "chepherd-agent-1-ann", "chepherd-agent-1-bob", "of-the-person"}},
		{"start over this version", "start.sh", "all", running, 0, "", []string{"chepherd", "of-the-person"}},
		{"start over an older version", "start.sh", "alone", running, 0, "used the network of chepherd: chepherd-agent-1-ann chepherd-agent-1-bob", []string{"chepherd", "of-the-person"}},
		{"start, nothing runs", "start.sh", "all", nil, 0, "", []string{"chepherd"}},
		{"start, podman cannot stop", "start.sh", "never", running, 1, "chepherd could not be stopped", []string{"chepherd", "chepherd-agent-1-ann", "chepherd-agent-1-bob", "of-the-person"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			bin, box := t.TempDir(), t.TempDir()
			for name, text := range map[string]string{"podman": podmanStandIn, "systemctl": "#!/bin/sh\n"} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for name, network := range c.before {
				if err := os.WriteFile(filepath.Join(box, name), []byte(network+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("bash", filepath.Join(scripts, c.script))
			cmd.Dir = t.TempDir()
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "HOME="+t.TempDir(), "BOX="+box, "ENDS="+c.ends, "CALLS="+filepath.Join(bin, "calls"), "CHEPHERD_SKIP_AGENT_IMAGE_CHECK=1")
			out, _ := cmd.CombinedOutput()
			if strings.Contains(string(out), "also removed") != (c.ends == "alone") {
				t.Errorf("only what Agenity itself did not end is named:\n%s", out)
			}
			if c.ends == "broken" && strings.Contains(string(out), "was not running") {
				t.Errorf("nobody knows that:\n%s", out)
			}
			if code := cmd.ProcessState.ExitCode(); code != c.code || !strings.Contains(string(out), c.says) {
				t.Errorf("exit %d, want %d and %q:\n%s", code, c.code, c.says, out)
			}
			// Agenity notes which agents come back only when it is asked to end.
			if calls, _ := os.ReadFile(filepath.Join(bin, "calls")); c.before["chepherd"] != "" && c.ends != "broken" && !strings.HasPrefix(string(calls), "stop\n") {
				t.Errorf("Agenity was not asked to end first: %q", calls)
			}
			entries, err := os.ReadDir(box)
			if err != nil {
				t.Fatal(err)
			}
			var left []string
			for _, e := range entries {
				left = append(left, e.Name())
			}
			if !slices.Equal(left, c.after) {
				t.Errorf("there are %q, want %q", left, c.after)
			}
			if c.script == "start.sh" && c.code == 0 {
				if b, _ := os.ReadFile(filepath.Join(box, "chepherd")); strings.TrimSpace(string(b)) != "new" {
					t.Errorf("Agenity was not replaced:\n%s", out)
				}
			}
		})
	}
}
