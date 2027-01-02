package mcpserver

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/runtime"
)

func TestAnAgentHandsInAConnector(t *testing.T) {
	connectorstest.Brings(t)
	rt := newRuntime(t)
	base := serve(t, New(rt))
	dev := at(t, rt, base, "dev", runtime.Role(runtime.RoleMemberWorker), t.TempDir())
	folder, err := connectors.Template(connectors.Voice)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for p, b := range folder {
		files["mine/"+p] = string(b)
	}
	ok(t, dev, "propose_connector", map[string]any{"files": files}, nil)
	if all := connectors.Here.Proposals(); len(all) != 1 || all[0].Name != "Example" || all[0].By != "dev" || all[0].Sum != folder.Sum() {
		t.Errorf("%+v", all)
	}
	if _, is := connectors.Here.Get("example"); is {
		t.Error("it is connected without a person")
	}
	files["mine/connector.yaml"] = strings.Replace(files["mine/connector.yaml"], "about:", "abuot:", 1)
	fails(t, dev, "propose_connector", map[string]any{"files": files}, "abuot", "Nothing was handed in")
}
