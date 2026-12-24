package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// MergeClaudeNote puts what the daemon notes for an agent into the agent's own
// ~/.claude.json. It runs in the agent's container, before claude-code. What the
// note says wins. All the rest stays as the agent has it, above all the tool
// servers that it added and what it knows of its folders. Of a file that is
// missing or broken, only the note is left.
func MergeClaudeNote(note, file string) error {
	b, err := os.ReadFile(note)
	if err != nil {
		return err
	}
	var says, has map[string]json.RawMessage
	if err := json.Unmarshal(b, &says); err != nil {
		return fmt.Errorf("%s: %w", note, err)
	}
	b, err = os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if json.Unmarshal(b, &has) != nil || has == nil {
		has = map[string]json.RawMessage{}
	}
	for k, v := range says {
		if k == "projects" { // folder by folder, and in each one setting by setting
			v = overlay(has[k], v, 2)
		}
		has[k] = v
	}
	if b, err = json.Marshal(has); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".claude.json-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}

// overlay is has with what says adds to it or changes in it, down to that depth.
func overlay(has, says json.RawMessage, depth int) json.RawMessage {
	var h, s map[string]json.RawMessage
	if depth == 0 || json.Unmarshal(has, &h) != nil || h == nil || json.Unmarshal(says, &s) != nil {
		return says
	}
	for k, v := range s {
		h[k] = overlay(h[k], v, depth-1)
	}
	b, err := json.Marshal(h)
	if err != nil {
		return says
	}
	return b
}
