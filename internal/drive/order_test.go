package drive

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestTheEnvironmentOfTheProgram(t *testing.T) {
	was := []string{"HOME=/home/agent", "SETTINGS=for the terminal", "SETTINGS_OF_OTHERS=1", "ODD"}
	got := withEnv(was, map[string]string{"SETTINGS": "a=b", "NEW": ""})
	want := []string{"HOME=/home/agent", "SETTINGS_OF_OTHERS=1", "ODD", "AGENITY_OVER_ACP=1", "NEW=", "SETTINGS=a=b"}
	if !slices.Equal(got, want) {
		t.Errorf("it is\n%q, want\n%q", got, want)
	}
	if was[1] != "SETTINGS=for the terminal" {
		t.Error("the program in its terminal gets the changed one as well")
	}
	if got := withEnv(nil, nil); !slices.Equal(got, []string{"AGENITY_OVER_ACP=1"}) {
		t.Errorf("without anything: %q", got)
	}
}

func TestOldConversationsGoAway(t *testing.T) {
	dir := t.TempDir()
	month := time.Now().Add(-31 * 24 * time.Hour)
	put := func(name, file string, old bool) {
		at := filepath.Join(dir, name, file)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if old {
			if err := os.Chtimes(at, month, month); err != nil {
				t.Fatal(err)
			}
		}
	}
	put("this", nameFile, true)
	put("old", nameFile, true)
	put("goes on", nameFile, true)
	put("goes on", "1.lines", false)
	put("of somebody else", "notes.txt", true)
	forget(filepath.Join(dir, "this"), time.Now().Add(-oldStores))
	var left []string
	all, _ := os.ReadDir(dir)
	for _, e := range all {
		left = append(left, e.Name())
	}
	if want := []string{"goes on", "of somebody else", "this"}; !slices.Equal(left, want) {
		t.Errorf("there are %q, want %q", left, want)
	}
}

func TestAnOrder(t *testing.T) {
	if code, err := Carry("rubbish"); code == 0 || err == nil {
		t.Errorf("rubbish is an order: %d, %v", code, err)
	}
	if code, err := Carry(`{"dir":"x"}`); code == 0 || err == nil {
		t.Errorf("an order without a program is one: %d, %v", code, err)
	}
	var back Order
	is := Order{Dir: ".agenity/x", Program: []string{"a", "b c"}, Env: map[string]string{"A": `{"b":"ü"}`}, Terminal: []string{"a"}, Alone: 10}
	if err := json.Unmarshal([]byte(is.String()), &back); err != nil || back.String() != is.String() || strings.Contains(is.String(), "\n") {
		t.Errorf("%s comes back as %s: %v", is, back, err)
	}
}

// A server that a program has started stands in a group of its own, and ends with the program.
func TestWhatAProgramStartedEndsWithIt(t *testing.T) {
	cmd := exec.Command("sh", "-c", `setsid sh -c 'sleep 60 & echo $! > "$0"; wait' "$0" & wait`, filepath.Join(t.TempDir(), "pid"))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var below int
	for range 200 {
		b, _ := os.ReadFile(cmd.Args[3])
		if below, _ = strconv.Atoi(string(bytes.TrimSpace(b))); below > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if below == 0 {
		t.Fatal("the server has not begun")
	}
	killAll(cmd.Process.Pid)
	_ = cmd.Wait()
	for range 200 {
		if syscall.Kill(below, 0) != nil {
			return
		}
		b, _ := os.ReadFile("/proc/" + strconv.Itoa(below) + "/stat")
		if bytes.Contains(b, []byte(") Z ")) { // nobody has taken its end
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = syscall.Kill(below, syscall.SIGKILL)
	t.Error("the server of the program goes on without it")
}

func TestWhatAFaultMeans(t *testing.T) {
	for _, c := range []struct{ fault, want string }{
		{`{"code":-32603,"message":"Internal error","data":{"status":402,"message":"Insufficient balance"}}`, OfLimit},
		{`{"code":-32603,"message":"Internal error","data":{"status":429}}`, OfLimit},
		{`{"code":-32003,"message":"provider.quota"}`, OfLimit},
		{`{"code":-32003,"message":"No more for today"}`, OfLimit},
		{`{"code":-32000,"message":"Please come in"}`, OfSignIn},
		{`{"code":-32603,"message":"x","data":{"status":401}}`, OfSignIn},
		{`{"code":-32603,"message":"Model not found: a/b"}`, OfModel},
		{`{"code":-32603,"message":"x","data":{"status":503}}`, OfMaker},
		{`{"code":-32000,"message":"prompt is too long"}`, OfRoom}, // the words know more than the number
		{`{"code":-32602,"message":"Invalid params"}`, OfUs},
		{`{"code":-32603,"message":"x","data":"no object"}`, OfUs},
	} {
		var e wireError
		if err := json.Unmarshal([]byte(c.fault), &e); err != nil {
			t.Fatal(err)
		}
		if got, _ := e.failure(); got.Class != c.want {
			t.Errorf("%s is %q, want %q", c.fault, got.Class, c.want)
		}
	}
}
