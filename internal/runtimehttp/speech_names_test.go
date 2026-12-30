package runtimehttp

import "testing"

func TestANameThatWasHeardNearlyRight(t *testing.T) {
	names := []string{"Agenity", "TalentMesh", "io-grid", "tide pool", "todo", "Nadezhda"}
	for _, c := range []struct{ said, is string }{
		{"Igenity is running properly again.", "Agenity is running properly again."},
		{"Regenity, ask the lead.", "Agenity, ask the lead."},
		{"IGNIT is running properly again.", "Agenity is running properly again."},
		{"Ignite and reignite dignity.", "Ignite and reignite dignity."},
		{"Eternity is running properly then.", "Agenity is running properly then."},
		{"Virginity, which projects do I have?", "Agenity, which projects do I have?"},
		{"Good. The Janet has stopped, tell eternity to go on.", "Good. Agenity has stopped, tell Agenity to go on."},
		{"It takes an eternity to load, for all eternity.", "It takes an eternity to load, for all eternity."},
		{"Tell Janet that the Janet we met is here.", "Tell Janet that the Janet we met is here."},
		{"Each entity is a row.", "Each entity is a row."},
		{"Tell a genity to stop.", "Tell Agenity to stop."},
		{"What does agennity do?", "What does Agenity do?"},
		{"There is an Agenity at home.", "There is an Agenity at home."},
		{"The agency has ingenuity, dignity and homogeneity.", "The agency has ingenuity, dignity and homogeneity."},
		{"Each entity is an amenity.", "Each entity is an amenity."},
		{"Der Genitiv und die Genitalien.", "Der Genitiv und die Genitalien."},
		{"How far is talent mesh?", "How far is TalentMesh?"},
		{"Talent-Mesh and IO grid.", "TalentMesh and io-grid."},
		{"I O grid waits", "io-grid waits"},
		{"Ask Tidepool or tide pool.", "Ask Tidepool or tide pool."},
		{"We need talent. Mesh comes later.", "We need talent. Mesh comes later."},
		{"There is a lot to do.", "There is a lot to do."},
		{"Ask nadezhda.", "Ask nadezhda."},
		{"Нет, всё в порядке — 15:13.", "Нет, всё в порядке — 15:13."},
		{"", ""},
	} {
		if is := named(c.said, names); is != c.is {
			t.Errorf("%q becomes %q and not %q", c.said, is, c.is)
		}
	}
	if is := named("Ask Igenity about talent mesh.", nil); is != "Ask Agenity about talent mesh." {
		t.Errorf("without names: %q", is)
	}
}

// A word that is written for "Agenity" can be the name of a project or an agent of this person.
func TestANameThatExistsStays(t *testing.T) {
	for _, c := range []struct {
		said, is string
		names    []string
	}{
		{"Tell Eternity to stop.", "Tell Eternity to stop.", []string{"Agenity", "Eternity"}},
		{"Eternity, go on. Ask eternity, please.", "Eternity, go on. Ask eternity, please.", []string{"Agenity", "ETERNITY"}},
		{"Ask the Janet to stop.", "Ask the Janet to stop.", []string{"Agenity", "janet"}},
		{"Virginity, tell eternity to stop.", "Agenity, tell eternity to stop.", []string{"Agenity", "eternity"}},
		{"Tell Eternity to stop.", "Tell Agenity to stop.", []string{"Agenity", "eternity-shop"}},
	} {
		if is := named(c.said, c.names); is != c.is {
			t.Errorf("with %q, %q becomes %q and not %q", c.names, c.said, is, c.is)
		}
	}
}
