package connectors

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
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
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/wayout"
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

// errOff is for whoever calls a service that is switched off or taken away, also while the call goes on.
var errOff = &Misbehaved{says: "This connector is switched off, or it is not there any more."}

// Is says of errOff that it is ErrNotOn: an open way ends as one that does not open.
func (m *Misbehaved) Is(other error) bool { return m == errOff && other == ErrNotOn }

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

	repository string // of a Git service: the one that the call is about, see git.go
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
		other = byHost{s}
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
		return t.s.guest(Item{}, t.other).RoundTrip(req)
	}
	parts := strings.SplitN(req.URL.Path+"//", "/", 4) // "", the kind, the service, and the path
	it, ok := t.s.Get(id)
	g, is := it.gift(parts[1], parts[2])
	if !ok || !is || parts[2] == "" || !it.Is(g) {
		return nil, errOff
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
	done, err := w.s.runs(req.Context(), w.it, w.g, Call{
		Connector: w.it.ID, Sum: w.it.sum, Files: w.it.program(), Program: w.it.Adapter, Env: env, Body: body,
		Reaches: w.hosts(), Abroad: w.it.Abroad(), Limit: callLimit,
	})
	if err != nil {
		return nil, err
	}
	a, err := w.answer(req, done, hides(env[accountVariable], true))
	var no *Misbehaved
	if errors.As(err, &no) && w.it.trial == nil && !w.it.tried { // whoever tries it reads it there
		says := no.Error()
		if w.it.mine != nil { // everybody reads this, and the words of the adapter can name what only this person may see
			says = no.says
		}
		w.s.troubled(w.it.ID, says)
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
	if w.repository != "" {
		env["AGENITY_REPOSITORY"] = w.repository
	}
	return env
}

// answer reads what an adapter wrote, and names one that hangs, lies or wants more than its file says. hide is for an answer
// that is no good one: many read what it says.
func (w *way) answer(req *http.Request, d Done, hide func(string) string) (*http.Response, error) {
	no := func(says string, of ...any) (*http.Response, error) {
		return nil, &Misbehaved{says: fmt.Sprintf("The adapter of "+w.it.Name+" "+says, of...)}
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
		return nil, &Misbehaved{fmt.Sprintf("The adapter of %s ended with an error (%d).", w.it.Name, d.Code), lastLine(hide(d.Says))}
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
			return no("gives an answer with the status %q, which is none.", cutTo(hide(s), 80))
		}
	}
	header.Del("Status")
	header.Del("Set-Cookie")
	header.Del("Content-Length") // it is counted here
	body, err := io.ReadAll(r.R)
	if err != nil {
		return no("gives an answer that breaks off.")
	}
	if status >= 300 {
		body = []byte(hide(string(body)))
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

// runs starts an adapter: one that came with Agenity beside it, and that of anybody else only in a container of its own. Here
// alone its words come in, and none of them has its account from here on.
func (s *Shelf) runs(ctx context.Context, it Item, g Gift, c Call) (Done, error) {
	ctx, run, done, err := s.begins(ctx, it, g)
	if err != nil {
		return Done{}, err
	}
	defer done()
	if it.Origin == BuiltIn {
		run = process{}
	} else if run == nil {
		return Done{}, &Misbehaved{says: "The adapter of " + it.Name + " cannot be started. It runs only in a container of its own, and this Agenity starts none."}
	}
	d, err := run.Run(ctx, c)
	if context.Cause(ctx) == errOff {
		return Done{}, errOff
	}
	if ctx.Err() != nil {
		return Done{}, ctx.Err()
	}
	hide := hides(c.Env[accountVariable], true)
	if err != nil {
		return Done{}, &Misbehaved{says: "The adapter of " + it.Name + " cannot be started. " + sentence(hide(err.Error()))}
	}
	d.Says = hide(d.Says)
	for _, hosts := range [][]string{d.Refused, d.Inside} {
		for i := range hosts {
			hosts[i] = hide(hosts[i])
		}
	}
	if d.Code == 0 && !d.Late { // else nobody reads it
		d.Out = []byte(hides(c.Env[accountVariable], false)(string(d.Out)))
	}
	return d, nil
}

// underWay is a call of an adapter that has not come to its end.
type underWay struct {
	connector, sum string
	gift           Gift
	ends           context.CancelCauseFunc
}

// begins notes a call, so that it ends when its service is switched off, and says who starts the adapter. Nothing begins for
// one that is off already. Whoever only tries a connector is not meant.
func (s *Shelf) begins(ctx context.Context, it Item, g Gift) (context.Context, Runner, func(), error) {
	ctx, ends := context.WithCancelCause(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if it.trial != nil || it.tried {
		return ctx, s.box, func() { ends(nil) }, nil
	}
	call := &underWay{it.ID, it.sum, g, ends}
	s.load()
	if s.calls == nil {
		s.calls = map[*underWay]bool{}
	}
	s.calls[call] = true
	if s.endsCalls(); !s.calls[call] {
		return nil, nil, nil, errOff
	}
	return ctx, s.box, func() {
		ends(nil)
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.calls, call)
	}, nil
}

// endsCalls ends those under way whose service is not there any more as it was at their beginning. The caller holds mu.
func (s *Shelf) endsCalls() {
	for call := range s.calls {
		if !slices.ContainsFunc(s.items, func(it Item) bool { return it.ID == call.connector && it.sum == call.sum && it.Is(call.gift) }) {
			call.ends(errOff)
			delete(s.calls, call)
		}
	}
}

// hides takes an account out of a text: the whole of it, its secret half where it is a name and a secret, and each of them
// also in the forms in which it goes over the network. With name also that half goes, where it stands for somebody and is no
// part of a path: a good answer says whose account it is, and a refusal does not need to.
func hides(account string, name bool) func(string) string {
	if account == "" {
		return func(text string) string { return text }
	}
	const instead = "(its account)"
	who, secret, pair := strings.Cut(account, ":")
	var long, short []string
	for _, part := range []string{account, secret} {
		if len(part) < 8 { // "main" can be one
			short = append(short, part)
			continue
		}
		inJSON, _ := json.Marshal(part)
		long = append(long, part, url.QueryEscape(part), url.PathEscape(part), string(inJSON[1:len(inJSON)-1]))
		for _, as := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
			long = append(long, as.EncodeToString([]byte(part)))
			// Between something else, such as another name and the end of a line, its letters are others. What they share
			// with their neighbours stays.
			for before, from := range []int{0, 2, 3} {
				all := as.EncodeToString(append(make([]byte, before), part...))
				long = append(long, all[from:(before+len(part))*8/6])
			}
		}
	}
	slices.SortFunc(long, func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	var pairs []string
	for _, is := range slices.Compact(long) {
		pairs = append(pairs, is, instead)
	}
	whole := strings.NewReplacer(pairs...)
	if !name {
		return whole.Replace
	}
	if pair {
		short = append(short, who)
	}
	slices.SortFunc(short, func(a, b string) int { return len(b) - len(a) })
	return func(text string) string {
		text = whole.Replace(text)
		for _, word := range short {
			text = withoutWord(text, word, instead)
		}
		if steps.Fits([]byte(account)) == nil { // what is left of it in yet another form
			text = without(account, text)
		}
		return text
	}
}

// withoutWord puts something else in the place of a word that stands alone.
func withoutWord(text, word, instead string) string {
	if word == "" {
		return text
	}
	inWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_-/", r) }
	begins := func(text string) rune { // a dot can be that of a host, or the end of a sentence
		r, size := utf8.DecodeRuneInString(text)
		if r == '.' {
			r, _ = utf8.DecodeRuneInString(text[size:])
		}
		return r
	}
	var b strings.Builder
	for at := 0; ; {
		i := strings.Index(text[at:], word)
		if i < 0 {
			b.WriteString(text[at:])
			return b.String()
		}
		before, _ := utf8.DecodeLastRuneInString(text[:at+i])
		b.WriteString(text[at : at+i])
		if (inWord(before) || before == '.') && !strings.HasSuffix(text[:at+i], "//") || inWord(begins(text[at+i+len(word):])) {
			b.WriteString(word)
		} else {
			b.WriteString(instead)
		}
		at += i + len(word)
	}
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
	out, ends, err := wayout.Beside(c.Connector, c.Reaches...)
	defer ends()
	if err != nil {
		return Done{}, err
	}
	return Start(ctx, program, append(env, out...), c)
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
