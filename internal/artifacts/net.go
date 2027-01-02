package artifacts

import (
	"bytes"
	"context"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The net (docs/adr/0068, 4). After a step of an agent Agenity looks at what is new in its folder and takes what was made for a
// person and was not handed in. It is better that it misses something than that it brings what nobody wants to see: what it
// misses the agent can hand in, and what it brings by mistake somebody has to take out. So by its name alone nothing counts,
// and each rule here is measured against real repositories: the record has the numbers.

// Endings are those of all files that the net can take. The script that looks for them gets them from here.
var Endings = []string{".html", ".htm", ".pdf", ".docx", ".odt", ".rtf", ".pptx", ".odp", ".xlsx", ".ods", ".csv", ".tsv", ".drawio", ".excalidraw", ".svg", ".mmd", ".png", ".jpg", ".jpeg", ".webp", ".md"}

const (
	mostCaught = 6 // things of one step. When there are more, a program has made them
	mostBeside = MostFiles - 1
)

// NewFile is one that an agent has written in this step.
type NewFile struct {
	Path      string
	Committed bool // it is in a commit of the agent: then it counts as a part of the project
}

// parts are folders in which a file is a part of a program, is made by one, or is there for its checks.
var parts = words(`src source sources lib libs app apps internal pkg cmd core crates services service modules module packages components controllers extension extensions
	public static assets asset www templates template layouts partials includes views emails mail notices locales i18n icons icon logos logo fonts img images res resources drawable media
	test tests testing __tests__ testdata testcases fixtures fixture spec specs e2e cypress playwright-report test-results snapshots __snapshots__ coverage htmlcov evidence proof proofs stubs mocks
	dist build builds out target release releases bin obj vendor third_party node_modules bower_components site _site _build javadoc apidocs godoc generated gen
	chart charts deploy installer install packaging android ios macos windows proto tmp temp cache data dataset datasets dl download downloads snapshot backup backups logs scripts tools hack`)

// forPeople are folders into which one lays what somebody else shall see.
var forPeople = words(`artifact artifacts output outputs report reports deliverable deliverables mockup mockups wireframe wireframes prototype prototypes presentation presentations slides diagrams`)

func words(all string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(all) {
		m[w] = true
	}
	return m
}

var (
	// a page or a table to try something with, and one that is a part of its project
	noName = regexp.MustCompile(`(?i)^(readme|changelog|license|licence|notice|contributing|security|claude|agents|skill|todo|plan|notes|memory|index\.template|404|500|50x|offline|favicon.*|_.*|\..*)\.[a-z]+$|(^|[-_. ])(test|tests|testing|tmp|temp|probe|debug|try|draft\d*|sample|dummy|foo|snap|snapshot|baseline|fixture|expected|actual|diff|coverage|lcov|dump|raw|input|log)([-_. \d]|$)`)
	shot   = regexp.MustCompile(`(?i)screen-?shot|(^|[-_])(shot|screen|pic|img|image|before|after|frame|step|page)[-_]?\d*\.[a-z]+$|\d{3,4}x\d{3,4}|^\d+\.[a-z]+$`)

	inScript   = regexp.MustCompile(`(?is)<script\b.*?</script>|<style\b.*?</style>|<!--.*?-->`)
	marks      = regexp.MustCompile(`\{\{|\{%|<%|<\?php|<\?=|%[A-Z_]{4,}%|\[\[\s*\.|\bth:text=|\bv-if=|\*ngIf=|<slot\b`)
	ownScript  = regexp.MustCompile(`(?i)<script\b[^>]*\bsrc\s*=\s*["']?(?:[^"'>:]*)["'\s>]`)
	isModule   = regexp.MustCompile(`(?i)<script\b[^>]*\btype\s*=\s*["']?module\b[^>]*\bsrc\s*=|<script\b[^>]*\bsrc\s*=[^>]*\btype\s*=\s*["']?module\b`)
	ofSomebody = regexp.MustCompile(`(?i)<meta\b[^>]*\bname\s*=\s*["']?(generator|csrf-token|google-site-verification)\b|<link\b[^>]*\brel\s*=\s*["']?(canonical|alternate|manifest|amphtml|EditURI|search)\b|\bproperty\s*=\s*["']?og:(url|site_name)\b|saved from url=|__NEXT_DATA__|data-reactroot|playwright test report|allure report|googletagmanager\.com`)
	hidesAll   = regexp.MustCompile(`(?i)<meta\b[^>]*http-equiv\s*=\s*["']?refresh\b`)
	beside     = regexp.MustCompile(`(?i)\b(?:src|href)\s*=\s*(?:"([^"]+)"|'([^']+)'|([^\s"'>]+))`)
	madeOn     = regexp.MustCompile(`(?:/(?:CreationDate|ModDate)\s*\(D:|<xmp:(?:CreateDate|ModifyDate)>)(\d{4}-?\d\d-?\d\d)`)
	frontPage  = regexp.MustCompile(`(?i)^index\.html?$`)
)

// liesIn says how a path is meant: whether it lies where one lays what somebody shall see, or in a part of a program.
func liesIn(file string) (people, part bool) {
	folders := strings.Split(strings.ToLower(path.Dir(path.Clean(file))), "/")
	for _, f := range folders {
		// The last word counts: what lies in tests/reports is a report of the tests all the same.
		people, part = people || forPeople[f], part || parts[f] || strings.HasPrefix(f, ".") && f != "." && f != ".." || strings.HasSuffix(f, ".egg-info")
	}
	return people && !part, part
}

// byName says whether a file can be made for a person, as far as its name and its place say it.
func byName(f NewFile) bool {
	name := path.Base(f.Path)
	people, part := liesIn(f.Path)
	if part || noName.MatchString(name) {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".htm", ".pdf", ".docx", ".odt", ".rtf", ".pptx", ".odp", ".xlsx", ".ods", ".drawio", ".excalidraw":
		return true
	case ".csv":
		return people || !f.Committed
	case ".tsv", ".svg", ".mmd":
		return people
	case ".png", ".jpg", ".jpeg", ".webp":
		return people && !f.Committed && !shot.MatchString(name)
	case ".md":
		return people && !f.Committed
	}
	return false
}

// ByName picks out of the new files of a step what is worth a look into it. It is nothing when there is so much that a
// program has made it.
func ByName(all []NewFile) (some []string) {
	folders := map[string]int{}
	for _, f := range all {
		if byName(f) {
			some = append(some, f.Path)
			folders[path.Dir(f.Path)+path.Ext(f.Path)]++
		}
	}
	// A folder with its index is one thing, and so is what lies there beside it.
	some = slices.DeleteFunc(some, func(file string) bool {
		if !strings.HasPrefix(strings.ToLower(path.Ext(file)), ".htm") || frontPage.MatchString(path.Base(file)) || folders[path.Dir(file)+path.Ext(file)] == 1 {
			return false
		}
		return slices.ContainsFunc(some, func(o string) bool { return path.Dir(o) == path.Dir(file) && frontPage.MatchString(path.Base(o)) })
	})
	if len(some) > mostCaught {
		return nil
	}
	return some
}

// ByContent says whether a file is made for a person, as far as what is in it says it. since is when the step began.
func ByContent(file string, content []byte, since time.Time) bool {
	people, _ := liesIn(file)
	switch strings.ToLower(path.Ext(file)) {
	case ".pdf":
		// One that somebody else has made carries the day on which it was made. What does not say it is most often a download too.
		day := ""
		for _, m := range madeOn.FindAllSubmatch(content, 50) {
			day = max(day, strings.ReplaceAll(string(m[1]), "-", ""))
		}
		return bytes.HasPrefix(content, []byte("%PDF")) && (day == "" && people || day >= since.UTC().AddDate(0, 0, -1).Format("20060102"))
	case ".docx", ".odt", ".pptx", ".odp", ".xlsx", ".ods":
		return bytes.HasPrefix(content, []byte("PK"))
	case ".html", ".htm":
		return isPage(content, people)
	case ".csv", ".tsv":
		all := rows(file, content)
		return len(all) >= 2 && len(all[0]) >= 2 && !strings.HasPrefix(strings.TrimSpace(all[0][0]), "#") && !slices.ContainsFunc(all[0], func(cell string) bool { return cell == "" || cell[0] >= '0' && cell[0] <= '9' })
	case ".svg":
		return bytes.Contains(content, []byte("<text"))
	case ".md":
		return len(content) > 400
	}
	return len(content) > 0
}

func isPage(content []byte, people bool) bool {
	begins := bytes.ToLower(content[:min(len(content), 4<<10)])
	if !bytes.Contains(begins, []byte("<html")) && !bytes.Contains(begins, []byte("<!doctype html")) && !bytes.Contains(begins, []byte("<body")) {
		return false
	}
	if isModule.Match(content) || ofSomebody.Match(content) || hidesAll.Match(content) || !people && ownScript.Match(content) {
		return false
	}
	bare := inScript.ReplaceAll(content, nil)
	if marks.Match(bare) {
		return false
	}
	_, l, _ := looks(context.Background(), nil, Page, "page.html", content) // text, and nothing waits for it
	return len(l.Words) >= 80 || l.Runs && len(content) > 4<<10 || bytes.Contains(bare, []byte("<svg"))
}

// Beside are the files of its own folder that a page needs or leads to, by their paths, the pages last.
func Beside(file string, content []byte) (all []string) {
	var pages []string
	in := path.Dir(file)
	for _, m := range beside.FindAllSubmatch(inScript.ReplaceAllFunc(content, func(s []byte) []byte {
		if end := bytes.IndexByte(s, '>'); bytes.HasPrefix(bytes.ToLower(s), []byte("<script")) && end > 0 {
			return s[:end+1] // the address of a script, without its text
		}
		return nil
	}), 400) {
		to, err := url.Parse(string(slices.Concat(m[1], m[2], m[3])))
		if err != nil || to.Scheme != "" || to.Host != "" || to.Path == "" || strings.HasPrefix(to.Path, "/") {
			continue
		}
		at := path.Join(in, to.Path)
		if in != "." && !strings.HasPrefix(at, in+"/") || strings.HasPrefix(at, "../") || at == file || path.Ext(at) == "" || slices.Contains(all, at) || slices.Contains(pages, at) {
			continue
		}
		if KindOf(at) == Page {
			pages = append(pages, at)
		} else {
			all = append(all, at)
		}
	}
	all = append(all, pages...)
	return all[:min(len(all), mostBeside)]
}
