package mise

import "testing"

func TestSaysNothing(t *testing.T) {
	for text, want := range map[string]bool{
		`run = "true"`:                                   true,
		`run = ':'`:                                      true,
		`run = ["echo ok && true", "exit 0"]`:            true,
		`run = "echo \"all is well\""`:                   true,
		`run = "npm test"`:                               false,
		`run = ["echo now", "go test ./..."]`:            false,
		`run = "echo $(npm test)"`:                       false,
		"depends = [\"lint\", \"test\"]\nrun = \"true\"": false,
		`depends = ["lint"]`:                             false,
	} {
		if got := idle("[tasks.check]\ndescription = \"x\"\n"+text+"\n[tasks.x]\nrun = \"y\"\n", "check"); got != want {
			t.Errorf("%s: %v", text, got)
		}
	}
}

func TestWhichCommandsAFileHas(t *testing.T) {
	for text, want := range map[string]bool{
		"[tasks.check]\nrun = \"x\"\n":          true,
		"[tasks.\"check\"]\nrun = \"x\"\n":      true,
		"[tasks]\ncheck = \"x\"\n":              true,
		"[tasks]\ncheck.run = \"x\"\n":          true,
		"[tasks.\"check:fast\"]\nrun = \"x\"\n": false,
		"[tasks]\nx = \"y\"\n[env]\ncheck=1\n":  false,
		"# [tasks.check]\n":                     false,
		"":                                      false,
	} {
		if hasTask(text, "check") != want {
			t.Errorf("the check in %q is %v", text, !want)
		}
	}
}
