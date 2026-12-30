package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// A voice that listens in the page itself (register.OnDevice) needs the files of its model there.
// The page loads nothing from others, so the daemon fetches each file once, when a page asks for
// it, looks whether it is the right one, and keeps it in the folder "ear" under its sum.

// ErrNoVoiceFile is the answer when no voice of the register has such a file.
var ErrNoVoiceFile = errors.New("no voice has this file")

type voiceFiles struct {
	mu      sync.Mutex
	fetches map[string]*voiceFetch // those under way, by sum
	line    sync.Mutex             // one after the other
	silence time.Duration          // so long nothing may come; tests shorten it
}

type voiceFetch struct {
	over chan struct{} // closed at the end
	err  error
}

const fileSilence = time.Minute

// filesClient follows its source to another address, as such sources send on to their stores, but
// only to one with https.
var filesClient = &http.Client{CheckRedirect: func(r *http.Request, before []*http.Request) error {
	if r.URL.Scheme != "https" || len(before) > 5 {
		return http.ErrUseLastResponse
	}
	return nil
}}

func (r *Runtime) voiceFileDir() string { return filepath.Join(r.stateDir, "ear") }

// VoiceFile is where the file with this sum lies on this machine. When it is not there yet, it is
// fetched. That goes on when nobody waits for it any more.
func (r *Runtime) VoiceFile(ctx context.Context, sum string) (string, error) {
	var from string
	var file register.VoiceFile
	var known []string
	for _, v := range allVoices() {
		for _, at := range v.At {
			for _, f := range at.Files {
				known = append(known, f.SHA256)
				if f.SHA256 == sum {
					from, file = at.From+f.Name, f
				}
			}
		}
	}
	if from == "" {
		return "", ErrNoVoiceFile
	}
	path := filepath.Join(r.voiceFileDir(), sum)
	r.ear.mu.Lock()
	if is, err := os.Stat(path); err == nil && is.Size() == file.Bytes {
		r.ear.mu.Unlock()
		return path, nil
	}
	f := r.ear.fetches[sum]
	if f == nil {
		f = &voiceFetch{over: make(chan struct{})}
		if r.ear.fetches == nil {
			r.ear.fetches = map[string]*voiceFetch{}
		}
		r.ear.fetches[sum] = f
		go func() {
			r.ear.line.Lock()
			f.err = r.fetchVoiceFile(from, file, path)
			if f.err == nil {
				r.forgetVoiceFiles(known)
			}
			r.ear.line.Unlock()
			r.ear.mu.Lock()
			delete(r.ear.fetches, sum) // who asks after a failure begins anew
			r.ear.mu.Unlock()
			close(f.over)
		}()
	}
	r.ear.mu.Unlock()
	select {
	case <-f.over:
		return path, f.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// fetchVoiceFile fetches one file. Its errors are for a person.
func (r *Runtime) fetchVoiceFile(from string, file register.VoiceFile, path string) error {
	host := from
	if u, err := url.Parse(from); err == nil {
		host = u.Host
	}
	ctx, cancel := context.WithTimeout(context.Background(), fetchTime)
	defer cancel()
	silence := r.ear.silence
	if silence == 0 {
		silence = fileSilence
	}
	still := time.AfterFunc(silence, cancel)
	defer still.Stop()
	unreachable := fmt.Errorf("what it needs to listen cannot be fetched: this Agenity does not reach %s", host)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Encoding", "identity") // the file as it is: its sum counts
	resp, err := filesClient.Do(req)
	if err != nil {
		return unreachable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("what it needs to listen cannot be fetched: %s answers with %d", host, resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	part, err := os.OpenFile(path+".part", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(part.Name())
	defer part.Close()
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(part, sum, wakes{still, silence}), io.LimitReader(resp.Body, file.Bytes+1))
	var line net.Error
	switch {
	case errors.Is(err, syscall.ENOSPC):
		return errors.New("what it needs to listen cannot be kept: the disk of this Agenity is full")
	case err != nil && (ctx.Err() != nil || errors.As(err, &line) || errors.Is(err, io.ErrUnexpectedEOF)):
		return unreachable
	case err != nil:
		return err
	case n != file.Bytes || hex.EncodeToString(sum.Sum(nil)) != file.SHA256:
		return fmt.Errorf("what came from %s is not the file that Agenity expects, so it was thrown away", host)
	}
	if err := part.Close(); err != nil {
		return err
	}
	return os.Rename(part.Name(), path)
}

// wakes puts off the end of a transfer as long as something comes.
type wakes struct {
	still *time.Timer
	after time.Duration
}

func (w wakes) Write(b []byte) (int, error) {
	w.still.Reset(w.after)
	return len(b), nil
}

// forgetVoiceFiles removes the files that no voice of the register has any more.
func (r *Runtime) forgetVoiceFiles(known []string) {
	all, _ := os.ReadDir(r.voiceFileDir())
	for _, f := range all {
		if !slices.Contains(known, f.Name()) {
			os.Remove(filepath.Join(r.voiceFileDir(), f.Name()))
		}
	}
}
