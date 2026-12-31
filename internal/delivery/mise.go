package delivery

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/agenity-org/agenity/internal/safety"
)

// mise runs the commands and brings the tools that mise.lock names (https://mise.jdx.dev, MIT
// licence). Few computers have it, so Agenity brings this one version: a single file, 44 MB to
// fetch and 193 MB on the disk, taken only with the checksum below. The version stands in the
// workflow files too. One that is new for some days only is not taken: see docs/adr/0030.
const miseVersion = "2026.12.10"

const miseAddress = "https://github.com/jdx/mise/releases/download/v" + miseVersion + "/"

// miseFor has the file for each kind of computer, with its checksum, as SHASUMS256.txt of the
// release names it. The ones for Linux need no library of the system.
var miseFor = map[string][2]string{
	"linux/amd64":  {"mise-v" + miseVersion + "-linux-x64-musl.tar.zst", "009d536268d7896583062285151d4ecc6d6478b2d489869b2c9584807b9b96d1"},
	"linux/arm64":  {"mise-v" + miseVersion + "-linux-arm64-musl.tar.zst", "416b7267558f7a9a6ee934613f007413826d444be47b1b34bff7f5525405f322"},
	"darwin/amd64": {"mise-v" + miseVersion + "-macos-x64.tar.zst", "546aec48d8595cbb103e341dfe294929ce462d934b12c8748a7083dd0cef6c10"},
	"darwin/arm64": {"mise-v" + miseVersion + "-macos-arm64.tar.zst", "59da299ffff34e2b27955a6756664aea8b77a0f250593c460a11d1b957a3fb52"},
}

// miseForPipelines are the checksums of the same files packed with gzip, which every Linux unpacks.
var miseForPipelines = map[string]string{
	"x64":   "00f2ca162da3c37aca3a479d23251f3e89710200827ba223d743405d0426a93f",
	"arm64": "1e655f5f145789f076b2865b06b47a8f84db26ecc9449c9b864babf938a1957d",
}

const mostMise = 600 << 20 // bytes, unpacked

// Mise is the program mise in a folder of Agenity.
type Mise struct {
	Dir string

	mu   sync.Mutex
	from string // another address, for tests
	sum  string
}

// miseEnv are the settings with which mise runs in a round.
func miseEnv(tree, home, cache, tools string, locked bool) []string {
	env := []string{
		"MISE_DATA_DIR=" + tools, "MISE_CACHE_DIR=" + cache + "/mise", "MISE_STATE_DIR=" + home + "/mise-state", "MISE_CONFIG_DIR=" + home + "/mise",
		"MISE_TRUSTED_CONFIG_PATHS=" + tree, "MISE_CEILING_PATHS=" + path.Dir(tree), "MISE_YES=1", "MISE_HIDE_UPDATE_WARNING=1",
	}
	if locked {
		env = append(env, "MISE_LOCKED=1")
	}
	return env
}

// miseLimit is how long it may take to fetch it.
const miseLimit = 10 * time.Minute

// Program is where it lies. The first time it is fetched. AGENITY_MISE names one that the
// installation brings: then nothing is fetched.
func (m *Mise) Program(ctx context.Context) (string, error) {
	if own := os.Getenv("CHEPHERD_MISE"); own != "" { // envalias copies AGENITY_MISE there
		return own, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	at := filepath.Join(m.Dir, "mise-"+miseVersion, "mise")
	if is, err := os.Stat(at); err == nil && is.Mode().IsRegular() {
		return at, nil
	}
	file, known := miseFor[runtime.GOOS+"/"+runtime.GOARCH]
	if !known {
		return "", fmt.Errorf("there is no mise for %s on %s", runtime.GOOS, runtime.GOARCH)
	}
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, miseLimit)
	defer cancel()
	if err := fetchProgram(ctx, cmp.Or(m.from, miseAddress+file[0]), cmp.Or(m.sum, file[1]), at); err != nil {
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
