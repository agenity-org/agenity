package cmd

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"gopkg.in/yaml.v3"
)

// GitHub starts nothing of a workflow file that it cannot read, and says so only on its page. For
// the files that run after a tag that is too late: the version is out by then.
func TestTheWorkflowsCanBeRead(t *testing.T) {
	files, err := filepath.Glob("../.github/workflows/*.y*ml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows: %v", err)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var is struct {
			On   any `yaml:"on"`
			Jobs map[string]struct {
				Needs  any    `yaml:"needs"`
				RunsOn any    `yaml:"runs-on"`
				Uses   string `yaml:"uses"`
				Steps  []struct {
					Run  string `yaml:"run"`
					Uses string `yaml:"uses"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(text, &is); err != nil {
			t.Errorf("%s: %v", filepath.Base(file), err)
			continue
		}
		if is.On == nil || len(is.Jobs) == 0 {
			t.Errorf("%s says not when it runs, or has no jobs", filepath.Base(file))
		}
		for name, job := range is.Jobs {
			if job.Uses == "" && (job.RunsOn == nil || len(job.Steps) == 0) {
				t.Errorf("%s: the job %s has no machine or no steps", filepath.Base(file), name)
			}
			for i, step := range job.Steps {
				if (step.Run == "") == (step.Uses == "") {
					t.Errorf("%s: step %d of the job %s has to have either run or uses", filepath.Base(file), i+1, name)
				}
			}
			needs, _ := job.Needs.([]any)
			if one, ok := job.Needs.(string); ok {
				needs = []any{one}
			}
			for _, need := range needs {
				if _, there := is.Jobs[need.(string)]; !there {
					t.Errorf("%s: the job %s needs %v, which is not there", filepath.Base(file), name, need)
				}
			}
		}
	}
}

// The chart names the images of its own version. The workflow that makes them compares the two
// too, but only once the tag is there.
func TestTheChartHasTheVersionOfTheChangelog(t *testing.T) {
	log, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	chart, err := os.ReadFile("../deploy/chart/Chart.yaml")
	if err != nil {
		t.Fatal(err)
	}
	newest := regexp.MustCompile(`(?m)^## \[(\d+\.\d+\.\d+)\]`).FindSubmatch(log)
	named := regexp.MustCompile(`(?m)^appVersion: (\S+)$`).FindSubmatch(chart)
	if newest == nil || named == nil || string(newest[1]) != string(named[1]) {
		t.Errorf("the changelog says %q and the chart %q", newest, named)
	}
}
