// This is a stand-in for claude-code in the tests: an agent that does its work. It hears the
// knock of a message, reads it with the tools of its Agenity, and when it says "Take ticket #N" it
// takes that ticket, does what the text of the ticket asks for in the clone where it runs, pushes
// it and hands it in. What it can do is "Write into the file NAME: TEXT". Of the page of a ticket it
// does what stands there, also when that is to write its test ("Write into the test NAME: LINE | LINE").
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

	tests  = regexp.MustCompile(`You write the test of ticket #(\d+)`)
	tested = regexp.MustCompile(`has written the test of ticket #(\d+)`)
	green  = regexp.MustCompile(`(?s)The round of your push is green.*The test of ticket #(\d+) is green`)
	begins = regexp.MustCompile(`(?m)^(?:1\. |    )(git .+)$`)
	ends   = regexp.MustCompile(`(?m)then: (git push .+)$`)
	talk   = regexp.MustCompile(`--(?:session-id|resume) ([0-9a-f-]+)`)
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
		page(m[1], message)
		for _, o := range order.FindAllStringSubmatch(message, 1) {
			number, _ := strconv.Atoi(o[1])
			if err := does(number); err != nil {
				fmt.Printf("ticket #%d: %v\n", number, err)
				_, _ = tool("send_to_session", map[string]any{"name": "operator", "body": fmt.Sprintf("I cannot do ticket #%d: %v", number, err)})
			}
		}
	}
}

// page does what stands on the page of a ticket, and keeps what it has read in the home of its person.
func page(id, message string) {
	var is struct {
		Input struct{ Parts []struct{ Text string } }
	}
	_ = json.Unmarshal([]byte(message), &is)
	text := ""
	for _, p := range is.Input.Parts {
		text += p.Text
	}
	_ = os.MkdirAll(os.Getenv("HOME")+"/heard", 0o700)
	kept := fmt.Sprintf("%s/heard/%s %s", os.Getenv("HOME"), os.Getenv("CHEPHERD_AGENT_NAME"), id)
	_ = os.WriteFile(kept, []byte(text), 0o600)
	its := ""
	if m := talk.FindStringSubmatch(strings.Join(os.Args[1:], " ")); m != nil {
		its = m[1]
	}
	_, _ = tool("said", map[string]any{"turn": "begins", "talk": its})
	did, err := "Nothing.", error(nil)
	if m := tests.FindStringSubmatch(text); m != nil {
		did, err = "Its test is pushed.", writes(text, "test", m[1], ends.FindStringSubmatch(text))
	} else if m := tested.FindStringSubmatch(text); m != nil {
		did, err = "It is pushed.", writes(text, "file", m[1], []string{"", "git push origin HEAD"})
	} else if m := green.FindStringSubmatch(text); m != nil {
		number, _ := strconv.Atoi(m[1])
		did = "It is handed in."
		_, err = tool("write_ticket", map[string]any{"number": number, "column": "uat", "comment": "It does what the ticket says."})
	}
	if err != nil {
		did = err.Error()
	}
	fmt.Println(did)
	_ = os.WriteFile(kept+" did", []byte(did), 0o600)
	_, _ = tool("said", map[string]any{"text": did, "talk": its})
}

// writes does a piece of a ticket: what its page says for the beginning, one file, and a push.
func writes(text, what, ticket string, push []string) error {
	begin, work := begins.FindStringSubmatch(text), regexp.MustCompile("(?m)Write into the "+what+" ([a-z_.]+): (.+)$").FindStringSubmatch(text)
	if begin == nil || work == nil || push == nil {
		return fmt.Errorf("the page does not say what to do: %s", text)
	}
	for _, do := range []func() error{
		func() error { return shell(begin[1]) },
		func() error {
			return os.WriteFile(work[1], []byte(strings.ReplaceAll(work[2], " | ", "\n")+"\n"), 0o600)
		},
		func() error { return git("add", work[1]) },
		func() error { return git("commit", "-q", "-m", "The "+what+" of #"+ticket) },
		func() error { return shell(push[1]) },
	} {
		if err := do(); err != nil {
			return err
		}
	}
	return nil
}

func shell(line string) error {
	if out, err := exec.Command("sh", "-c", line).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", line, err, out)
	}
	return nil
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
