package drive

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Order is what stands behind the command that carries a program (agenity speak-acp). It has no
// secrets in it: every process of a computer can read it.
type Order struct {
	Dir      string            `json:"dir"`             // for what the program says. Below the home when it is no full path
	Program  []string          `json:"program"`         // that speaks ACP
	Env      map[string]string `json:"env,omitempty"`   // of that one only
	Terminal []string          `json:"terminal"`        // the program as an Agenity starts it that types
	Alone    int               `json:"alone,omitempty"` // seconds, see Carrier.Alone
	Brings   *Brings           `json:"brings,omitempty"`
	Apart    bool              `json:"apart,omitempty"` // in a container of its own, see Carrier.Apart
}

func (o Order) String() string { return string(line(o)) }

// OverACP stands in the environment of a program that is spoken with, for what belongs to the
// terminal way and lies in the same settings.
const OverACP = "AGENITY_OVER_ACP"

// oldStores: the folder of an earlier conversation can go away after that time.
const oldStores = 30 * 24 * time.Hour

// Carry does what an order says, in the terminal that this process has. It returns the code to end with.
func Carry(order string) (int, error) {
	var o Order
	if err := json.Unmarshal([]byte(order), &o); err != nil || len(o.Program) == 0 || o.Dir == "" {
		return 2, fmt.Errorf("that is no order for a program: %w", err)
	}
	if !filepath.IsAbs(o.Dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return 1, err
		}
		o.Dir = filepath.Join(home, o.Dir)
	}
	forget(o.Dir, time.Now().Add(-oldStores))
	fd := int(os.Stdin.Fd())
	back := Plain(fd)
	defer back()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	defer stop()
	c := &Carrier{Dir: o.Dir, Command: o.Program, Env: withEnv(os.Environ(), o.Env), Alone: time.Duration(o.Alone) * time.Second, Apart: o.Apart, In: os.Stdin, Out: os.Stdout}
	if o.Brings != nil {
		c.First = func(ctx context.Context) error { return o.Brings.gives(ctx, o.Dir, withEnv(os.Environ(), nil)) }
	}
	if len(o.Terminal) > 0 {
		c.Instead = func() error {
			back()
			at, err := exec.LookPath(o.Terminal[0])
			if err != nil {
				return err
			}
			return syscall.Exec(at, o.Terminal, os.Environ())
		}
	}
	return c.Run(ctx)
}

// withEnv replaces variables: of two with one name programs take either.
func withEnv(env []string, more map[string]string) []string {
	more = maps.Clone(more)
	if more == nil {
		more = map[string]string{}
	}
	more[OverACP] = "1"
	env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		_, is := more[name]
		return is
	})
	for _, name := range slices.Sorted(maps.Keys(more)) {
		env = append(env, name+"="+more[name])
	}
	return env
}

// forget removes the stores of earlier conversations beside dir.
func forget(dir string, before time.Time) {
	beside, _ := os.ReadDir(filepath.Dir(dir))
	for _, e := range beside {
		at := filepath.Join(filepath.Dir(dir), e.Name())
		if _, err := os.Stat(filepath.Join(at, nameFile)); err != nil || at == filepath.Clean(dir) {
			continue // it is no store of ours
		}
		if newest(at).Before(before) {
			_ = os.RemoveAll(at)
		}
	}
}

func newest(dir string) (at time.Time) {
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if i, err := f.Info(); err == nil && i.ModTime().After(at) {
			at = i.ModTime()
		}
	}
	return at
}
