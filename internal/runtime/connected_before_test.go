package runtime

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/speech"
)

// What an installation had connected when its providers still stood in the program goes on without a new sign-in: the same
// choice, the same address with the same account, and the same name for a program that was ordered before. An installation
// that brings a voice of such a provider keeps it too. The data are as an Agenity of 31 December 2026 wrote them.
func TestWhatWasConnectedBeforeGoesOn(t *testing.T) {
	r, _ := voiceEngine(t, "podman")
	_ = connectors.Here.ComesWith(nil)
	if _, is := connectors.Here.Get("iogrid"); !is {
		t.Skip("the folder iogrid, for which the accounts of then are, is not here")
	}
	r.SetVault(&fakeVault{creds: map[string]fakeCred{
		"k1": {meta: VaultCredMeta{ID: "k1", Provider: "iogrid-api", Label: "ioGrid"}, value: "for-the-voice"},
		"k2": {meta: VaultCredMeta{ID: "k2", Provider: "iogrid-programs", Label: "ioGrid"}, value: "for-programs"},
	}})
	const before = "testdata/before-0077/"
	write(t, r.voiceFile(), mustRead(t, before+"voice.json"))
	write(t, filepath.Join(r.stateDir, "programs", "rented-as"), mustRead(t, before+"rented-as"))
	write(t, filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "ours.yaml"), mustRead(t, before+"ours.yaml"))
	register.Changed()
	r.loadVoice()

	c := r.voice.chosen
	if c == nil {
		t.Fatal("nobody has chosen a voice")
	}
	for _, half := range []struct {
		VoicePick
		half string
	}{{c.Listen, speech.Listens}, {VoicePick{"ours", "iogrid"}, speech.Speaks}} {
		_, at, ok := half.found(half.half)
		if !ok || at.Address != "https://build.iogrid.org/v1/ai" || at.Connect != "https://build.iogrid.org/v1/device" || at.Scope != "ai" || r.voiceKey(at) != "for-the-voice" {
			t.Errorf("%+v is now at %+v", half, at)
		}
	}
	_, at, ok := c.Speak.found(speech.Speaks)
	if !ok || at.Speaks == nil {
		t.Fatalf("the rented voice is %+v", at)
	}
	if o := at.Rented(*at.Speaks); o.At != "iogrid" || o.From != "https://build.iogrid.org" || r.KeyOf(o.Account, connectors.At(o.From)) != "for-programs" {
		t.Errorf("its program is ordered at %s, %s with %s", o.At, o.From, o.Account)
	}
	if name := rentedName(t, r, "voice-card-speaks"); name != "agenity-voice-card-speaks-k3j5m7q2" {
		t.Errorf("its program is called %s", name)
	}
}

func rentedName(t *testing.T, r *Runtime, program string) string {
	t.Helper()
	name, err := rented{r}.name(program)
	if err != nil {
		t.Fatal(err)
	}
	return name
}
