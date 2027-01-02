package runtimehttp

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Two services under one name of a connector, and nothing else.
const ofTheHill = "version: agenity.org/v1\nkind: connector\nid: hill\nname: Hill\nabout: Hears.\ngives:\n" +
	"  - {kind: events, id: hill-day, name: Day, address: \"https://hill.example.com/day\", of: [work.built]}\n" +
	"  - {kind: events, id: hill-night, name: Night, address: \"https://hill.example.com/night\"}\n"

// tellsNobody is a Telling that only notes what is asked of it.
type tellsNobody struct {
	again, gone []string
	stands      persistence.Told
}

func (n *tellsNobody) Again(_ context.Context, hearer string) error {
	n.again = append(n.again, hearer)
	return nil
}

func (n *tellsNobody) Gone(_ context.Context, hearer string) error {
	n.gone = append(n.gone, hearer)
	return nil
}

func (n *tellsNobody) Stands(context.Context, string) (persistence.Told, error) {
	return n.stands, nil
}

// The sheet of a connector says how it stands with each of its services that hear of things. Who may change this Agenity sends again what
// did not arrive, also for one that is switched off, and with the connector goes what it has yet to hear.
func TestWhatAConnectorHasHeard(t *testing.T) {
	h, _ := connecting(t)
	addsConnector(t, h, h.ada(), ofTheHill, "")
	h.keepsHistory()
	at := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	telling := &tellsNobody{stands: persistence.Told{Last: at, Waits: 3, Aside: 1, Fault: "Hill answers 503", Next: at.Add(time.Minute)}}
	h.person.Telling = telling

	var all asConnectors
	answer(t, h.person, h.grace(), "GET", "/api/v1/connectors", "", 200, &all)
	is := all.one(t, "hill").Used
	if is == nil || len(is.Hears) != 2 || is.Hears[0].Name != "Day" || is.Hears[1].Name != "Night" {
		t.Fatalf("it hears with %+v", is)
	}
	if d := is.Hears[0]; !d.Last.Equal(at) || d.Waits != 3 || d.Aside != 1 || d.Fault != "Hill answers 503" || !d.Next.Equal(at.Add(time.Minute)) {
		t.Errorf("the day stands at %+v", d)
	}

	const again = "/api/v1/connectors/hill/tell-again"
	answer(t, h.person, h.grace(), "POST", again, "{}", 403, nil)
	if len(telling.again) > 0 {
		t.Errorf("who may not has sent again to %q", telling.again)
	}
	answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/hill", `{"kind":"events","gift":"hill-night","on":false}`, 200, nil)
	answer(t, h.person, h.ada(), "POST", again, "{}", 200, nil)
	if want := []string{"hill/hill-day", "hill/hill-night"}; !slices.Equal(telling.again, want) {
		t.Errorf("it is sent again to %q, and not to %q", telling.again, want)
	}
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/nobody/tell-again", "{}", 404, nil)
	if said := strings.Join(h.recordsFor(h.ada(), ""), "\n"); !strings.Contains(said, "has sent Hill once more what it had not taken") {
		t.Errorf("the records do not say it:\n%s", said)
	}
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/connectors/hill", "", 200, nil)
	if !slices.Equal(telling.gone, telling.again) {
		t.Errorf("with the connector goes what %q have yet to hear", telling.gone)
	}
}
