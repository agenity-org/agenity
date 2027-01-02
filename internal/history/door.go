package history

import (
	"encoding/json"
	"strings"
)

// Door is the tool behind which those of Agenity stand that an agent seldom needs, see docs/adr/0093.
const Door = "more_tools"

// Through is the tool that a call is for and what it is given: that of the call itself, or the one that it reaches through Door.
// Every place that knows our tools by their names asks here, so that the same work is the same work on both ways.
func Through(tool string, args json.RawMessage) (string, json.RawMessage) {
	if tool != Door {
		return tool, args
	}
	var a struct {
		Tool      string
		Arguments json.RawMessage
	}
	_ = json.Unmarshal(args, &a) // what is wrong with it the tool says
	var text string
	if json.Unmarshal(a.Arguments, &text) == nil { // some models put them into a text
		a.Arguments = json.RawMessage(text)
	}
	inner := Named(a.Tool)
	if inner == "" || inner == Door || !strings.HasPrefix(strings.TrimSpace(string(a.Arguments)), "{") || !json.Valid(a.Arguments) {
		return tool, args
	}
	return inner, a.Arguments
}

// Named is the name of a tool of Agenity without what the programs put in front of it.
func Named(tool string) string {
	if name := agenitys(tool); name != "" {
		return name
	}
	return tool
}
