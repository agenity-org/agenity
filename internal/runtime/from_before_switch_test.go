package runtime

import (
	"testing"
	"time"
)

// Agenity ends in the middle of the move at the switch, begins again, is switched off and on once more. No agent begins beside it while the
// switch is on, and ada knows at the end what it knew before.
func TestTheSwitchOffAndOnAgainWithAnEndInTheMiddleOfTheMove(t *testing.T) {
	m := newMovers(t)
	m.signsIn(m.r, "work", "max")
	m.lead()
	m.works("ada", m.clones("ada"))
	m.r.mu.Lock()
	for _, name := range []string{"boss", "ada"} {
		m.r.wantedLocked(name).moves.Stays = true
		if err := m.r.saveLocked(m.r.wantedLocked(name)); err != nil {
			t.Error(err)
		}
	}
	m.r.mu.Unlock()
	m.says("ada", "remember pear", "noted")
	m.r.Shutdown(5 * time.Second)

	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	for _, after := range []time.Duration{0, 100 * time.Millisecond, 400 * time.Millisecond} {
		m.starts(false)
		m.watches()
		bring(t, m.r)
		m.look()
		time.Sleep(after)
		t.Logf("ended after %s: ada is %s in %q, moves %v", after, m.one("ada").state, m.one("ada").spec.Where, m.one("ada").shift != nil)
		m.r.Shutdown(5 * time.Second)
	}
	m.starts(false)
	m.watches()
	bring(t, m.r)
	m.looks("ada runs there", m.settled("ada", "kubernetes"))
	m.says("ada", "what do you know", "ada knows [pear]")
	m.r.Shutdown(5 * time.Second)

	t.Setenv("CHEPHERD_AGENTS_APART", "0")
	m.starts(false)
	bring(t, m.r)
	m.looks("ada runs still there", m.settled("ada", "kubernetes"))
	m.r.Shutdown(5 * time.Second)

	t.Setenv("CHEPHERD_AGENTS_APART", "1")
	m.starts(false)
	m.watches()
	bring(t, m.r)
	m.looks("ada runs there again", m.settled("ada", "kubernetes"))
	m.says("ada", "what do you know", "ada knows [pear]")
}
