package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"syscall"
	"testing"
	"time"
)

// The first answer of the hub already says that it has a TURN relay: whoever asks at its
// start would go on without one otherwise.
func TestTheHubAnswersWhenItIsReady(t *testing.T) {
	turn := freeUDP(t)
	for range 10 {
		url := fmt.Sprintf("127.0.0.1:%d", freePort(t))
		until, ended := make(chan os.Signal, 1), make(chan error, 1)
		go func() { ended <- serve(&config{listen: url, turnListen: turn, turnSecret: "a-secret"}, until) }()
		var resp *http.Response
		var err error
		for limit := time.Now().Add(10 * time.Second); time.Now().Before(limit); { // without a pause: the first answer counts
			if resp, err = http.Get("http://" + url + "/healthz"); err == nil {
				break
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		var health struct{ Turn struct{ Enabled bool } }
		if err := json.NewDecoder(resp.Body).Decode(&health); err != nil || !health.Turn.Enabled {
			t.Errorf("its first answer says %+v, %v", health, err)
		}
		resp.Body.Close()
		until <- syscall.SIGTERM
		if err := <-ended; err != nil {
			t.Error(err)
		}
		isFree(t, turn) // for the next hub
	}
}
