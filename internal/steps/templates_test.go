package steps

import (
	"strings"
	"testing"
)

func TestEachTemplateIsAStepOnceItIsFilledIn(t *testing.T) {
	names := map[string]bool{}
	all := Templates("https://github.example/Ada/Shop")
	for _, one := range all {
		step := one.Step
		step.Repo = shop
		for i := range step.Settings {
			if step.Settings[i].Text == "" {
				step.Settings[i].Text = map[string]string{"CLUSTER": "Cluster.example:6443", "SERVER": "server.example"}[step.Settings[i].Name]
			}
		}
		for i := range step.Keys {
			if step.Keys[i].From.Kind == "" {
				step.Keys[i].From = Source{FromVault, "k1"}
			}
		}
		is := newTable(t).accept(step)
		if strings.ContainsAny(is.Does+is.Place+strings.Join(is.Hosts, ""), "{}") || one.Key == "" || one.Title == "" {
			t.Errorf("%s: %+v", is.Name, is)
		}
		if n := strings.Count(is.Program.Text, "\n"); n > 25 || !strings.Contains(is.Program.Text, "set -euo pipefail") {
			t.Errorf("%s has %d lines: nobody reads that in a minute", is.Name, n)
		}
		for _, v := range is.Values { // else a person is asked for something that nobody uses
			if !strings.Contains(is.Program.Text, "$"+v.Name) && !(v.Kind == Commit && is.Work != nil) {
				t.Errorf("%s does not use %s", is.Name, v.Name)
			}
		}
		for _, k := range is.Keys {
			if k.Name != "KUBECONFIG" && !strings.Contains(is.Program.Text, "$"+k.Name) {
				t.Errorf("%s does not use %s", is.Name, k.Name)
			}
		}
		if is.Undoes != "" && !names[is.Undoes] {
			t.Errorf("%s undoes %s, which is not there", is.Name, is.Undoes)
		}
		names[is.Name] = true
	}
	if len(names) != len(all) || len(names) < 4 {
		t.Errorf("%d templates with the names %v", len(all), names)
	}
}
