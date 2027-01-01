package artifacts

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

var page = []byte("<!doctype html><html><head><title>Costs of a year</title></head><body><h1>Costs of a year</h1><p>" +
	strings.Repeat("What we paid in each month, and for what. ", 6) + "</p></body></html>")

// Each of these is of a kind that real repositories have, see docs/adr/0068.
func TestTheNetTakesWhatIsMadeForAPerson(t *testing.T) {
	for file, want := range map[string]bool{
		"costs.html": true, "docs/costs.html": true, "wireframes/login.html": true, "guide.pdf": true, "Offer.docx": true, "prices.csv": true,
		"reports/costs.md": true, "artifacts/map.svg": true, "outputs/chart.png": true, "plan-of-the-year.xlsx": true, "docs/network.drawio": true,

		"src/index.html": false, "public/costs.html": false, "internal/memory/testdata/news.html": false, "web/tests/demo/index.html": false, "dist/index.html": false,
		"tests/reports/index.html": false, "playwright-report/index.html": false, "coverage/index.html": false, "chart/files/error.html": false, "node_modules/pino/index.html": false,
		"templates/invoice.html": false, ".cache/page.html": false, "costs-test.html": false, "probe.html": false, "README.md": false, "docs/costs.md": false, "reports/README.md": false,
		"logo.svg": false, "docs/screen.png": false, "outputs/screenshot-2.png": false, "outputs/1440x900.png": false, "reports/diff.png": false, "main.go": false, "notes.txt": false, "404.html": false,
	} {
		if got := ByName([]NewFile{{Path: file}}); (len(got) == 1) != want {
			t.Errorf("%s: %v, want %v", file, got, want)
		}
	}
	// What is in a commit is a part of the project, unless it can be nothing else than something to read.
	for file, want := range map[string]bool{"prices.csv": false, "reports/costs.md": false, "outputs/chart.png": false, "docs/costs.html": true, "reports/prices.csv": true} {
		if got := ByName([]NewFile{{Path: file, Committed: true}}); (len(got) == 1) != want {
			t.Errorf("%s in a commit: %v, want %v", file, got, want)
		}
	}
}

func TestTheNetTakesOneOfWhatBelongsTogetherAndNothingOfAProgram(t *testing.T) {
	all := []NewFile{{Path: "wireframes/index.html"}, {Path: "costs.html"}}
	for i := range 20 {
		all = append(all, NewFile{Path: fmt.Sprintf("wireframes/page-%c.html", 'a'+i)})
	}
	if got := ByName(all); !reflect.DeepEqual(got, []string{"wireframes/index.html", "costs.html"}) {
		t.Errorf("a folder with its first page: %v", got)
	}
	all = nil
	for i := range 20 {
		all = append(all, NewFile{Path: fmt.Sprintf("docs/of-%c.html", 'a'+i)})
	}
	if got := ByName(all); got != nil {
		t.Errorf("twenty pages of a program: %v", got)
	}
}

func TestTheNetLooksIntoWhatItTakes(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	with := func(what string) string { return strings.Replace(string(page), "<head>", "<head>"+what, 1) }
	for name, c := range map[string]struct {
		file, content string
		want          bool
	}{
		"a page":                       {"costs.html", string(page), true},
		"a page that draws itself":     {"costs.html", "<!doctype html><html><body><script>" + strings.Repeat("draw(1);", 700) + "</script></body></html>", true},
		"marks inside of a script":     {"costs.html", with("<script>const a = {{}}</script>"), true},
		"part of a page":               {"costs.html", "<h1>Costs</h1>" + strings.Repeat("words ", 50), false},
		"a template":                   {"costs.html", string(page) + "{{ .Total }}", false},
		"the entry of a program":       {"costs.html", with(`<script type="module" src="/main.js"></script>`), false},
		"a script of its own project":  {"costs.html", with(`<script src="app.js"></script>`), false},
		"a page out of the web":        {"costs.html", with(`<link rel="canonical" href="https://example.com/">`), false},
		"a report of a program":        {"costs.html", with(`<meta name="generator" content="x">`), false},
		"hardly a word":                {"costs.html", "<!doctype html><html><body>hello</body></html>", false},
		"a PDF of now":                 {"guide.pdf", "%PDF-1.4 /CreationDate (D:20261231110000Z)", true},
		"a PDF of somebody":            {"guide.pdf", "%PDF-1.4 /CreationDate (D:20260316)", false},
		"a PDF that does not say":      {"guide.pdf", "%PDF-1.4", false},
		"the same between the results": {"reports/guide.pdf", "%PDF-1.4", true},
		"a page called PDF":            {"guide.pdf", string(page), false},
		"a table":                      {"prices.csv", "Month,Price\nMay,4\n", true},
		"numbers of a program":         {"prices.csv", "1,2\n3,4\n", false},
		"a register":                   {"prices.csv", "# what counts,\na,b\n", false},
		"a drawing":                    {"artifacts/map.svg", "<svg><text>Here</text></svg>", true},
		"a sign":                       {"artifacts/map.svg", "<svg><path/></svg>", false},
	} {
		if got := ByContent(c.file, []byte(c.content), now); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestAPageBringsWhatItNeeds(t *testing.T) {
	got := Beside("wireframes/index.html", []byte(`<html><script src="draw.js">a.src = "no.png"</script><link href="style.css"><a href="login.html#top">x</a><img src='pic/a b.png'>
		<img src="/etc/passwd"><img src="../secret.png"><img src="https://example.com/a.png"><img src="data:image/png;base64,x"><a href="#here">x</a><img src="pic/a%20b.png"></html>`))
	if want := []string{"wireframes/draw.js", "wireframes/style.css", "wireframes/pic/a b.png", "wireframes/login.html"}; !reflect.DeepEqual(got, want) {
		t.Errorf("%q\nwant %q", got, want)
	}
}
