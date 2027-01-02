package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/agenity-org/agenity/internal/runtime"
)

// Agenity itself on a model that is paid by use, while no subscription answers (see
// internal/runtime/itself_instead.go). It has the four tools of Agenity itself and nothing else,
// and what it costs is counted like every other call.

const (
	mostInsteadSteps  = 8       // calls for one answer: it looks at the projects, passes something on, and speaks
	mostInsteadWords  = 4000    // tokens of one of them
	mostInsteadAnswer = 8 << 20 // bytes
	mostToolText      = 60_000  // letters of what a tool says
)

// thoughts are what some models write in front of their answer.
var thoughts = regexp.MustCompile(`(?s)^\s*<think>.*?</think>`)

// insteadSaid is the message of a model, with what it wants to use.
type insteadSaid struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	Reasoning string `json:"reasoning_content,omitempty"` // some want their own thoughts back between two steps
	Calls     []struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls,omitempty"`
}

// AnswersInstead lets that model answer one message. It returns its last words.
func (s *Server) AnswersInstead(ctx context.Context, instructions, heard string) (string, error) {
	talk := []any{map[string]string{"role": "system", "content": instructions}, map[string]string{"role": "user", "content": heard}}
	for range mostInsteadSteps {
		said, err := s.asksInstead(ctx, talk)
		if err != nil {
			return "", err
		}
		if len(said.Calls) == 0 {
			words := strings.TrimSpace(thoughts.ReplaceAllString(said.Content, ""))
			if words == "" {
				return "", errors.New("its answer is empty")
			}
			return words, nil
		}
		said.Role = "assistant"
		talk = append(talk, said)
		for _, c := range said.Calls {
			if err := ctx.Err(); err != nil { // the next message could have the word of somebody else
				return "", err
			}
			s.rt.ItselfDid("uses", strings.TrimPrefix(c.Function.Name, "agenity.")+" "+c.Function.Arguments)
			got := s.toolInstead(c.Function.Name, c.Function.Arguments)
			s.rt.ItselfDid("gets", got)
			talk = append(talk, map[string]string{"role": "tool", "tool_call_id": c.ID, "content": got})
		}
	}
	return "", fmt.Errorf("it has used its tools %d times and said nothing", mostInsteadSteps)
}

// toolInstead does what it asks for, and says what came of it, also when that is a fault.
func (s *Server) toolInstead(name, args string) string {
	name = strings.TrimPrefix(name, "agenity.")
	if !onlyItself(name) {
		return "There is no tool " + name + "."
	}
	out, fault := s.itselfDoes(name, json.RawMessage(args))
	if fault != nil {
		return "It did not work: " + fault.Message
	}
	text, err := json.Marshal(out)
	if err != nil {
		return "It did not work: " + err.Error()
	}
	if letters := []rune(string(text)); len(letters) > mostToolText {
		return string(letters[:mostToolText]) + " … (cut here)"
	}
	return string(text)
}

// toolsInstead are the four tools in the form of this interface, which allows no dot in a name.
func toolsInstead() (all []any) {
	for _, t := range itsTools() {
		schema := map[string]any{}
		for name, value := range t["inputSchema"].(map[string]any) {
			if must, ok := value.([]string); !ok || must != nil { // null is no list for some
				schema[name] = value
			}
		}
		all = append(all, map[string]any{"type": "function", "function": map[string]any{
			"name": strings.TrimPrefix(t["name"].(string), "agenity."), "description": t["description"], "parameters": schema,
		}})
	}
	return all
}

func (s *Server) asksInstead(ctx context.Context, talk []any) (said insteadSaid, err error) {
	call, err := s.rt.InsteadCall()
	if err != nil {
		return said, err
	}
	body, err := json.Marshal(map[string]any{"model": call.Model.ID, "messages": talk, "tools": toolsInstead(), "max_tokens": mostInsteadWords})
	if err != nil {
		return said, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(call.Address, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return said, errors.New("the address of the source of models cannot be read")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+call.Key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil { // it may have worked on it, and takes money for that
			s.rt.CountModel(call, runtime.Spent{In: int64(len(body) / 4), Guessed: 1})
			return said, errors.New("it took too long")
		}
		return said, errors.New("it cannot be reached: " + withoutKey(err.Error(), call.Key))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		status := call.Means(resp.StatusCode, body)
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			s.rt.KeyRefused(call, resp.StatusCode)
		}
		// The key goes first: some repeat it, and of one that is cut in the middle a part would stay.
		why := []rune(strings.Join(strings.Fields(withoutKey(string(body), call.Key)), " "))
		return said, &runtime.Refusal{Status: status, Said: string(why[:min(len(why), 300)])}
	}
	m := &meter{from: resp.Body, asked: len(body), done: func(used runtime.Spent) { s.rt.CountModel(call, used) }}
	defer m.Close()
	text, err := io.ReadAll(io.LimitReader(m, mostInsteadAnswer))
	if err != nil {
		return said, errors.New("its answer broke off")
	}
	var a struct {
		Choices []struct {
			Message insteadSaid `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(text, &a); err != nil || len(a.Choices) == 0 {
		return said, errors.New("its answer cannot be read")
	}
	return a.Choices[0].Message, nil
}
