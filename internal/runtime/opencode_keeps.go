package runtime

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/register"
)

// An agent on OpenCode keeps its conversation, also when the home of its program is a new one
// (docs/adr/0063). OpenCode has all conversations of a home in one database, with its sign-ins, so
// nobody touches that. Our plugin in it hands the conversation over, in OpenCode's own form for that,
// before each call of the model and at the end of each turn. Before the program of the next start
// begins, the carrier gives it the copy (drive.Brings).

// openCodeTalk is the copy that Agenity has. Nobody changes one: the row gets another.
type openCodeTalk struct {
	ID   string             `json:"id"`   // as OpenCode calls it. The file has its name
	Conv drive.Conversation `json:"conv"` // the same in the log. An agent that moves has a new ID, and goes on in this one
	At   string             `json:"at"`   // where a program has it too, see talkPlace
}

// file is the name of it, "" for none.
func (k *openCodeTalk) file() string {
	if k == nil {
		return ""
	}
	return k.ID + ".json.gz"
}

const (
	// TalkPath is where an agent hands its conversation over, and gets it again, at the tool server.
	TalkPath = "/talk"

	// goesOnWith names for our plugin the conversation with which a program begins, so that Agenity has it before it says something.
	goesOnWith = "AGENITY_TALK"
)

var (
	openCodeID = regexp.MustCompile(`^ses_[0-9A-Za-z]{8,64}$`)

	ErrNotItsTalk = errors.New("Agenity does not talk with you in this conversation")
	ErrTalkLater  = errors.New("Agenity is not ready for your conversation yet")
	ErrLongTalk   = errors.New("this conversation is too long to be kept")
)

func isOpenCode(program string) bool { return register.Adapter(program) == "opencode" }

func (r *Runtime) openCodeTalks() string { return filepath.Join(r.stateDir, "opencode") }

func (r *Runtime) talkFile(k *openCodeTalk) string { return filepath.Join(r.openCodeTalks(), k.file()) }

// talkPlace is where the program of an agent has its conversation: in a home of here for its folder, or in one container.
func (d *desired) talkPlace() string {
	if d.far != nil {
		return d.far.ID
	}
	return d.spec.Cwd
}

// ─── what the program hands over ─────────────────────────────────

// KeepsTalk takes the conversation of an agent from its program, packed with gzip. It is there as a whole or not at all, and only the
// one that Agenity itself has with this agent: a credential opens nothing of another one.
func (r *Runtime) KeepsTalk(by Caller, id string, from io.Reader) error {
	if !openCodeID.MatchString(id) {
		return ErrNotItsTalk
	}
	o := r.spokenBy(by.ID)
	if o == nil {
		return ErrTalkLater
	} else if r.spoken.acp.Session(o.conv) != id {
		return ErrNotItsTalk
	}
	if err := os.MkdirAll(r.openCodeTalks(), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(r.openCodeTalks(), "comes-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // it has another name when all went well
	long, err := unpacked(io.TeeReader(from, f))
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[by.ID]
	if d == nil {
		return ErrNotItsTalk
	}
	was, now := d.moves.OpenCode, &openCodeTalk{ID: id, Conv: o.conv, At: d.talkPlace()}
	if long > mostAlong { // an older copy would take the agent back to then
		d.moves.OpenCode = nil
		_ = r.saveLocked(d)
		_ = os.Remove(r.talkFile(now))
		return ErrLongTalk
	}
	if err := os.Rename(f.Name(), r.talkFile(now)); err != nil {
		return err
	}
	if was == nil || *was != *now {
		d.moves.OpenCode = now
		if err := r.saveLocked(d); err != nil { // it comes again
			d.moves.OpenCode = was
			return err
		}
	}
	return nil
}

// unpacked reads all of a packed text, and says how long it is.
func unpacked(from io.Reader) (int64, error) {
	plain, err := gzip.NewReader(from)
	if err != nil {
		return 0, err
	}
	return io.Copy(io.Discard, io.LimitReader(plain, mostAlong+1))
}

// spokenBy is the conversation of an agent on OpenCode that runs, nil when Agenity does not talk with it.
func (r *Runtime) spokenBy(agent string) *spoke {
	r.spoken.mu.Lock()
	defer r.spoken.mu.Unlock()
	for _, o := range r.spoken.on {
		if o.by.ID == agent && isOpenCode(o.program) {
			return o
		}
	}
	return nil
}

// ─── what the next program gets ──────────────────────────────────

// KeptTalk is the copy for the program of the agent that asks, nil when there is none.
func (r *Runtime) KeptTalk(by Caller) io.ReadCloser {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[by.ID]
	if d == nil || d.moves.OpenCode == nil {
		return nil
	}
	f, err := os.Open(r.talkFile(d.moves.OpenCode))
	if err != nil {
		return nil
	}
	return f
}

// hasTalk is the ID of the conversation that an agent on OpenCode can go on with, wherever it begins, "" when there is none.
func (r *Runtime) hasTalk(d *desired) string {
	r.mu.Lock()
	k, is := d.moves.OpenCode, isOpenCode(d.spec.AgentSlug)
	r.mu.Unlock()
	if !is || k == nil {
		return ""
	}
	if _, err := os.Stat(r.talkFile(k)); err != nil {
		return ""
	}
	return k.ID
}

// talkGoesOn is that conversation in the log.
func (r *Runtime) talkGoesOn(d *desired) drive.Conversation {
	if r.hasTalk(d) == "" {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if d.moves.OpenCode == nil {
		return ""
	}
	return d.moves.OpenCode.Conv
}

// bringsTalk is what the carrier does before the program of d begins in the folder cwd: it gives it the copy. What the program has already
// it does not take, so nobody has to know whether its home is a new one. Only one that comes from another place can have an older state
// of the same conversation there, and that goes first. from is where the agent reaches Agenity.
func (r *Runtime) bringsTalk(d *desired, opencode, cwd, from string) *drive.Brings {
	id := r.hasTalk(d)
	if at, err := url.Parse(from); id == "" || err != nil || at.Host == "" {
		return nil
	}
	r.mu.Lock()
	moved := d.far == nil && d.moves.OpenCode != nil && d.moves.OpenCode.At != d.talkPlace()
	r.mu.Unlock()
	alone := []string{opencode, "--standalone", "session"}
	b := &drive.Brings{From: from}
	if moved {
		b.With = append(b.With, append(slices.Clone(alone), "delete", id))
	}
	b.With = append(b.With, append(slices.Clone(alone), "import", drive.TheCopy, "--directory", cwd))
	return b
}

// knowsTalk puts the conversation with which a program begins into its environment, for our plugin.
func (r *Runtime) knowsTalk(p register.Program, conv drive.Conversation) register.Program {
	if id := r.spoken.acp.Session(conv); isOpenCode(p.ID) && openCodeID.MatchString(id) {
		if p.ACP.Env = maps.Clone(p.ACP.Env); p.ACP.Env == nil {
			p.ACP.Env = map[string]string{}
		}
		p.ACP.Env[goesOnWith] = id
	}
	return p
}

// goesOnThere notes that the program of o has its conversation where it runs now: what it says from here on is newer there than any state
// of it in another place.
func (r *Runtime) goesOnThere(o *spoke) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[o.by.ID]
	if d == nil || !isOpenCode(o.program) {
		return
	}
	if k := d.moves.OpenCode; k != nil && k.At != d.talkPlace() {
		d.moves.OpenCode = &openCodeTalk{ID: k.ID, Conv: k.Conv, At: d.talkPlace()}
		_ = r.saveLocked(d) // when that does not work, an event says so
	}
}

// lostTalk is for a program that began a new conversation, now, although it was to go on. Where the old one was to come along the agent hears
// its orders again. In its own place goes_on.go does that.
func (r *Runtime) lostTalk(o *spoke, now string) {
	if !isOpenCode(o.program) {
		return
	}
	r.mu.Lock()
	d := r.desired[o.by.ID]
	came := d != nil && (d.took.knows() && !d.took.Worked || d.far != nil && d.far.talk != "")
	r.mu.Unlock()
	if came {
		log.Printf("[agenity-acp] the program of %s did not take the conversation that came along", o.by.Name)
		r.beganEmpty(d)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if d == nil || r.desired[d.id] != d {
		return
	}
	if d.far != nil {
		d.far.talk = ""
	}
	if k := d.moves.OpenCode; k != nil && k.ID != now { // no program goes on with that any more
		d.moves.OpenCode = nil
		_ = r.saveLocked(d)
	}
}

// ─── what takes it away ──────────────────────────────────────────

// dropsTalk is for an agent that somebody deletes.
func (r *Runtime) dropsTalk(k *openCodeTalk) {
	if k != nil {
		_ = os.Remove(r.talkFile(k))
	}
}

// keepsOnlyTalks takes the copies away that no row names any more, see keepsOnly.
func (r *Runtime) keepsOnlyTalks(now time.Time, named []string) {
	all, _ := os.ReadDir(r.openCodeTalks())
	for _, e := range all {
		if is, err := e.Info(); err == nil && !slices.Contains(named, e.Name()) && now.Sub(is.ModTime()) > saveTime+10*time.Minute {
			if err := os.Remove(filepath.Join(r.openCodeTalks(), e.Name())); err != nil {
				fmt.Fprintf(os.Stderr, "[agenity-acp] a conversation that nobody needs stays on the disk: %v\n", err)
			}
		}
	}
}
