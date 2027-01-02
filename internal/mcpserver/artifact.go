package mcpserver

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/runtime"
)

// What an agent makes for a person lies in the library of artifacts (docs/adr/0068), and this is the one tool with which it
// puts something there. Whose it is, at which ticket and by which program follows from the agent alone.

const mostHandingIn = time.Minute // its files come out of its container

func artifactTools() []map[string]any {
	kinds := []string{}
	for _, k := range artifacts.Kinds {
		kinds = append(kinds, string(k))
	}
	text := func(what string) map[string]any { return map[string]any{"type": "string", "description": what} }
	return []map[string]any{
		{"name": "agenity.artifact", "description": "Put something into the Library that you have made for a person to look at or to keep: a page, a picture, a document, a table or a drawing. It stays there with all its versions, with its ticket and with you as its maker, also when your folder is gone. Call it with the finished files. Call it once more with better ones and with replaces, and it is the next version of the same thing: do not make a second one beside it. A page is shown without running anything in it: what it has to say stands there without a script, and its styles and pictures lie in it or beside it and not on another server. Args: file (or files, when a page comes with its pictures and styles: the page first), title, says (optional), asked (optional), replaces (optional), kind (optional), ticket (optional). Never for the source code of the project, its own documentation, test or build output, or anything with a password or a key in it.", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"file":     text("the path in your folder"),
				"files":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "instead of file: the paths of all that belong to this one thing, the page or the main file first"},
				"title":    text("what a person would call it"),
				"says":     text("one or two sentences: what it shows, or what is new in this version"),
				"asked":    map[string]any{"type": "boolean", "description": "true when the person has asked for exactly this. Then it is shown to them, and they say where it stays: do not send it to them once more"},
				"replaces": text("what this is a new version of: its id from an earlier answer, or its title"),
				"kind":     map[string]any{"type": "string", "enum": kinds, "description": "without it the ending of the file says it"},
				"ticket":   map[string]any{"type": "integer", "description": "the number of the ticket for which it was made. Without it the one that you work at"},
			},
		}},
	}
}

// yes is given as true, "true" or "yes".
type yes bool

func (y *yes) UnmarshalJSON(b []byte) error {
	switch strings.ToLower(strings.Trim(string(b), `" `)) {
	case "true", "yes", "1":
		*y = true
	}
	return nil
}

func (s *Server) artifactCall(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct {
		File, Files                 paths
		Title, Says, Replaces, Kind string
		Asked                       yes
		Ticket                      number
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "the arguments cannot be read: " + err.Error()}
	}
	if !w.agent {
		return nil, &rpcErr{Code: -32000, Message: "an agent puts in what it has made, and the caller is no agent"}
	}
	files := append(a.File, a.Files...)
	if len(files) == 0 {
		return nil, &rpcErr{Code: -32602, Message: "file is needed: the path in your folder of what you have made"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), mostHandingIn)
	defer cancel()
	is, came, not, err := s.rt.Makes(ctx, w.Name, runtime.Made{Files: files, Title: a.Title, Says: a.Says, Kind: artifacts.Kind(strings.ToLower(a.Kind)), Ticket: int(a.Ticket), Replaces: a.Replaces, Asked: bool(a.Asked)})
	var secret artifacts.Secret
	switch {
	case errors.Is(err, artifacts.ErrNothing):
		return nil, &rpcErr{Code: -32602, Message: "Nothing was put in, because none of the files could be taken.\n" + strings.Join(not, "\n")}
	case errors.Is(err, artifacts.ErrNotThere):
		return nil, &rpcErr{Code: -32602, Message: fmt.Sprintf("In the Library of this project is no “%s” that you can go on with. Leave replaces out, and it is a new thing", a.Replaces)}
	case errors.As(err, &secret), errors.Is(err, artifacts.ErrFull), errors.Is(err, runtime.ErrNoLibrary), errors.Is(err, runtime.ErrOthersRead):
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	case err != nil:
		fmt.Fprintf(os.Stderr, "mcp: agenity.artifact of %s: %v\n", w.Name, err)
		return nil, &rpcErr{Code: -32000, Message: "it could not be put into the Library now. Your files are where they were, so call it again later"}
	}
	if is.ID == "" { // it is there and lies with somebody else, and that is not for this agent to know
		return map[string]any{"note": "This is in the Library already."}, nil
	}
	note := fmt.Sprintf("It lies in the Library as version %d.", cmp.Or(is.Last, is.Version))
	if came == artifacts.Known {
		note = "Exactly this is in the Library already, and nothing was added."
	} else if is.Level == artifacts.Organization {
		note += fmt.Sprintf(" Everybody goes on with version %d until the owner of this Agenity has said yes to yours.", is.Version)
	}
	if (bool(a.Asked) || is.Waits()) && came != artifacts.Known { // what waits for them they say about its newest version
		if _, err := s.rt.TellsOfArtifact(ctx, w.Name, a.Says, is); err != nil {
			fmt.Fprintf(os.Stderr, "mcp: agenity.artifact of %s is not shown: %v\n", w.Name, err)
			note += " The person was not told: send them a line about it."
		} else {
			note += " The person sees it now: do not send it to them once more."
		}
	}
	if len(not) > 0 {
		note += " Not all files went along:\n" + strings.Join(not, "\n")
	}
	return map[string]any{"id": is.ID, "title": is.Title, "kind": is.Kind, "version": cmp.Or(is.Last, is.Version), "note": note}, nil
}
