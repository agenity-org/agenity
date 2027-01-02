// Package mise runs the commands of a project with the program mise (https://mise.jdx.dev, MIT licence): they stand in mise.toml, and mise brings the
// tools that mise.lock names. docs/adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md.
package mise

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/safety"
)

//go:embed connector.yaml
var file []byte

func init() { kits.Built.Register(file, &kits.Kit{Part: kits.Starts, Starts: launcher}) }

const (
	name     = "mise"
	commands = "mise.toml"
	lock     = "mise.lock"
	trusted  = "MISE_TRUSTED_CONFIG_PATHS"
)

var launcher = &kits.Launcher{
	Name: name, Version: version, File: commands, Lock: lock,
	About: "Hands everything on to mise, which runs the commands of a project. It is fetched the first time.",

	Hosts: []string{"github.com", "release-assets.githubusercontent.com"},
	Program: func(ctx context.Context, folder string) (string, error) {
		return (&place{dir: folder}).program(ctx)
	},
	InImage: func() string { return cmp.Or(brought(), "/usr/local/bin/mise") },
	Env:     env,
	Here: func(folder string, has func(string) bool) []string {
		if has(trusted) {
			return nil
		}
		return []string{trusted + "=" + folder} // whoever runs the commands here trusts them
	},

	Install: []string{"install"},
	Run:     func(command string) []string { return []string{"run", command} },
	Exec: func(folder string, call ...string) []string {
		args := []string{"exec", "--"}
		if folder != "." {
			args = append([]string{"-C", folder}, args...)
		}
		return append(args, call...)
	},
	By: func(args []string) (command, anything bool) {
		return slices.Contains([]string{"run", "r"}, args[0]), slices.Contains([]string{"exec", "x"}, args[0])
	},

	Has: hasTask, Begins: begins, Idle: idle, Parts: parts, Writes: writes,
	Decides: []kits.Decides{
		{Files: regexp.MustCompile(`^mise\.toml$`), Newly: kits.Always, Parts: func(text string, does kits.Work) map[string]string { return parts(text, does.Begins) }},
		// What it reads beside them.
		{Files: regexp.MustCompile(`(^|/)(\.?mise(\.[\w-]+)*\.toml|\.?mise/.+|\.config/mise(\.toml|/.+)|mise-tasks/.+|\.mise-tasks/.+|\.tool-versions)$`), Newly: kits.Always},
	},

	Own:      regexp.MustCompile(`^(\[[^\]]+\] (\$ |ERROR task failed|sources up-to-date)|Finished in |mise (WARN|by) )`),
	Pipeline: kits.Pipeline{Fetch: fetch, Bin: "mise/bin", Trusts: trusted},
}

// Few computers have it, so Agenity brings this one version: a single file, 44 MB to fetch and 193 MB on the disk, taken only with the checksum below.
// The version stands in the workflow files too. One that is new for some days only is not taken: see docs/adr/0030.
const version = "2026.12.10"

const address = "https://github.com/jdx/mise/releases/download/v" + version + "/"

// files has the one for each kind of computer, with its checksum, as SHASUMS256.txt of the release names it. Those for Linux need no library of the system.
var files = map[string][2]string{
	"linux/amd64":  {"mise-v" + version + "-linux-x64-musl.tar.zst", "009d536268d7896583062285151d4ecc6d6478b2d489869b2c9584807b9b96d1"},
	"linux/arm64":  {"mise-v" + version + "-linux-arm64-musl.tar.zst", "416b7267558f7a9a6ee934613f007413826d444be47b1b34bff7f5525405f322"},
	"darwin/amd64": {"mise-v" + version + "-macos-x64.tar.zst", "546aec48d8595cbb103e341dfe294929ce462d934b12c8748a7083dd0cef6c10"},
	"darwin/arm64": {"mise-v" + version + "-macos-arm64.tar.zst", "59da299ffff34e2b27955a6756664aea8b77a0f250593c460a11d1b957a3fb52"},
}

// inPipelines are the checksums of the same files packed with gzip, which every Linux unpacks.
var inPipelines = map[string]string{
	"x64":   "00f2ca162da3c37aca3a479d23251f3e89710200827ba223d743405d0426a93f",
	"arm64": "1e655f5f145789f076b2865b06b47a8f84db26ecc9449c9b864babf938a1957d",
}

// fetch is how a computer of a Git server gets it: one file, by its checksum.
func fetch(indent, to string) string {
	lines := []string{
		`case "$(uname -m)" in`,
		`  x86_64) arch=x64 sum=` + inPipelines["x64"] + ` ;;`,
		`  aarch64 | arm64) arch=arm64 sum=` + inPipelines["arm64"] + ` ;;`,
		`  *) echo "There is no mise for $(uname -m) here" >&2; exit 1 ;;`,
		`esac`,
		`curl -fsSL -o "` + to + `/mise.tar.gz" "` + address + `mise-v` + version + `-linux-$arch-musl.tar.gz"`,
		`echo "$sum  ` + to + `/mise.tar.gz" | sha256sum -c -`,
		`tar -xzf "` + to + `/mise.tar.gz" -C "` + to + `"`,
	}
	return indent + strings.Join(lines, "\n"+indent) + "\n"
}

// env are the settings with which it runs in a round.
func env(at kits.Folders) []string {
	env := []string{
		"MISE_DATA_DIR=" + at.Tools, "MISE_CACHE_DIR=" + at.Cache + "/mise", "MISE_STATE_DIR=" + at.Home + "/mise-state", "MISE_CONFIG_DIR=" + at.Home + "/mise",
		trusted + "=" + at.Tree, "MISE_CEILING_PATHS=" + path.Dir(at.Tree), "MISE_YES=1", "MISE_HIDE_UPDATE_WARNING=1",
	}
	if at.Locked {
		env = append(env, "MISE_LOCKED=1")
	}
	return env
}

// brought is one that the installation has: then nothing is fetched. AGENITY_MISE names it, and envalias copies that.
func brought() string { return os.Getenv("CHEPHERD_MISE") }

// place is a folder of Agenity for the program.
type place struct {
	dir string

	from, sum string // another address, for tests
}

const (
	miseLimit = 10 * time.Minute // how long it may take to fetch it
	mostMise  = 600 << 20        // bytes, unpacked
)

var one sync.Mutex // fetches at a time

// program is where it lies. The first time it is fetched.
func (p *place) program(ctx context.Context) (string, error) {
	if own := brought(); own != "" {
		return own, nil
	}
	one.Lock()
	defer one.Unlock()
	at := filepath.Join(p.dir, "mise-"+version, "mise")
	if is, err := os.Stat(at); err == nil && is.Mode().IsRegular() {
		return at, nil
	}
	file, known := files[runtime.GOOS+"/"+runtime.GOARCH]
	if !known {
		return "", fmt.Errorf("there is no mise for %s on %s", runtime.GOOS, runtime.GOARCH)
	}
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, miseLimit)
	defer cancel()
	if err := fetchProgram(ctx, cmp.Or(p.from, address+file[0]), cmp.Or(p.sum, file[1]), at); err != nil {
		return "", fmt.Errorf("mise, which runs the commands of a project, could not be fetched from github.com: %w", err)
	}
	return at, nil
}

// fetchProgram fetches an archive, and takes the program out of it only when the checksum is right.
func fetchProgram(ctx context.Context, from, sum, to string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return safety.NotReached(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the server said %s", res.Status)
	}
	packed, err := io.ReadAll(io.LimitReader(res.Body, 200<<20))
	if err != nil {
		return err
	}
	if is := sha256.Sum256(packed); hex.EncodeToString(is[:]) != sum {
		return errors.New("what came has another checksum, so it was thrown away")
	}
	plain, err := zstd.NewReader(bytes.NewReader(packed))
	if err != nil {
		return err
	}
	defer plain.Close()
	for files := tar.NewReader(io.LimitReader(plain, mostMise)); ; {
		f, err := files.Next()
		if err != nil {
			return fmt.Errorf("the archive has no program in it: %w", err)
		}
		if f.Name != "mise/bin/mise" || f.Typeflag != tar.TypeReg {
			continue
		}
		part, err := os.CreateTemp(filepath.Dir(to), ".mise-")
		if err != nil {
			return err
		}
		defer os.Remove(part.Name()) // it is not there any more when all went well
		_, err = io.Copy(part, files)
		if err = errors.Join(err, part.Chmod(0o755), part.Close()); err != nil {
			return err
		}
		return os.Rename(part.Name(), to)
	}
}
