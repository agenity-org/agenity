package catalog

import (
	"strings"
	"testing"
)

// The numbers of a template are numbers. JSON, in which an agent is saved, knows no
// infinite one.
func TestTheNumbersOfATemplate(t *testing.T) {
	for _, key := range []string{"token_budget_usd", "discipline_weight"} {
		for value, want := range map[string]float64{"2.5": 2.5, "\"3\"": 3, "7 # a day": 7, "": 0, "0": 0, "inf": -1, "-Inf": -1, "NaN": -1, "1e999": -1, "much": -1} {
			p, err := Parse("apiVersion: chepherd/v1\nkind: TeamProfile\nname: x\nmembers:\n  - name: one\n    stat_sheet:\n      " + key + ": " + value + "\n")
			if want == -1 {
				if err == nil || !strings.Contains(err.Error(), "the "+key+` of "one" is not a number`) {
					t.Errorf("%s: %s: %v", key, value, err)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s: %s: %v", key, value, err)
			} else if s := p.Members[0].StatSheet; s.TokenBudgetUSD+s.DisciplineWeight != want {
				t.Errorf("%s: %s is %+v", key, value, s)
			}
		}
	}
}

func TestLoadAllTemplates(t *testing.T) {
	templates := []string{"solo", "solo-supervised", "pair", "council", "multi-team"}
	for _, n := range templates {
		p, err := Load("../../catalog/" + n + ".yaml")
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		t.Logf("%s: topology=%s members=%d", p.Name, p.Topology, len(p.Members))
		for _, m := range p.Members {
			t.Logf("  - %s (%s, %s, model=%s)", m.Name, m.Agent, m.Role, m.StatSheet.ModelTier)
		}
	}
}
