package delivery

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// Its release page sends on to a signed address. Where that does not answer, the log says the host and the reason.
func TestWhereMiseCannotBeFetchedItSaysNoSignedAddress(t *testing.T) {
	gone := httptest.NewServer(nil)
	gone.Close()
	page := httptest.NewServer(http.RedirectHandler(gone.URL+"/a/file?sp=r&sig=a-signature&jwt=a-token", http.StatusFound))
	defer page.Close()
	_, err := (&Mise{Dir: t.TempDir(), from: page.URL}).Program(t.Context())
	if err == nil || strings.Contains(err.Error(), "sig") || !strings.Contains(err.Error(), "github.com: "+strings.TrimPrefix(gone.URL, "http://")+": ") || !strings.Contains(err.Error(), "refused") {
		t.Errorf("it says %v", err)
	}
}

func TestMiseComesOnlyWithItsChecksum(t *testing.T) {
	var packed bytes.Buffer
	z, err := zstd.NewWriter(&packed)
	if err != nil {
		t.Fatal(err)
	}
	files := tar.NewWriter(z)
	const program = "#!/bin/sh\necho mise\n"
	for _, name := range []string{"mise/README.md", "mise/bin/mise"} {
		if err := files.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(program))}); err != nil {
			t.Fatal(err)
		}
		_, _ = files.Write([]byte(program))
	}
	if err := files.Close(); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		_, _ = w.Write(packed.Bytes())
	}))
	defer srv.Close()

	bad := &Mise{Dir: t.TempDir(), from: srv.URL, sum: strings.Repeat("0", 64)}
	if at, err := bad.Program(t.Context()); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("another file was taken: %q, %v", at, err)
	}
	if left, _ := os.ReadDir(bad.Dir + "/mise-" + miseVersion); len(left) != 0 {
		t.Errorf("it left %v", left)
	}
	sum := sha256.Sum256(packed.Bytes())
	good := &Mise{Dir: t.TempDir(), from: srv.URL, sum: hex.EncodeToString(sum[:])}
	for range 2 {
		at, err := good.Program(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if is, err := os.Stat(at); err != nil || is.Mode().Perm() != 0o755 || read(t, at) != program {
			t.Errorf("it is %v, %v", is, err)
		}
	}
	if asked != 2 {
		t.Errorf("it was fetched %d times, once for each folder is enough", asked)
	}
	t.Setenv("CHEPHERD_MISE", "/opt/mise") // the installation brings it
	if at, err := (&Mise{Dir: t.TempDir(), from: "http://127.0.0.1:1"}).Program(t.Context()); at != "/opt/mise" || err != nil {
		t.Errorf("%q, %v", at, err)
	}
}
