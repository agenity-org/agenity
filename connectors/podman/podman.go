// Package podman starts containers with podman: those of the agents on this computer, and one for each round of checks (jobs.go). Without
// root it can give a container the number of the person, and take the network of one away.
package podman

import (
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

//go:embed connector.yaml
var file []byte

func init() { places.Bring(file, func() places.Engine { return &engine{} }) }

type engine struct {
	copying sync.Mutex // see Ready
	copied  string     // the ID of the image
}

func (*engine) Ways() places.Ways {
	return places.Ways{Turn: 1, Build: "make agent-image", Gives: ",U", Inside: []string{"podman", "unshare"}, Cuts: " \t"}
}

// Socket is where the podman of the computer listens when Agenity is in a container itself: scripts/start.sh mounts its
// socket there. Everywhere else there is none, and podman works with the containers of this person. Only tests change it.
var Socket = "/run/host-podman/podman.sock"

func (*engine) Beside() bool {
	_, err := os.Stat(Socket)
	return err == nil
}

func (e *engine) Command() []string {
	if e.Beside() {
		return []string{"podman", "--remote", "--url", "unix://" + Socket}
	}
	return []string{"podman"}
}

func (e *engine) ask(args ...string) (string, error) {
	return places.Ask(places.Replies, append(e.Command(), args...)...)
}

// Can looks for the image too. One that only another engine has is of no use here.
func (e *engine) Can(image string) (help string, err error) {
	if _, err := exec.LookPath("podman"); err != nil {
		return "", errors.New("podman is not in PATH")
	}
	command := append(e.Command(), "image", "exists", image)
	if err := exec.Command(command[0], command[1:]...).Run(); err != nil {
		return "podman is here, but not the image of the agents. Make it as the README says (make agent-image), and start Agenity again",
			fmt.Errorf("podman does not have the image %s; run: make agent-image", image)
	}
	return "", nil
}

func (*engine) Here(system string) string {
	if system != "linux" {
		return "host.containers.internal"
	}
	return ""
}

func (*engine) Stops(places.Start) error { return nil } // it is not taken without the image, and gives an agent the numbers that it needs

func (*engine) As(uid, gid int) []string {
	return []string{"--user", fmt.Sprintf("%d:%d", uid, gid), "--userns=keep-id"} // with a number after it only since podman 4.3
}

func (e *engine) Flags() []string {
	return append([]string{
		"--replace",           // what an earlier agent with this name has left, running or not
		"--publish-all=false", // the image has ports that belong to Agenity only (#648)
		// The end of an agent begins with the end of this client. podman would hand that on to the agent and stay, and an agent that
		// ignores it would cost the 5 seconds of both.
		"--sig-proxy=false",
	}, e.noHealthcheck()...)
}

// noHealthcheck keeps "(starting)" out of `podman ps`. The podman in our image sends an
// empty health check to the one of the machine, and before 5.5 that one waits for it for
// ever. Everywhere else the flag would do harm: 3.4 then says "(starting)", 5.7 "(reset)".
func (e *engine) noHealthcheck() []string {
	if !e.Beside() {
		return nil
	}
	out, err := e.ask("version", "--format", "{{.Server.Version}}")
	var major, minor int
	if n, _ := fmt.Sscanf(out, "%d.%d", &major, &minor); err != nil || n < 2 || major > 5 || major == 5 && minor >= 5 {
		return nil
	}
	return []string{"--no-healthcheck"}
}

func (*engine) Machine(ask func(...string) (string, error)) (places.Machine, error) {
	out, err := ask("info", "--format", machineFormat)
	if err != nil {
		return places.Machine{}, err
	}
	return machine(out), nil
}

const machineFormat = "{{.Host.CPUs}} {{.Host.MemTotal}} {{.Host.CgroupControllers}}"

// machine reads what machineFormat gives. Without root podman can set only the limits that the system hands on to a person, and refuses to
// start with another one.
func machine(said string) places.Machine {
	f := strings.SplitN(said+"  ", " ", 3)
	is := places.Machine{OwnRoot: true}
	is.Cores, _ = strconv.Atoi(f[0])
	bytes, _ := strconv.ParseInt(f[1], 10, 64)
	is.MemoryMiB = int(bytes >> 20)
	can := strings.Fields(strings.Trim(f[2], "[] "))
	for _, what := range []string{"cpu", "memory", "pids"} {
		if !slices.Contains(can, what) {
			is.NotLimited = append(is.NotLimited, what)
		}
	}
	return is
}

func (e *engine) Jobs(image, owner string) places.Jobs {
	return &Jobs{Command: e.Command(), Image: image, Owner: owner, Flags: e.noHealthcheck}
}

// ─── the copy of an image ────────────────────────────────────────

// copyTime is how long podman may take for the copy. On a slow disk that is minutes.
const copyTime = 15 * time.Minute

// Says is when the person hears of it. Mostly it is done before. Tests shorten it.
var Says = 3 * time.Second

// Ready lets podman make the copy of the image that it needs for containers with As, in which the files belong to the numbers there. podman
// does it by itself at the first start with an image, once. But then the terminal of that agent would stay empty meanwhile, Agenity would
// take it for one that failed, and several agents would each make a copy.
func (e *engine) Ready(image, owner string, as []string, tell func(string)) error {
	if as == nil {
		return nil
	}
	e.copying.Lock()
	defer e.copying.Unlock()
	id, _ := e.ask("image", "inspect", "--format", "{{.Id}}", image) // it may be built anew meanwhile
	if id != "" && id == e.copied {
		return nil
	}
	fmt.Fprintln(os.Stderr, "[chepherd-spawn-pipeline] podman makes the image of the agents ready for your user. The first time for an image it copies it: that can take a minute, and as much room on the disk as the image has, about 4 GB")
	if tell != nil {
		defer time.AfterFunc(Says, func() {
			tell("Podman copies the image of the agents for your user. It does so once for each image, which can take a minute. Then the agent starts.")
		}).Stop()
	}
	name := "agenity-image-" + owner
	if _, err := places.Ask(copyTime, append(append([]string{"podman", "create", "--replace", "--name", name}, as...), image)...); err != nil {
		why := ""
		if strings.Contains(strings.ToLower(err.Error()), "no space left") {
			why = ". That needs as much free room on the disk as the image has, about 4 GB"
		} else if missing := noNumbersFor(as[1]); len(missing) > 0 {
			why = fmt.Sprintf(". Without root it needs numbers of your own for the users in a container, and you have none in %s. "+
				"Give yourself some with `sudo usermod --add-subuids 100000-165535 --add-subgids 100000-165535 %s`, unless another user has these, and then run `podman system migrate`",
				strings.Join(missing, " and "), cmp.Or(personsName(), "<your name>"))
		}
		return fmt.Errorf("podman cannot copy the image of the agents for your user%s: %w", why, err)
	}
	_, _ = e.ask("rm", name)
	e.copied = id
	return nil
}

// NumbersIn are the files that give each person numbers for the users in containers. Tests
// change it.
var NumbersIn = []string{"/etc/subuid", "/etc/subgid"}

func personsName() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return ""
}

// noNumbersFor returns those of the files in which the person has none. who is the number
// of the person, perhaps with that of the group behind it.
func noNumbersFor(who string) (missing []string) {
	who, _, _ = strings.Cut(who, ":")
	name := personsName()
	for _, path := range NumbersIn {
		b, _ := os.ReadFile(path)
		if !slices.ContainsFunc(strings.Split(string(b), "\n"), func(line string) bool {
			of, _, has := strings.Cut(line, ":")
			return has && (of == who || of == name)
		}) {
			missing = append(missing, path)
		}
	}
	return missing
}
