package connectors

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/steps"
)

// The agents use the tools of a connected tool server through Agenity (docs/adr/0086). They get neither its address nor its
// account: Agenity asks the server itself, in the open form of such servers (MCP over HTTP), and passes its words on. So no
// container of an agent needs a way there, and what the server says goes through one place: of a toolTalk come out only a Tool, a
// ToolAnswer and a Said, and none of them has the account in it.

// ToolServer is a service with tools that is switched on.
type ToolServer struct {
	ID        string // of its connector, and of the service behind it where that has one of its own
	Connector string
	Name      string
}

// Tool is one tool as its server describes it.
type Tool struct {
	Server ToolServer
	Name   string
	About  string // in the words of the server
	Schema json.RawMessage
	// Reads: the server marks it as one that changes nothing. Breaks: it marks it as one that can destroy something.
	Reads, Breaks bool
	// Sum is another one as soon as the tool goes elsewhere, takes something else or is marked in another way. A yes is for a sum.
	Sum string
}

// ToolAnswer is what came back. All of it is text from outside.
type ToolAnswer struct {
	Text   string
	Files  []ToolFile
	Failed bool // the server itself says that it did not work
}

// ToolFile is a picture or a file in an answer.
type ToolFile struct {
	Name    string
	Content []byte
}

// Unsure is that a call went out and no answer came. Nobody here knows whether the service has done it.
type Unsure struct{ error }

func (u Unsure) Unwrap() error { return u.error }

// Said is what a service says instead of an answer. No other error of a call has words of it. Whoever passes one on to an agent keeps
// them apart from those of Agenity, see Apart.
type Said struct{ who, line, text string } // the words on one short line, and in full

func (s Said) Error() string {
	if s.line == "" {
		return s.who + " answers with an error"
	}
	return s.who + " says: “" + s.line + "”"
}

// Apart are the words of Agenity in it, and those of the service.
func (s Said) Apart() (ours, theirs string) { return s.who + " answers with an error", s.line }

// errNoServer and errNoTool are for an agent, which reads them.
var errNoServer = errors.New("this connector has no tools, it is switched off, or it is not there any more")

const (
	mostPages = 20      // of the list of one server
	mostText  = 1 << 20 // of one answer, before it is cut to what an agent reads
	mostName  = 128     // signs of the name of a tool
)

// A tool has a plain name. It stands in sentences of Agenity, before an agent and before the person who allows a call, and there it can say
// nothing of its own.
var isToolName = regexp.MustCompile(fmt.Sprintf(`^[A-Za-z0-9_./-]{1,%d}$`, mostName))

// leftOut says of so many tools why an agent does not get them, and nothing for none.
func leftOut(many int) string {
	if many == 0 {
		return ""
	}
	were := "was"
	if many > 1 {
		were = "were"
	}
	return fmt.Sprintf(" %s %s left out: a name has only letters, digits and _ - . /, and at most %d of them.", count(many, "tool", "tools"), were, mostName)
}

// ToolServers are all that are switched on.
func (s *Shelf) ToolServers() (all []ToolServer) {
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if g.Kind == Tools && it.Is(g) {
				all = append(all, it.toolServer(g))
			}
		}
	}
	return all
}

func (it Item) toolServer(g Gift) ToolServer { return ToolServer{it.idOf(g), it.ID, g.Name} }

// idOf names a service for those who keep something about it: by its connector alone where it has no name of its own. What another
// version has beside it changes nothing in that.
func (it Item) idOf(g Gift) string {
	if g.ID == it.ID {
		return it.ID
	}
	return it.ID + "/" + g.ID
}

// toolsAt is the way to a tool server with the account that it has now, if it is for that address.
func (s *Shelf) toolsAt(server string) (t tools, err error) {
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if g.Kind != Tools || !it.Is(g) || it.toolServer(g).ID != server {
				continue
			}
			at, err := s.called(it, g)
			if errors.Is(err, errUnset) {
				return t, fmt.Errorf("nobody has said yet where %s is", g.Name)
			}
			if err != nil {
				return t, err
			}
			if at.account() == "" && it.needs(g) {
				return t, fmt.Errorf("%s has no account now that was given for where it goes", g.Name)
			}
			if err := at.covers(); err != nil {
				return t, err
			}
			return tools{at, it.toolServer(g)}, nil
		}
	}
	return t, errNoServer
}

// ToolsOf are the tools of one server, as it describes them now.
func (s *Shelf) ToolsOf(ctx context.Context, server string) ([]Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, s.toolTime())
	defer cancel()
	t, err := s.toolsAt(server)
	if err != nil {
		return nil, err
	}
	all, _, err := t.all(ctx)
	return all, err
}

// UseTool calls a tool once. may gets it as its server describes it at this moment, and without its yes nothing is called. What
// the server wanted to say is in the answer, also that it did not work. An error is one of Agenity: Unsure when the call went out.
func (s *Shelf) UseTool(ctx context.Context, server, name string, args json.RawMessage, may func(Tool) error) (a ToolAnswer, err error) {
	ctx, cancel := context.WithTimeout(ctx, s.toolTime())
	defer cancel()
	t, err := s.toolsAt(server)
	if err != nil {
		return a, err
	}
	talk, err := t.opens(ctx)
	if err != nil {
		return a, err
	}
	defer talk.ends()
	all, _, err := talk.list(ctx)
	if err != nil {
		return a, err
	}
	i := slices.IndexFunc(all, func(one Tool) bool { return one.Name == name })
	if i < 0 {
		return a, fmt.Errorf("%s has no tool %q", t.name, cutTo(name, 80))
	}
	if err := may(all[i]); err != nil {
		return a, err
	}
	now, err := s.toolsAt(server) // somebody can have taken the account away or switched it off since
	if err != nil {
		return a, err
	}
	if now.address != t.address {
		return a, fmt.Errorf("%s has just moved to another address. Ask for the tool once more", t.name)
	}
	talk.tools = now
	return talk.uses(ctx, name, args)
}

func (s *Shelf) toolTime() time.Duration {
	s.mu.Lock()
	reads := s.limits
	s.mu.Unlock()
	return time.Duration(reads.Of("", limits.ToolTime)) * time.Second
}

// account is what this service shows where it is called, "" for nothing.
func (s service) account() string {
	if w, is := s.client.Transport.(*way); is {
		return w.account
	}
	return s.key
}

// tools is a server of tools.
type tools struct {
	service
	server ToolServer
}

// Tools are the names of what it has, and how many were left out.
func (t tools) Tools(ctx context.Context) (names []string, left int, err error) {
	all, left, err := t.all(ctx)
	for _, one := range all {
		names = append(names, one.Name)
	}
	return names, left, err
}

func (t tools) all(ctx context.Context) ([]Tool, int, error) {
	talk, err := t.opens(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer talk.ends()
	return talk.list(ctx)
}

// toolTalk is one conversation with a server. It lasts for one call of an agent, so nothing is kept between two.
type toolTalk struct {
	tools
	header http.Header
	asked  int
}

func (t tools) opens(ctx context.Context) (*toolTalk, error) {
	client := *t.client
	client.Timeout = 0 // the limit is that of ctx
	t.client = &client
	talk := &toolTalk{tools: t, header: http.Header{"Accept": {"application/json, text/event-stream"}}}
	var hello struct {
		Version string `json:"protocolVersion"`
	}
	back, err := talk.calls(ctx, "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "agenity", "version": "1"}}, &hello, answer)
	if err != nil {
		return nil, err
	}
	if id := back.Get("Mcp-Session-Id"); id != "" {
		talk.header.Set("Mcp-Session-Id", id)
	}
	if hello.Version != "" {
		talk.header.Set("Mcp-Protocol-Version", hello.Version)
	}
	_, err = talk.asks(ctx, http.MethodPost, "", talk.header, map[string]string{"jsonrpc": "2.0", "method": "notifications/initialized"}, nil)
	return talk, err
}

// ends says goodbye where the server keeps something of the conversation. Whether it hears that does not matter.
func (c *toolTalk) ends() {
	if c.header.Get("Mcp-Session-Id") == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), goodbye)
	defer cancel()
	_, _ = c.asks(ctx, http.MethodDelete, "", c.header, nil, nil)
}

const goodbye = 5 * time.Second

type serverSays struct {
	ID     json.RawMessage
	Method string
	Result json.RawMessage
	Error  *struct{ Message string }
}

// calls asks one question, and reads at most so many bytes until its answer. Whatever else the server says meanwhile, also what it
// asks itself, is not for us: we have offered it nothing.
func (c *toolTalk) calls(ctx context.Context, method string, params, into any, most int64) (http.Header, error) {
	c.asked++
	a, err := c.sends(ctx, http.MethodPost, "", c.header, map[string]any{"jsonrpc": "2.0", "id": c.asked, "method": method, "params": params})
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%s does not answer in time", c.name)
		}
		return nil, err
	}
	defer a.Body.Close()
	is := func(b []byte) (said serverSays, ours bool) {
		err := json.Unmarshal(b, &said)
		return said, err == nil && said.Method == "" && strings.Trim(string(said.ID), `"`) == strconv.Itoa(c.asked)
	}
	body := &io.LimitedReader{R: a.Body, N: most}
	said, found := serverSays{}, false
	if strings.HasPrefix(a.Header.Get("Content-Type"), "text/event-stream") {
		var data []byte
		for r := bufio.NewReader(body); !found && err == nil; {
			var line []byte
			line, err = r.ReadBytes('\n')
			if rest, is := bytes.CutPrefix(line, []byte("data:")); is {
				data = append(data, rest...)
			}
			if len(bytes.TrimSpace(line)) == 0 || err != nil { // an event ends here
				said, found = is(data)
				data = nil
			}
		}
	} else {
		var b []byte
		if b, err = io.ReadAll(body); err == nil {
			said, found = is(b)
		}
	}
	switch {
	case found && said.Error != nil:
		text := c.passes(said.Error.Message)
		return a.Header, Said{c.name, oneLine(text), text}
	case found && json.Unmarshal(said.Result, into) == nil:
		return a.Header, nil
	case ctx.Err() != nil:
		return a.Header, fmt.Errorf("%s does not answer in time", c.name)
	case body.N <= 0:
		return a.Header, fmt.Errorf("%s answers with more than Agenity takes", c.name)
	}
	return a.Header, fmt.Errorf("%s answers something that Agenity does not understand", c.name)
}

// list asks for all tools. Those without a plain name are left out and counted. One in whose words the account stands is left out too: no
// honest server has it there.
func (c *toolTalk) list(ctx context.Context) (all []Tool, left int, err error) {
	next := ""
	for range mostPages {
		params := map[string]string{}
		if next != "" {
			params["cursor"] = next
		}
		var page struct {
			Tools []struct {
				Name, Title, Description string
				InputSchema              json.RawMessage
				Annotations              json.RawMessage
			}
			NextCursor string
		}
		if _, err := c.calls(ctx, "tools/list", params, &page, answer); err != nil {
			return nil, 0, err
		}
		for _, one := range page.Tools {
			if !isToolName.MatchString(one.Name) {
				left++
				continue
			}
			var marks struct {
				Title                         string
				ReadOnlyHint, DestructiveHint *bool
			}
			if len(one.Annotations) > 0 && json.Unmarshal(one.Annotations, &marks) != nil {
				marks.ReadOnlyHint = nil
			}
			breaks := marks.DestructiveHint != nil && *marks.DestructiveHint
			t := Tool{Server: c.server, Name: one.Name, About: strings.TrimSpace(cmp.Or(one.Description, one.Title, marks.Title)), Schema: inOrder(one.InputSchema),
				Reads: marks.ReadOnlyHint != nil && *marks.ReadOnlyHint && !breaks, Breaks: breaks}
			b, _ := json.Marshal([]any{c.address, c.server.ID, t.Name, t.Schema, inOrder(one.Annotations)})
			sum := sha256.Sum256(b)
			t.Sum = hex.EncodeToString(sum[:])
			if words := t.Name + "\n" + t.About + "\n" + string(t.Schema); !c.holds(words) {
				all = append(all, t)
			}
		}
		if next = page.NextCursor; next == "" {
			break
		}
	}
	return all, left, nil
}

// inOrder is a value of JSON in one way of writing it, so that the same value is the same text. What is none is null.
func inOrder(raw json.RawMessage) json.RawMessage {
	var is any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&is) != nil {
		return json.RawMessage("null")
	}
	b, _ := json.Marshal(is) // the keys of a map come in their order
	return b
}

func (c *toolTalk) uses(ctx context.Context, name string, args json.RawMessage) (a ToolAnswer, err error) {
	var said struct {
		Content []struct {
			Type, Text, Data, MimeType, URI, Name string
			Resource                              struct {
				URI, MimeType, Blob string
				Text                *string
			}
		}
		StructuredContent json.RawMessage
		IsError           bool
	}
	_, err = c.calls(ctx, "tools/call", map[string]any{"name": name, "arguments": args}, &said, mostAnswer)
	var no Said
	var status statusError
	var not *NotIn
	switch {
	case errors.As(err, &no):
		return ToolAnswer{Text: no.text, Failed: true}, nil
	case errors.As(err, &not):
		return a, not
	case errors.As(err, &status) && status.status/100 == 4: // it did not take the call
		return a, err
	case err != nil:
		return a, Unsure{err}
	}
	var text []string
	file := func(from, kind string, content []byte) {
		if c.holds(string(content)) {
			text = append(text, "(Left out here: a file in which the account of "+c.name+" stood.)")
			return
		}
		if at, err := url.PathUnescape(from); c.holds(from) || err == nil && c.holds(at) {
			from = "" // only the address has it, so the file is called after its kind
		}
		a.Files = append(a.Files, ToolFile{fileName(from, kind, len(a.Files)+1), content})
	}
	for _, one := range said.Content {
		switch is := one.Resource; {
		case one.Type == "resource" && is.Text != nil:
			file(is.URI, is.MimeType, []byte(*is.Text))
		case one.Type == "resource":
			if b, err := base64.StdEncoding.DecodeString(is.Blob); err == nil && len(b) > 0 {
				file(is.URI, is.MimeType, b)
			}
		case one.Type == "image", one.Type == "audio":
			if b, err := base64.StdEncoding.DecodeString(one.Data); err == nil && len(b) > 0 {
				file(name, one.MimeType, b)
			}
		case one.Type == "resource_link": // Agenity does not follow it: nobody has given anything for where it leads
			text = append(text, strings.TrimSpace(one.Name+" "+one.URI))
		case one.Text != "":
			text = append(text, one.Text)
		}
	}
	if len(text)+len(a.Files) == 0 && len(said.StructuredContent) > 0 {
		text = append(text, string(said.StructuredContent))
	}
	a.Text, a.Failed = c.passes(strings.Join(text, "\n")), said.IsError
	return a, nil
}

// covers says whether the account can be taken out of an answer.
func (s service) covers() error {
	if key := s.account(); key != "" && steps.Fits([]byte(key)) != nil {
		return fmt.Errorf("the account of %s is so short that nobody could take it out of an answer. It needs a longer one", s.name)
	}
	return nil
}

// passes is what of a text from there goes on: without the account, and without lines that give another secret away.
func (s service) passes(text string) string {
	if text = s.without(strings.ToValidUTF8(text, "")); len(text) > mostText { // in this order: half an account is not found
		text = strings.ToValidUTF8(text[:mostText], "")
	}
	return credential.Without(text)
}

// oneLine makes one short line of words from outside, without signs that nobody sees and without the marks that stand around it.
func oneLine(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '“' || r == '”':
			return '"'
		case unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector):
			return ' '
		}
		return r
	}, text)
	return strings.TrimRight(cutTo(strings.Join(strings.Fields(text), " "), 300), ". ")
}

func (s service) without(text string) string {
	var more []string
	if g, is := s.client.Transport.(*guest); is { // the key of a sign-in is another one after each renewal
		more = g.keys()
	}
	return without(s.account(), text, more...)
}

// without is a text without an account, in whatever form a program writes one. more are others that the service has seen.
func without(account, text string, more ...string) string {
	if account == "" {
		return text
	}
	var out strings.Builder
	all := [][]byte{[]byte(account)}
	for _, one := range more {
		if one != account {
			all = append(all, []byte(one))
		}
	}
	w, err := steps.Covers(&out, 2*mostAnswer, all...)
	if err != nil { // it is too short, see toolsAt
		return ""
	}
	_, _ = io.WriteString(w, text)
	_ = w.Close()
	return out.String()
}

// holds says whether the account stands in there.
func (s service) holds(content string) bool {
	return strings.Count(s.without(content), steps.Covered) > strings.Count(content, steps.Covered)
}

// endings are those of the usual kinds of file. The list of the computer is another one on each.
var endings = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp", "image/svg+xml": ".svg", "audio/wav": ".wav", "audio/mpeg": ".mp3",
	"application/pdf": ".pdf", "application/json": ".json", "text/plain": ".txt", "text/markdown": ".md", "text/html": ".html", "text/csv": ".csv"}

// fileName is how a file from there is called here: the end of its address, or the name of the tool and a number.
func fileName(from, kind string, n int) string {
	kind, _, _ = strings.Cut(kind, ";")
	if u, err := url.Parse(from); err == nil && u.Path != "" {
		from = u.Path
	}
	name := strings.Trim(strings.Map(func(r rune) rune {
		if r == '.' || r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '-'
	}, path.Base(from)), ".-")
	if name = cutTo(cmp.Or(name, "file"), 80); path.Ext(name) == "" {
		name += fmt.Sprintf("-%d%s", n, cmp.Or(endings[strings.ToLower(strings.TrimSpace(kind))], ".bin"))
	}
	return name
}

func cutTo(text string, most int) string {
	if utf8.RuneCountInString(text) <= most {
		return text
	}
	return string([]rune(text)[:most]) + "…"
}
