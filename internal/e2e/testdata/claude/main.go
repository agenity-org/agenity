// This is a stand-in for claude-code in the tests: it takes the arguments for a
// conversation as 2.1.185 and 2.1.357 were measured to, keeps the conversation in
// the same file, begins a new one at /clear, runs the SessionStart hooks of
// --settings, and asks the model at ANTHROPIC_BASE_URL about each line. Somebody is
// signed in when there is a sign-in in the folder that the real one takes for it.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/google/uuid"
)

func main() {
	end := make(chan os.Signal, 1)
	signal.Notify(end, syscall.SIGTERM)
	go func() { <-end; os.Exit(143) }()

	if strings.Join(os.Args[1:], " ") == "--version" {
		fmt.Println("2.1.357 (Claude Code)")
		return
	}
	config := cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(os.Getenv("HOME"), ".claude"))
	signIn := filepath.Join(cmp.Or(os.Getenv("CLAUDE_SECURESTORAGE_CONFIG_DIR"), config), ".credentials.json")
	switch strings.Join(os.Args[1:], " ") {
	case "auth status":
		_, err := os.Stat(signIn)
		fmt.Printf("{\n  \"loggedIn\": %v\n}\n", err == nil)
		return
	case "auth login": // whoever asks is signed in, and nothing is in the file
		if err := os.WriteFile(signIn, []byte("{}\n"), 0o600); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		return
	}

	set := map[string]string{}
	for i := 1; i+1 < len(os.Args); i++ {
		set[os.Args[i]] = os.Args[i+1]
	}
	cwd, _ := os.Getwd()
	project := filepath.Join(config, "projects", regexp.MustCompile(`[^a-zA-Z0-9]`).ReplaceAllString(cwd, "-"))
	file := func(id string) string { return filepath.Join(project, id+".jsonl") }
	id, source := cmp.Or(set["--session-id"], uuid.NewString()), "startup"
	var said []string
	if again := set["--resume"]; again != "" {
		id, source = again, "resume"
		b, err := os.ReadFile(file(id))
		if err != nil {
			fmt.Println("No conversation found with session ID: " + id)
			os.Exit(1)
		}
		if text := strings.TrimSpace(string(b)); text != "" {
			said = strings.Split(text, "\n")
		}
	} else if _, err := os.Stat(file(id)); err == nil {
		fmt.Println("Error: Session ID " + id + " is already in use.")
		os.Exit(1)
	}
	ask := func(maxTokens int, messages ...string) (answer string, err error) {
		body, _ := json.Marshal(map[string]any{"agent": os.Getenv("CHEPHERD_AGENT_NAME"), "model": set["--model"], "max_tokens": maxTokens, "system": set["--append-system-prompt"], "messages": messages})
		resp, err := http.Post(os.Getenv("ANTHROPIC_BASE_URL")+"/v1/messages", "application/json", bytes.NewReader(body))
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		return string(b), err
	}
	save := func() {
		if err := os.MkdirAll(project, 0o700); err != nil {
			fmt.Println(err)
		}
		// In one step: a stop between emptying the file and writing it would lose all.
		beside := file(id) + ".new"
		err := os.WriteFile(beside, []byte(strings.Join(said, "\n")+"\n"), 0o600)
		if err == nil {
			err = os.Rename(beside, file(id))
		}
		if err != nil {
			fmt.Println(err)
		}
	}
	hooks := func(source string) {
		var settings struct {
			Hooks struct {
				SessionStart []struct{ Hooks []struct{ Command string } }
			}
		}
		given := []byte(set["--settings"])
		if b, err := os.ReadFile(set["--settings"]); err == nil {
			given = b
		}
		_ = json.Unmarshal(given, &settings)
		input, _ := json.Marshal(map[string]string{"session_id": id, "transcript_path": file(id), "cwd": cwd, "hook_event_name": "SessionStart", "source": source})
		for _, some := range settings.Hooks.SessionStart {
			for _, hook := range some.Hooks {
				cmd := exec.Command("sh", "-c", hook.Command)
				cmd.Stdin = bytes.NewReader(input)
				if out, err := cmd.CombinedOutput(); err != nil || len(out) > 0 {
					fmt.Printf("a hook: %v %s\n", err, out)
				}
			}
		}
	}
	hooks(source)
	_, _ = ask(1, "quota") // it does so at each start
	for _, line := range said {
		fmt.Println(line)
	}
	fmt.Println("bypass permissions on (shift+tab to cycle)")

	lines := bufio.NewScanner(os.Stdin)
	for lines.Scan() {
		word := strings.TrimSpace(lines.Text())
		switch word {
		case "":
			continue
		case "/exit":
			os.Exit(0)
		case "/clear":
			id, said = uuid.NewString(), nil
			save() // the real one has a few lines of its own in there
			hooks("clear")
			fmt.Println("(no content)")
			continue
		}
		said = append(said, word)
		save() // also when it ends before the answer
		answer, err := ask(32000, said...)
		if err != nil {
			fmt.Println(err)
			continue
		}
		said = append(said, answer)
		save()
		fmt.Println(answer)
	}
}
