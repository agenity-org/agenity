package runtime

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// What a Claude Code uses counts for the ticket that it works at, in a container of its own as beside Agenity: what it used before it went there
// once, and each line there once, however often its record is read.
func TestTheTokensOfAnAgentInItsContainer(t *testing.T) {
	m := newMovers(t)
	log := &someLog{}
	keepsHistory(t, m.r)
	m.r.KeepLog(log)
	uses := func(file, call string, in int) {
		t.Helper()
		if _, err := os.Stat(file); err != nil {
			t.Fatal(err)
		}
		addsTo(t, file, fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":%q,"model":"claude","content":[],"usage":{"input_tokens":%d,"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"output_tokens":1}}}`+"\n",
			time.Now().Add(time.Second).UTC().Format(time.RFC3339Nano), call, in))
	}
	m.works("ada", m.clones("ada"))
	one := m.one("ada")
	ok(t, m.r.GiveTicket("ada", Ticket{m.r.repoOf(&one), 7}))
	m.says("ada", "remember pear", "noted")
	uses(m.r.talkOf(infoOf(m.r, "ada")), "a", 100)

	m.signsIn(m.r, "work", "max")
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	m.says("ada", "remember plum", "noted")
	there := strings.TrimSpace(m.container("ada", `ls -t "$HOME"/.claude/projects/*/*.jsonl | head -n 1`))
	m.r.KnowsRecord(Caller{ID: m.one("ada").id, Name: "ada"}, there) // as its hook says it
	time.Sleep(1100 * time.Millisecond) // what it used before it came here is older than its program here
	uses(there, "b", 200)
	m.r.HandedIn("ada", 7, false)
	uses(there, "c", 400)
	id := m.one("ada").id
	m.r.pasts.mu.Lock()
	p := m.r.pasts.all[id]
	m.r.pasts.mu.Unlock()
	m.r.BookUse()
	p.reading.Lock()
	p.mark = readTo{} // somebody reads all of it once more
	p.reading.Unlock()
	m.r.BookUse()
	var got []string
	for _, line := range log.has() {
		if strings.Contains(line, "tokens by ada") {
			got = append(got, line)
		}
	}
	slices.Sort(got)
	if want := []string{"#7 tokens by ada on claude: build 1 100 0 1 with work", "#7 tokens by ada on claude: build 1 200 0 1 with work",
		"#7 tokens by ada on claude: rework 1 400 0 1 with work"}; !slices.Equal(got, want) {
		t.Errorf("it used %q", got)
	}
}
