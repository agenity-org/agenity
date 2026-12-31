package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
)

// claudeAtWork is a lead on Claude Code with the file of its conversation, and Ada and Grace who write to it.
type claudeAtWork struct {
	*workHouse
	claudeFile
	written int
}

func newClaudeAtWork(t *testing.T) *claudeAtWork {
	h := &claudeAtWork{workHouse: newWorkHouse(t)}
	h.t = t
	h.before = func() { // of each Agenity that comes
		h.r.KnowPeople(bothPeople)
		h.r.TalkOverACP(Spoken{Log: h.store.Conversations(), Again: h.d.Again})
	}
	h.before()
	return h
}

// writes is a message in the chat of the lead. When the agent reads it, that stands in the file.
func (h *claudeAtWork) writes(person, text string) string {
	h.t.Helper()
	task, err := h.d.Deliver(h.t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", Person: person, ContextID: "lead", Parts: []a2a.Part{{Kind: "text", Text: text}}})
	ok(h.t, err)
	return task.ID
}

func (h *claudeAtWork) reads(id, person string) {
	h.does("reads: " + id)
	h.puts()
	h.r.HeardPerson(h.as("lead"))
	h.r.AnswersTo(h.as("lead"), id, person)
	h.r.HasRead(h.as("lead"), id)
}

// puts writes down what the file has more now.
func (h *claudeAtWork) puts(lines ...string) {
	h.t.Helper()
	for _, l := range lines {
		h.does(l)
	}
	info := infoOf(h.r, "lead")
	f, err := os.OpenFile(filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], info.ClaudeUUID+".jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	ok(h.t, err)
	defer f.Close()
	_, err = f.WriteString(h.file.String()[h.written:])
	ok(h.t, err)
	h.written = h.file.Len()
}

// stops is what the tool server does when the hook comes.
func (h *claudeAtWork) stops(words, beside string) {
	h.r.Says(h.as("lead"), h.r.ClaudeEnds(h.as("lead"), words, beside))
}

// lead is what the table says about it now.
func (h *claudeAtWork) lead() (is wish, reads *claudeReads) {
	id := h.as("lead").ID
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	return h.r.desired[id].wish, h.r.desired[id].reads
}

func (h *claudeAtWork) chat() (all []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range h.kept {
		all = append(all, m.Body)
	}
	return all
}

func (h *claudeAtWork) has(want ...string) {
	h.t.Helper()
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end) && !slices.Equal(h.chat(), want); time.Sleep(10 * time.Millisecond) {
	}
	time.Sleep(50 * time.Millisecond)
	if got := h.chat(); !slices.Equal(got, want) {
		h.t.Errorf("RED: the chat has %q, want %q", got, want)
	}
}

// An answer behind which the agent works on is in the chat at once, and once. The last words of the turn come as before.
func TestAnAnswerOfClaudeCodeDoesNotWaitForTheEndOfTheTurn(t *testing.T) {
	h := newClaudeAtWork(t)
	h.reads(h.writes("", "Is it done?"), "")
	h.puts("says m1: Let me look.", `called m1: Bash {}`, "ran", "says m2: It is done. I look at the phone now.", `called m2: Bash {}`)
	h.has("It is done. I look at the phone now.")
	h.puts("ran", "says m3: The phone is done too.")
	h.stops("The phone is done too.", "[]")
	h.stops("The phone is done too.", "[]") // the hook comes twice
	h.has("It is done. I look at the phone now.", "The phone is done too.")
	if w, _ := h.lead(); w.Owes {
		t.Error("somebody still waits")
	}
	for i, line := range []string{"u6", "u9"} { // the same words have the same ID, however often they are found
		if got, want := h.kept[i].ID, inTheChat(h.as("lead").ID, line); got != want {
			t.Errorf("RED: answer %d has the ID %s, want %s", i, got, want)
		}
	}
}

// When nobody can read the file, or it is another one by now, the last words come as they did before.
func TestWithoutAConversationTheLastWordsCome(t *testing.T) {
	h := newClaudeAtWork(t)
	h.reads(h.writes("", "Is it done?"), "")
	h.puts("says m1: Something else.")
	began := time.Now()
	h.stops("It is done.", "")
	if took := time.Since(began); took > 5*theFileFollows {
		t.Errorf("RED: the agent waits %v", took)
	}
	h.has("It is done.")
	h.puts("ended") // the words of the file were none that anybody has brought: they are at their end with this
	h.reads(h.writes("", "And now?"), "")
	info := infoOf(h.r, "lead")
	ok(t, os.Remove(filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], info.ClaudeUUID+".jsonl")))
	h.stops("Now too.", "")
	h.has("It is done.", "Now too.")
}

// What a helper brings is for whoever it began for, and while it works the turn goes on.
func TestWhatAHelperOfClaudeCodeBrings(t *testing.T) {
	h := newClaudeAtWork(t)
	lead := h.as("lead")
	h.r.TurnBegins(lead)
	h.reads(h.writes("p-1", "How many are there?"), "p-1")
	h.puts(`called m1: Agent {"prompt":"count"}`, "ran", "says m2: I have counted 42, and a helper counts the rest.")
	h.stops("I have counted 42, and a helper counts the rest.", `[{"id":"a1","type":"subagent","status":"running"},{"id":"b1","type":"shell","status":"running"}]`)
	h.has("I have counted 42, and a helper counts the rest.")
	if on, _ := h.r.WorksForTest("lead"); !on {
		t.Error("RED: its step is over, and its helper still works")
	}
	h.puts("ended", "hears: <task-notification>\n<tool-use-id>call-m1</tool-use-id>", "says m3: All together 50.")
	h.stops("All together 50.", `[{"id":"b1","type":"shell","status":"running"}]`)
	h.has("I have counted 42, and a helper counts the rest.", "All together 50.")
	if on, _ := h.r.WorksForTest("lead"); on {
		t.Error("RED: only a shell still runs, and its step is not over")
	}
}

// Agenity is killed after the agent has said something and before it stood in the chat. The next one finds it, and says nothing twice.
func TestAnAnswerFromBeforeAKillIsNotLost(t *testing.T) {
	h := newClaudeAtWork(t)
	first := h.writes("", "What is it?")
	h.reads(first, "")
	h.puts("says m1: It is 41.")
	h.stops("It is 41.", "[]")
	h.has("It is 41.")
	h.reads(h.writes("", "And now?"), "")
	_, reads := h.lead()
	reads.mu.Lock() // it does not come to look any more
	h.claudeFile.at = time.Now()
	h.puts("says m2: It is 42. I go on.", `called m2: Bash {}`)
	h.again("killed")
	reads.mu.Unlock()
	h.listens("lead")
	until(t, "it goes on", func() bool { return infoOf(h.r, "lead") != nil && infoOf(h.r, "lead").ClaudeUUID != "" })
	h.has("It is 41.", "It is 42. I go on.")
}

// Who starts it anew loses nobody's message: the new conversation gets what the old one had not read, and whoever waits for an answer to
// what it had read hears that there will be none.
func TestAClaudeCodeThatBeginsAnewLosesNoMessage(t *testing.T) {
	for _, stopped := range []bool{false, true} {
		h := newClaudeAtWork(t)
		h.reads(h.writes("", "Make it blue"), "")
		h.puts("says m1: Let me look.", `called m1: Bash {}`)
		waits := h.writes("p-1", "What is the port?")
		if stopped {
			ok(t, h.r.StopNow(Doer{Actor: "ann"}, "lead", true))
		}
		_, err := h.r.StartNow(Doer{Actor: "ann"}, "lead", false, true)
		ok(t, err)
		h.has("[passed] For Ada: I have not answered your message \"Make it blue\". I was started anew while I worked on it, and I do not know it any more. Send it again if you still want it.")
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if s, _ := h.r.Get("lead"); s != nil && strings.Contains(string(s.RingSnapshot()), waits) {
				break
			}
			if time.Now().After(end) {
				t.Errorf("RED: stopped before that %v, and the new one does not get the message that waits", stopped)
				break
			}
		}
	}
}

// A conversation of 100 MB costs as much as a small one: only its end is read, and then what is new.
func TestALongConversationIsReadFromItsEnd(t *testing.T) {
	h := newClaudeAtWork(t)
	h.does("hears: " + strings.Repeat("long ", 200))
	one := h.file.String()
	h.file.Reset()
	h.file.WriteString(strings.Repeat(one, 100<<20/len(one)))
	h.puts()
	h.reads(h.writes("", "Is it done?"), "")
	h.puts("says m1: It is done.")
	r, began := h.r, time.Now()
	h.stops("It is done.", "")
	first := time.Since(began)
	h.reads(h.writes("", "Really?"), "")
	h.puts("says m2: Really.")
	began = time.Now()
	h.stops("Really.", "")
	t.Logf("the first look at %d MB took %v, the next one %v", h.file.Len()>>20, first, time.Since(began))
	h.has("It is done.", "Really.")
	path := r.talkOf(infoOf(r, "lead"))
	if part, err := r.partHere(path, 0); err != nil || len(part.bytes) > mostOfUse {
		t.Errorf("RED: %d bytes are read, %v", len(part.bytes), err)
	}
	_, reads := h.lead()
	reads.mu.Lock()
	defer reads.mu.Unlock()
	if reads.at < 100<<20 {
		t.Errorf("RED: it stands at %d", reads.at)
	}
}

// Nobody looks for ever: not once the answer is there, not when somebody has pressed Esc, and not when a turn ends without a word.
func TestTheConversationIsReadOnlyWhileAnAnswerCanCome(t *testing.T) {
	h := newClaudeAtWork(t)
	for what, ends := range map[string]func(){
		"the answer is there":              func() { h.puts("says m1: It is done. I go on.", `called m1: Bash {}`) },
		"somebody has pressed Esc":         func() { h.puts("says m1: Let me look.", `called m1: Bash {}`, "esc") },
		"the turn has ended without words": func() { h.stops("", "[]") },
	} {
		h.reads(h.writes("", "Is it done?"), "")
		follows := func() bool {
			_, reads := h.lead()
			h.r.mu.Lock()
			defer h.r.mu.Unlock()
			return reads.follows
		}
		if !follows() {
			t.Errorf("RED: %s: nobody looked before that", what)
		}
		ends()
		for end := time.Now().Add(5 * time.Second); follows(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Errorf("RED: %s, and somebody still looks", what)
				break
			}
		}
	}
}
