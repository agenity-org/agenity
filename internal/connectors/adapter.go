package connectors

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/steps"
)

// An adapter is a program that is started for one call and ends with it, as RFC 3875 (CGI) says it: the call is in its
// variables and on its standard input, and the answer on its standard output. So it keeps nothing between two calls, can be
// written in any language, and whoever calls it is an HTTP client like any other.

// Call is one call of an adapter.
type Call struct {
	Connector string // its id
	Sum       string // of its folder
	Files     Files  // what it works with, see Item.program
	Program   string // the adapter in it
	// Env are its variables. The account is among them, so nobody prints them.
	Env  map[string]string
	Body []byte
	// Reaches are the hosts that it may reach.
	Reaches []string
	// Abroad are those of them that are never in the network here, see Item.Abroad.
	Abroad []string
	Limit  time.Duration // for the call itself, without the time for its container
}

// Done is what came of it.
type Done struct {
	Out     []byte
	Says    string   // the end of what it wrote to its standard error
	Code    int      // with which it ended
	Refused []string // the hosts that it wanted to reach and that its file does not name
	Inside  []string // those of Abroad that lead into the network here
	Late    bool     // it was stopped because Limit was over
}

// Runner starts an adapter for a call, in a container of its own. An error is that it could not be started.
type Runner interface {
	Run(ctx context.Context, c Call) (Done, error)
}

// Misbehaved is what an adapter did that it must not, or could not do. It is a sentence for a person, and after that the last line that
// the adapter itself has written.
type Misbehaved struct{ says, line string }

func (m *Misbehaved) Error() string { return strings.TrimSpace(m.says + " " + m.line) }

// Apart are the words of Agenity in it, and those of the adapter.
func (m *Misbehaved) Apart() (ours, theirs string) { return m.says, m.line }

// ForPerson is for whoever calls an adapter without knowing it, see internal/places.
func (m *Misbehaved) ForPerson() string { return m.Error() }

const (
	mostAnswer = 32 << 20 // some minutes of sound
	callLimit  = time.Minute
)

// Accounts names who has the accounts, and gives one only for where it is to go. They are asked for in account.go only.
func (s *Shelf) Accounts(of func(kind string, to To) string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts = of
}

// Boxes names who starts the adapters that did not come with Agenity.
func (s *Shelf) Boxes(box Runner) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.box = box
}

// way is the one to a service of a connector, through its adapter when it has one.
type way struct {
	s       *Shelf
	it      Item
	g       Gift
	address string // of the service, as the file or the person names it
	to      To     // where its account goes
	account string // that it had at its beginning
	follows bool   // it takes the account that the connector has at each call, not that of its beginning
}

// has is the account for a call.
func (w *way) has() string {
	if w.follows {
		return w.s.accountFor(w.it, w.g, w.to)
	}
	return w.account
}

// hasFor is the account for a call of Agenity itself to another address of this service, "" when it is not for that.
func (w *way) hasFor(address string) string {
	if w.follows {
		return w.s.accountFor(w.it, w.g, w.to.and(address))
	}
	if !slices.Contains(w.to.origins(), OriginOf(address)) {
		return ""
	}
	return w.account
}

// way opens it. address is another one than that of the file, "" for that: an installation can name one for a connector
// that it brings itself or that came with Agenity.
func (s *Shelf) way(it Item, g Gift, address string) (*way, error) {
	if address == "" {
		at, err := fill(g.Address, it.Values)
		if err != nil {
			return nil, err
		}
		address = at
	} else if at, _ := fill(g.Address, it.Values); (it.Origin == Own || inBraces.MatchString(g.Address)) && HostOf(address) != HostOf(at) && !it.reaches(HostOf(address), it.Values) {
		return nil, &Misbehaved{says: fmt.Sprintf("The file of the connector %s does not name %s, so Agenity does not go there with its account.", it.Name, HostOf(address))}
	}
	w := &way{s: s, it: it, g: g, address: address, to: At(address)}
	if g.By == ByAdapter {
		w.to = it.goal(address)
	}
	w.account = s.accountFor(it, g, w.to)
	return w, nil
}

// Through makes a transport that knows the addresses of adapters, and sends any other call on. So a client of an open
// form needs to know nothing of adapters.
func (s *Shelf) Through(other http.RoundTripper) http.RoundTripper {
	if other == nil {
		other = http.DefaultTransport
	}
	return through{s, other}
}

type through struct {
	s     *Shelf
	other http.RoundTripper
}

func (t through) RoundTrip(req *http.Request) (*http.Response, error) {
	id, is := strings.CutSuffix(req.URL.Host, adapterHost)
	if !is {
		return t.other.RoundTrip(req)
	}
	parts := strings.SplitN(req.URL.Path+"//", "/", 4) // "", the kind, the service, and the path
	it, ok := t.s.Get(id)
	g, is := it.gift(parts[1], parts[2])
	if !ok || !is || parts[2] == "" || !it.Is(g) {
		return nil, &Misbehaved{says: "This connector is switched off, or it is not there any more."}
	}
	w, err := t.s.way(it, g, "")
	if err != nil {
		return nil, err
	}
	return w.RoundTrip(req)
}

// RoundTrip makes a way a transport of its own, that leads to its service and nowhere else.
func (w *way) RoundTrip(req *http.Request) (*http.Response, error) {
	base, err := url.Parse(AdapterAddress(w.it.ID, w.g))
	if err != nil {
		return nil, err
	}
	rest, is := strings.CutPrefix(req.URL.Path, base.Path)
	if req.URL.Host != base.Host || !is || rest != "" && rest[0] != '/' {
		return nil, errors.New("this way leads to one service only")
	}
	return w.calls(req, rest)
}

// calls is one call of the adapter.
func (w *way) calls(req *http.Request, path string) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		defer req.Body.Close()
		b, err := io.ReadAll(io.LimitReader(req.Body, mostAnswer+1))
		if err != nil {
			return nil, err
		}
		if len(b) > mostAnswer {
			return nil, errors.New("this is too much for one call")
		}
		body = b
	}
	env := w.variables(req, path, len(body))
	done, err := w.s.runs(req.Context(), w.it, Call{
		Connector: w.it.ID, Sum: w.it.sum, Files: w.it.program(), Program: w.it.Adapter, Env: env, Body: body,
		Reaches: w.hosts(), Abroad: w.it.Abroad(), Limit: callLimit,
	})
	if err != nil {
		return nil, err
	}
	a, err := w.answer(req, done, env[accountVariable])
	var no *Misbehaved
	if errors.As(err, &no) && w.it.trial == nil && w.it.mine == nil { // whoever tries it reads it there
		w.s.troubled(w.it.ID, no.Error())
	}
	return a, err
}

// hosts are those of the file, and that of the address where the installation has named another one.
func (w *way) hosts() []string {
	all := w.it.Hosts()
	if at := HostOf(w.address); w.it.Origin != Own && at != "" && !slices.Contains(all, at) {
		all = append(all, at)
	}
	return all
}

// variables are what RFC 3875 names, and what the adapter needs to know about its service.
func (w *way) variables(req *http.Request, path string, length int) map[string]string {
	env := map[string]string{
		"GATEWAY_INTERFACE": "CGI/1.1", "SERVER_PROTOCOL": "HTTP/1.1", "SERVER_SOFTWARE": "Agenity",
		"REQUEST_METHOD": req.Method, "SERVER_NAME": w.it.ID + adapterHost, "SCRIPT_NAME": "/" + w.g.Kind + "/" + w.g.ID, "PATH_INFO": path, "QUERY_STRING": req.URL.RawQuery,
		"AGENITY_KIND": w.g.Kind, "AGENITY_SERVICE": w.g.ID, "AGENITY_ADDRESS": w.address,
	}
	if length > 0 {
		env["CONTENT_LENGTH"], env["CONTENT_TYPE"] = strconv.Itoa(length), req.Header.Get("Content-Type")
	}
	for k, v := range req.Header {
		switch k {
		case "Authorization", "Cookie", "Content-Type", "Content-Length": // the account comes from accountFor and from nowhere else
		case "Proxy": // HTTP_PROXY would be something else
		default:
			env["HTTP_"+strings.ToUpper(strings.ReplaceAll(k, "-", "_"))] = strings.Join(v, ", ")
		}
	}
	for k, v := range w.it.Values {
		env["AGENITY_FIELD_"+strings.ToUpper(k)] = v
	}
	if account := w.has(); account != "" {
		env[accountVariable] = account
	}
	return env
}

// answer reads what an adapter wrote, and names one that hangs, lies or wants more than its file says.
func (w *way) answer(req *http.Request, d Done, account string) (*http.Response, error) {
	covered := func(text string) string { // many read this
		if len(account) >= 8 {
			text = strings.ReplaceAll(text, account, "(its account)")
		}
		if steps.Fits([]byte(account)) == nil { // it can be written in another way too
			text = without(account, text)
		}
		return text
	}
	no := func(says string, of ...any) (*http.Response, error) {
		return nil, &Misbehaved{says: "The adapter of " + w.it.Name + " " + covered(fmt.Sprintf(says, of...))}
	}
	if len(d.Refused) > 0 { // also when it has an answer: what it did there nobody knows
		return no("wanted to reach %s, which its file does not name. Agenity did not let it.", strings.Join(d.Refused, " and "))
	}
	if len(d.Inside) > 0 {
		return no("wanted to reach %s, and that leads into the network here. Agenity did not let it: a person has to type such an address.", strings.Join(d.Inside, " and "))
	}
	if d.Late {
		return no("did not come to an end, so Agenity has stopped it.")
	}
	if d.Code != 0 {
		return nil, &Misbehaved{fmt.Sprintf("The adapter of %s ended with an error (%d).", w.it.Name, d.Code), lastLine(covered(d.Says))}
	}
	r := textproto.NewReader(bufio.NewReader(bytes.NewReader(d.Out)))
	header, err := r.ReadMIMEHeader()
	if err != nil || len(header) == 0 {
		return no("gives an answer that is none: it begins with the lines of a header, such as Content-Type, and an empty line.")
	}
	status := http.StatusOK
	if s := header.Get("Status"); s != "" {
		number, _, _ := strings.Cut(s, " ")
		if status, err = strconv.Atoi(number); err != nil || status < 200 || status > 599 {
			return no("gives an answer with the status %q, which is none.", cutTo(covered(s), 80))
		}
	}
	header.Del("Status")
	header.Del("Set-Cookie")
	body, err := io.ReadAll(r.R)
	if err != nil {
		return no("gives an answer that breaks off.")
	}
	return &http.Response{
		Status: fmt.Sprint(status, " ", http.StatusText(status)), StatusCode: status, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header(header), Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req,
	}, nil
}

// lastLine is the end of what a program wrote, for a person.
func lastLine(says string) string {
	says = strings.TrimSpace(says)
	says = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) {
			return ' '
		}
		return r
	}, says[strings.LastIndexByte(says, '\n')+1:])
	return cutTo(says, 300)
}

// runs starts an adapter: one that came with Agenity beside it, and that of anybody else only in a container of its own.
func (s *Shelf) runs(ctx context.Context, it Item, c Call) (Done, error) {
	s.mu.Lock()
	run := s.box
	s.mu.Unlock()
	if it.Origin == BuiltIn {
		run = process{}
	} else if run == nil {
		return Done{}, &Misbehaved{says: "The adapter of " + it.Name + " cannot be started. It runs only in a container of its own, and this Agenity starts none."}
	}
	d, err := run.Run(ctx, c)
	if err != nil && ctx.Err() == nil {
		return d, &Misbehaved{says: "The adapter of " + it.Name + " cannot be started. " + sentence(err.Error())}
	}
	return d, err
}

// sentence makes one of the words of an error.
func sentence(text string) string {
	text = strings.TrimRight(text, ". ") + "."
	if word, _, _ := strings.Cut(text, " "); word == strings.ToLower(word) { // a name such as eBay stays as it is
		text = strings.ToUpper(text[:1]) + text[1:]
	}
	return text
}

// process is a Runner without a container.
type process struct{}

func (process) Run(ctx context.Context, c Call) (Done, error) { return beside(ctx, c) }

// fromOutside are the variables of Agenity that an adapter of ours needs to reach its service as Agenity would.
var fromOutside = []string{"HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy", "SSL_CERT_FILE", "SSL_CERT_DIR"}

// beside starts an adapter that was built with this Agenity.
func beside(ctx context.Context, c Call) (Done, error) {
	program, err := built(c.Connector, c.Program)
	if err != nil {
		return Done{}, err
	}
	var env []string
	for _, k := range fromOutside {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return Start(ctx, program, env, c)
}

// Start is one call of a program without a container, with an environment of its own: env and what the call has in it, and
// nothing of Agenity.
func Start(ctx context.Context, program string, env []string, c Call) (d Done, err error) {
	limited, cancel := context.WithTimeout(ctx, c.Limit)
	defer cancel()
	cmd := exec.CommandContext(limited, program)
	cmd.Dir, cmd.Stdin, cmd.WaitDelay = filepath.Dir(program), bytes.NewReader(c.Body), time.Second
	cmd.Env = append([]string{}, env...) // nil would be that of Agenity
	for _, k := range slices.Sorted(maps.Keys(c.Env)) {
		cmd.Env = append(cmd.Env, k+"="+c.Env[k])
	}
	out, says := &most{left: mostAnswer}, &most{left: 64 << 10}
	cmd.Stdout, cmd.Stderr = out, says
	err = cmd.Run()
	d = Done{Out: out.Bytes(), Says: says.String(), Code: cmd.ProcessState.ExitCode(), Late: limited.Err() != nil && ctx.Err() == nil}
	if ctx.Err() != nil {
		return d, ctx.Err()
	}
	var ended *exec.ExitError
	if err != nil && !errors.As(err, &ended) && !d.Late {
		return d, err
	}
	return d, nil
}

// most keeps the beginning of what is written and takes the rest without keeping it.
type most struct {
	bytes.Buffer
	left int
}

func (m *most) Write(b []byte) (int, error) {
	n := min(len(b), m.left)
	m.left -= n
	m.Buffer.Write(b[:n])
	return len(b), nil
}

// built is where the adapter of a connector lies that came with this Agenity: beside the program, or where the image has
// it (scripts/adapters.sh). AGENITY_ADAPTERS_DIR names another folder.
func built(connector, adapter string) (string, error) {
	dirs := []string{os.Getenv("CHEPHERD_ADAPTERS_DIR"), "/usr/local/lib/agenity/adapters"}
	if self, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(self); err == nil {
			self = real
		}
		dirs = append(dirs, filepath.Join(filepath.Dir(self), "adapters"), filepath.Join(filepath.Dir(filepath.Dir(self)), "lib", "agenity", "adapters"))
	}
	for _, dir := range dirs {
		program := filepath.Join(cmp.Or(dir, "/nowhere"), connector, adapter)
		if info, err := os.Stat(program); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return program, nil
		}
	}
	return "", fmt.Errorf("it is not in this installation (%s/%s)", connector, adapter)
}
