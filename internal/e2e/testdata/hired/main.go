// This is a stand-in for claude-code in the tests: an agent that does its work. It hears the
// knock of a message, reads it with the tools of its Agenity, and when it says "Take ticket #N" it
// takes that ticket, does what the text of the ticket asks for in the clone where it runs, pushes
// it and hands it in. What it can do is "Write into the file NAME: TEXT".
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var (
	knock  = regexp.MustCompile(`agenity-knock taskID=([0-9a-f-]+)`)
	order  = regexp.MustCompile(`Take ticket #(\d+)`)
	wanted = regexp.MustCompile(`Write into the file ([a-z.]+): ([^"\\]+)`)
)

func main() {
	switch strings.Join(os.Args[1:], " ") {
	case "--version":
		fmt.Println("2.1.357 (Claude Code)")
		return
	case "auth status":
		fmt.Println(`{"loggedIn": true}`)
		return
	}
	fmt.Println("bypass permissions on (shift+tab to cycle)")
	heard := map[string]bool{}
	for lines := bufio.NewScanner(os.Stdin); lines.Scan(); {
		m := knock.FindStringSubmatch(lines.Text())
		if m == nil || heard[m[1]] {
			continue
		}
		heard[m[1]] = true
		message, err := tool("get_task", map[string]any{"taskID": m[1]})
		if err != nil {
			fmt.Println("no message:", err)
			continue
		}
		for _, o := range order.FindAllStringSubmatch(message, 1) {
			number, _ := strconv.Atoi(o[1])
			if err := does(number); err != nil {
				fmt.Printf("ticket #%d: %v\n", number, err)
				_, _ = tool("send_to_session", map[string]any{"name": "operator", "body": fmt.Sprintf("I cannot do ticket #%d: %v", number, err)})
			}
		}
	}
}

func does(number int) error {
	text, err := tool("project_ticket", map[string]any{"do": "take", "number": number})
	if err != nil {
		return err
	}
	var taken struct {
		Repo   string `json:"push_to"`
		Branch string `json:"branch"`
		Into   string `json:"into"`
	}
	if err := json.Unmarshal([]byte(text), &taken); err != nil || taken.Repo == "" {
		return fmt.Errorf("what is this: %s", text)
	}
	if text, err = tool("ticket", map[string]any{"number": number}); err != nil {
		return err
	}
	work := wanted.FindStringSubmatch(text)
	if work == nil {
		return fmt.Errorf("nobody says what to do: %s", text)
	}
	for _, args := range [][]string{{"fetch", "-q", "origin", taken.Into}, {"checkout", "-q", "-B", taken.Branch, "FETCH_HEAD"}} {
		if err := git(args...); err != nil {
			return err
		}
	}
	if err := os.WriteFile(work[1], []byte(strings.TrimSpace(work[2])+"\n"), 0o600); err != nil {
		return err
	}
	for _, args := range [][]string{{"add", work[1]}, {"commit", "-q", "-m", fmt.Sprintf("What ticket #%d asks for", number)}, {"push", "-q", taken.Repo, taken.Branch}} {
		if err := git(args...); err != nil {
			return err
		}
	}
	_, err = tool("project_ticket", map[string]any{"do": "hand_in", "number": number, "text": "It is in " + work[1] + "."})
	return err
}

// git runs in the clone that Agenity has made, with the account that Agenity has given it.
func git(args ...string) error {
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %v: %w: %s", args, err, out)
	}
	return nil
}

// tool calls one of the tools of Agenity, and returns the text of the answer.
func tool(name string, args map[string]any) (string, error) {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "agenity." + name, "arguments": args}})
	at := strings.TrimSuffix(strings.Replace(os.Getenv("CHEPHERD_MCP_URL"), "ws", "http", 1), "/ws")
	req, err := http.NewRequest(http.MethodPost, at, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+os.Getenv("CHEPHERD_TOKEN"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var got struct {
		Result struct {
			IsError bool
			Content []struct{ Text string }
		}
	}
	if json.Unmarshal(b, &got) != nil || len(got.Result.Content) == 0 {
		return "", fmt.Errorf("%s: %s", resp.Status, b)
	}
	if got.Result.IsError {
		return "", errors.New(got.Result.Content[0].Text)
	}
	return got.Result.Content[0].Text, nil
}
