package runtime

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// This file owns when the conversation of a Claude Code is read, and where: here, or over the line of an agent elsewhere. What stands in
// it claude_answers.go knows. It is read while somebody waits for an answer, and when a turn ends (docs/adr/0041).

// claudeReads is how far the conversation of one agent was read.
type claudeReads struct {
	mu   sync.Mutex // one reads at a time
	path string
	at   int64
	talk *claudeTalk // nil before the first look

	// The runtime's mu holds these.
	since   time.Time // somebody waits, and
	follows bool      // looks again and again
	calm    bool      // the last look says that nothing comes until the agent reads another message, or its turn ends
}

const (
	// theFileFollows is how long the end of a turn waits until its words stand in the file. Claude Code writes them up to 0.1 s later.
	theFileFollows = time.Second
	looksAtFirst   = time.Second
	looksAtLast    = 10 * time.Second
)

// aPart is what a look has found: the file from there on.
type aPart struct {
	from  int64
	bytes []byte
	ahead time.Duration // how far the clock there is ahead of ours
}

// readsOfLocked is nil for an agent whose answers do not come this way. The caller holds mu.
func (r *Runtime) readsOfLocked(d *desired) *claudeReads {
	if d == nil || !register.IsClaude(d.spec.AgentSlug) || d.spec.itself || d.spec.seat != nil {
		return nil
	}
	if d.reads == nil {
		d.reads = &claudeReads{}
	}
	return d.reads
}

// KnowsRecord notes where the conversation of an agent on another computer lies, as its program says. Of one that runs here we know it, and
// believe nobody who names another file.
func (r *Runtime) KnowsRecord(by Caller, record string) {
	r.mu.Lock()
	d := r.desired[by.ID]
	if d == nil || d.far == nil || record == "" || d.far.Record == record {
		r.mu.Unlock()
		return
	}
	d.far.Record = record
	_ = r.saveLocked(d)
	r.mu.Unlock()
	r.followsAnswers(d) // the Agenity before this one could have missed something
}

// followsAnswers looks at the conversation of an agent for as long as somebody waits for its answer.
func (r *Runtime) followsAnswers(d *desired) {
	r.mu.Lock()
	defer r.mu.Unlock()
	reads := r.readsOfLocked(d)
	if reads == nil {
		return
	}
	reads.calm, reads.since = false, time.Now()
	if reads.follows || !r.isWaitedForLocked(d) {
		return
	}
	reads.follows = true
	go func() {
		for wait, all := looksAtFirst, time.Duration(0); ; {
			time.Sleep(wait)
			all += wait
			wait = min(max(looksAtFirst, all/20), looksAtLast)
			r.mu.Lock()
			if !r.isWaitedForLocked(d) || reads.calm || d.over.After(reads.since) {
				reads.follows = false
				r.mu.Unlock()
				return
			}
			by := Caller{Name: d.spec.Name, ID: d.id}
			r.mu.Unlock()
			reads.mu.Lock()
			if err := r.looks(d, reads); err != nil && !errors.Is(err, errNoRecord) {
				log.Printf("[agenity-answers] the conversation of %s cannot be read now: %v", by.Name, err)
			}
			reads.mu.Unlock()
		}
	}()
}

// isWaitedForLocked is whether a person waits for an answer of an agent that runs. The caller holds mu.
func (r *Runtime) isWaitedForLocked(d *desired) bool {
	info := r.info[r.byName[d.spec.Name]]
	return !r.stopping && r.desired[d.id] == d && d.wish.Owes && info != nil && info.AgentID == d.id && !info.Exited
}

// looks reads what is new in the conversation, and says the answers that are in it. The caller holds reads.mu.
func (r *Runtime) looks(d *desired, reads *claudeReads) error {
	r.mu.Lock()
	info := r.info[r.byName[d.spec.Name]]
	if info == nil || info.AgentID != d.id {
		r.mu.Unlock()
		return errNoRecord
	}
	by, is, far, told, path := Caller{Name: d.spec.Name, ID: d.id}, *info, d.far, d.wish.Told, ""
	if far != nil {
		path = far.Record
	}
	r.mu.Unlock()
	if far == nil {
		path = r.talkOf(&is)
	}
	if path == "" {
		return errNoRecord
	}
	at := int64(-1)
	if path == reads.path && reads.talk != nil {
		at = reads.at
	}
	var part aPart
	var err error
	if far == nil {
		part, err = r.partHere(path, at)
	} else {
		part, err = r.partThere(far, path, at)
	}
	if err != nil {
		return err
	}
	anew := part.from != at
	if anew {
		reads.path, reads.talk = path, &claudeTalk{}
		if part.from > 0 { // its first line is not whole
			cut := bytes.IndexByte(part.bytes, '\n') + 1
			part.from, part.bytes = part.from+int64(cut), part.bytes[cut:]
		}
	}
	reads.talk.fromPerson = r.personsMessages(by.Name)
	reads.at = part.from
	var found []saidThen
	for {
		end := bytes.IndexByte(part.bytes, '\n') + 1
		if end == 0 {
			break // the rest of it comes
		}
		found = append(found, reads.talk.reads(part.bytes[:end])...)
		part.bytes, reads.at = part.bytes[end:], reads.at+int64(end)
	}
	reads.talk.ahead = part.ahead
	for _, f := range found {
		if anew && !f.at.Add(-part.ahead).After(told) {
			continue // that was before this Agenity, and the one before has said it
		}
		r.Says(by, f.Said)
	}
	if reads.talk.meant || reads.talk.over {
		r.mu.Lock()
		reads.calm = true
		r.mu.Unlock()
	}
	return nil
}

var errNoRecord = errors.New("no conversation is known")

// personsMessages is claudeTalk.fromPerson for this agent.
func (r *Runtime) personsMessages(agent string) func(id string) (is, asks bool) {
	r.mu.Lock()
	talked := r.workHooks.Talked
	r.mu.Unlock()
	var all []SentMessage
	return func(id string) (is, asks bool) {
		if all == nil && talked != nil {
			all = talked()
		}
		i := slices.IndexFunc(all, func(m SentMessage) bool { return m.ID == id && m.To == agent && IsPerson(m.From) })
		return i >= 0, i >= 0 && strings.ContainsAny(all[i].Text, "?؟？")
	}
}

// partHere reads a file of ours from there on, or its end when nobody knows where that is.
func (r *Runtime) partHere(path string, at int64) (part aPart, err error) {
	f, err := r.Open(path)
	if err != nil {
		return part, err
	}
	defer f.Close()
	is, err := f.Stat()
	if err != nil {
		return part, err
	}
	if part.from = at; at < 0 || at > is.Size() || is.Size()-at > mostOfUse {
		part.from = max(0, is.Size()-mostOfUse)
	}
	if part.from == is.Size() {
		return part, nil
	}
	if _, err = f.Seek(part.from, io.SeekStart); err == nil {
		part.bytes, err = io.ReadAll(io.LimitReader(f, mostOfUse))
	}
	return part, err
}

// readsThere does the same in a container. Its first line says from where on, and what time it is there.
const readsThere = `s=$(stat -c %s -- "$1") || exit 1
a=$2
if [ "$a" -lt 0 ] || [ "$a" -gt "$s" ] || [ $((s - a)) -gt "$3" ]; then a=$((s > $3 ? s - $3 : 0)); fi
echo "$a $(date +%s%3N)"
[ "$a" -eq "$s" ] || tail -c +$((a + 1)) -- "$1" | head -c $((s - a))`

func (r *Runtime) partThere(run *farRun, path string, at int64) (part aPart, err error) {
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second) // the end of a turn waits for it, and its hook for 20 s
	defer cancel()
	err = r.inFarPlace(ctx, run, []string{"sh", "-c", readsThere, "sh", path, strconv.FormatInt(at, 10), strconv.Itoa(mostOfUse)}, "", 6*time.Second, &out)
	if err != nil {
		return part, err
	}
	var now int64
	first, rest, _ := bytes.Cut(out.Bytes(), []byte("\n"))
	if n, err := fmt.Sscan(string(first), &part.from, &now); n != 2 {
		return part, fmt.Errorf("it answered %q: %w", shortLine(string(first), 80), err)
	}
	part.bytes, part.ahead = rest, time.Until(time.UnixMilli(now))
	return part, nil
}

// ClaudeEnds says of the last words of a turn, as the hook of Claude Code brings them, which message they are and whose questions they
// answer. What was said before them in the same turn goes to whom it is for. beside is what still works in the background.
func (r *Runtime) ClaudeEnds(by Caller, words, beside string) Said {
	last := Said{Text: words, GoesOn: helpersWork(beside)}
	r.mu.Lock()
	d := r.desired[by.ID]
	reads := r.readsOfLocked(d)
	waits, far := reads != nil && (d.wish.Owes || d.wish.Serves || d.wish.Open), d != nil && d.far != nil
	r.mu.Unlock()
	if !waits { // it works for another agent
		return last
	}
	reads.mu.Lock()
	defer reads.mu.Unlock()
	pause := 40 * time.Millisecond
	if far {
		pause *= 4
	}
	for end := time.Now().Add(theFileFollows); ; time.Sleep(pause) {
		if err := r.looks(d, reads); err != nil {
			if !errors.Is(err, errNoRecord) {
				log.Printf("[agenity-answers] the conversation of %s cannot be read at the end of its turn: %v", by.Name, err)
			}
			return last
		}
		if words == "" || reads.talk.has(words) || time.Now().After(end) {
			break
		}
	}
	if at := reads.talk.worked; !at.IsZero() {
		r.Worked(by, time.Since(at.Add(-reads.talk.ahead)))
	}
	is := reads.talk.lastWords(words)
	is.GoesOn = last.GoesOn
	return is
}

// helpersWork is whether something works in the background with which Claude Code begins a turn by itself when it is done. A shell there
// can be a server that never ends.
func helpersWork(beside string) bool {
	var all []struct{ Type string }
	_ = json.Unmarshal([]byte(beside), &all) // an old Claude Code says nothing
	return slices.ContainsFunc(all, func(one struct{ Type string }) bool { return one.Type == "subagent" || one.Type == "workflow" })
}

// looksOnce says what an agent has said until now, before its program is stopped.
func (r *Runtime) looksOnce(d *desired) {
	r.mu.Lock()
	reads := r.readsOfLocked(d)
	waits := reads != nil && d.wish.Owes
	r.mu.Unlock()
	if waits {
		reads.mu.Lock()
		_ = r.looks(d, reads) // it is stopped anyway
		reads.mu.Unlock()
	}
}

// leavesTalk is for a Claude Code whose program ends and begins a new conversation, because somebody wants that. It returns the messages that
// the old one was given and has not read. Whoever wrote what it had read and not answered hears so, for the new one does not know it. An agent
// that Agenity speaks with has the same from its log, see drive.ACP.
func (r *Runtime) leavesTalk(d *desired) (unread []string) {
	r.mu.Lock()
	reads := r.readsOfLocked(d)
	if reads == nil {
		r.mu.Unlock()
		return nil
	}
	name, was, talked := d.spec.Name, d.wish, r.workHooks.Talked
	r.mu.Unlock()
	reads.mu.Lock()
	waits := func(m SentMessage) bool { return cmp.Or(m.Talk, m.ID) == was.Of }
	if t := reads.talk; t != nil {
		waits = func(m SentMessage) bool { return !t.meant && slices.Contains(t.asks, m.ID) }
	}
	reads.path, reads.at, reads.talk = "", 0, nil
	reads.mu.Unlock()
	if was.Owes && talked != nil {
		for _, m := range talked() {
			if m.To == name && IsPerson(m.From) && waits(m) {
				r.saysNotAnswered(name, inTheChat(d.id, "anew "+m.ID), cmp.Or(m.Talk, m.ID), m.Person, m.Text, "I was started anew while I worked on it, and I do not know it any more.")
			}
		}
	}
	unread = r.Unread(name)
	r.mu.Lock()
	r.wishLocked(d, wish{Told: d.wish.Told, Tool: d.wish.Tool})
	r.mu.Unlock()
	return unread
}

// givesAgain brings messages to an agent whose program does not have them. One that it has got since it runs it does not get twice.
func (r *Runtime) givesAgain(name string, unread []string) {
	r.mu.Lock()
	if d := r.wantedLocked(name); d != nil && d.typed.session == r.byName[name] {
		unread = slices.DeleteFunc(slices.Clone(unread), func(id string) bool { return slices.Contains(d.typed.messages, id) })
	}
	r.mu.Unlock()
	for _, id := range unread {
		if r.spoken.Again == nil {
			return
		}
		if err := r.spoken.Again(id); err != nil {
			log.Printf("[agenity-answers] %s did not get %s again: %v", name, id, err)
		}
	}
}
