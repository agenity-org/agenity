package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/drive/drivetest"
)

// An agent that Agenity talks with moves into a container of its own. It is asked for its note without a key typed, and in its
// container Agenity talks with it from the first word on, although that container was ordered before its program begins there.
func TestASpokenAgentMoves(t *testing.T) {
	m := newMovers(t)
	exe, err := os.Executable()
	ok(t, err)
	was := farProgram
	farProgram = exe
	t.Cleanup(func() { farProgram = was })
	m.program("opencode", strings.Replace(strings.ReplaceAll(theProgram, "BIN", m.bin), "#!/bin/sh\n", `#!/bin/sh
[ "$1" = acp ] && { mkdir -p "$HOME/made"; exec env `+asMadeUp+`=1 `+drivetest.Dir+`="$HOME/made" `+exe+`; }
`, 1))
	m.r.TalkOverACP(Spoken{Log: m.store.Conversations()})
	m.r.SetVault(&fakeVault{creds: map[string]fakeCred{"k1": {meta: VaultCredMeta{ID: "k1", Provider: "deepseek-api", Label: "mine"}, value: "made-up"}}})
	open := func() (o *spoke) {
		t.Helper()
		m.looks("ada takes messages", func() bool {
			s, _ := m.r.Get("ada")
			if s == nil {
				return false
			}
			o = m.r.overOf(s.ID)
			return o != nil && m.r.spoken.acp.Now(o.conv).Open
		})
		return o
	}
	tells := func(o *spoke, does string) {
		t.Helper()
		id := uuid.NewString()
		over, err := m.r.tells(o.session, drive.Message{ID: id, From: "lead", Text: wholeMessage(id, "lead", "", does), Says: does})
		if ok(t, err); !over {
			t.Fatal("it is in its terminal")
		}
		until(t, "it has done that", func() bool {
			rows, err := m.store.Conversations().Read(t.Context(), string(o.conv), 0, 100000)
			ok(t, err)
			for _, e := range rows {
				if e.Kind == drive.TurnEnded && e.Turn == id {
					return true
				}
			}
			return false
		})
	}

	info, s, err := m.r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "opencode", Cwd: m.clones("ada"), RepoURL: m.git, ClaudeTokenID: "k1", ByPerson: true, StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-v4-pro"}})
	ok(t, err)
	here := open()
	tells(here, "say 2")
	m.looks("it is asked for its note", func() bool {
		return strings.Contains(string(s.RingSnapshot()), "You move into a container of your own.")
	})
	ok(t, m.r.HandOver(Caller{ID: info.AgentID, Name: "ada"}, "The second page is still red."))
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	there := open()
	if there.conv == here.conv {
		t.Error("its conversation lies in the folder that it has left, and it goes on with that")
	}
	tells(there, "say 3")
	if b, err := os.ReadFile(filepath.Join(m.bin, "heard")); err == nil {
		t.Errorf("something was typed for it: %s", b)
	}
}
