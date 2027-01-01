package mcpserver

import (
	"encoding/json"

	"github.com/agenity-org/agenity/internal/connectors"
)

// proposeConnectorTool is how an agent hands in a connector that a person has asked for (docs/adr/0077).
func proposeConnectorTool() map[string]any {
	return map[string]any{"name": "agenity.propose_connector", "description": "Hand in a connector that the person has asked for: a folder with a file connector.yaml, and an adapter when the service has a form of its own. In your shell \"agenity connector new <folder>\" lays an example there that works, with what can be in the file, and \"agenity connector try <folder>\" calls each service once and says what does not work: do that first. Nothing is connected until a person has looked at it and said yes, and the account they type themselves, so never ask for a key and write none into a file. Handing it in again takes the place of the one before. Args: files (by the path in the folder, each with its whole text).",
		"inputSchema": map[string]any{"type": "object", "required": []string{"files"}, "properties": map[string]any{
			"files": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "such as {\"connector.yaml\": \"…\", \"adapter.py\": \"…\"}"},
		}}}
}

func (s *Server) proposesConnector(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct{ Files map[string]string }
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	files := connectors.Files{}
	for p, text := range a.Files {
		files[p] = []byte(text)
	}
	p, err := connectors.Here.Propose(files.AtTop(), w.Name)
	if err != nil {
		return nil, &rpcErr{Code: -32602, Message: err.Error() + ". Nothing was handed in"}
	}
	s.changed(w, "connector_proposed", "handed in the connector %q, which waits for a person", p.Name)
	return map[string]any{"ok": true, "note": "It waits for the person under Connectors. They see what it gives, what it talks with and what it asks for, try it with their own account and say yes. Tell them so in one sentence."}, nil
}
