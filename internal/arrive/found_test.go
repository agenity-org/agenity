package arrive_test

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/arrive"
)

// Each program has rules for all projects, a conversation about this repository and one about another. A sign-in lies beside them.
func TestWhatTheProgramsOfATerminalKeep(t *testing.T) {
	home := t.TempDir()
	kettle, bank := filepath.Join(home, "work/kettle"), filepath.Join(home, "work/bank")
	put := func(at, text string) {
		at = filepath.Join(home, at)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(".claude/CLAUDE.md", "Answer short.")
	put(".claude/.credentials.json", "SIGN-IN")
	put(".claude/projects/kettle/memory/MEMORY.md", "The kettle whistles at 98 degrees.")
	put(".claude/projects/bank/memory/MEMORY.md", "OF-THE-BANK")
	for dir, folder := range map[string]string{"kettle": kettle, "bank": bank} {
		put(".claude/projects/"+dir+"/1.jsonl", `{"type":"mode"}`+"\n"+fmt.Sprintf(`{"cwd":%q}`, folder)+"\n"+
			`{"isCompactSummary":true,"message":{"content":"An older summary."}}`+"\n"+
			`{"message":{"content":"WHAT-WAS-SAID"}}`+"\n"+
			`{"isCompactSummary":true,"message":{"content":[{"type":"text","text":"Claude stopped at the lid of the `+dir+`."}]}}`+"\n")
	}
	put(".codex/AGENTS.md", "Ask before you delete.")
	put(".codex/auth.json", "SIGN-IN")
	for i, folder := range []string{kettle, bank} {
		put(fmt.Sprintf(".codex/sessions/2026/12/3%d/rollout-%d.jsonl", i, i), fmt.Sprintf(`{"type":"session_meta","payload":{"cwd":%q}}`, folder)+"\n"+
			`{"type":"response_item","payload":{"message":"WHAT-WAS-SAID"}}`+"\n"+
			fmt.Sprintf(`{"type":"compacted","payload":{"message":"Codex stopped at the handle of %s."}}`, filepath.Base(folder))+"\n")
	}
	put(".config/opencode/AGENTS.md", "No new library without a reason.")
	put(".local/share/opencode/auth.json", "SIGN-IN")
	put(".local/share/opencode/opencode.db", "")
	db, err := sql.Open("sqlite", filepath.Join(home, ".local/share/opencode/opencode.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, do := range []string{
		`CREATE TABLE session (id TEXT, directory TEXT, time_updated INTEGER)`,
		`CREATE TABLE message (id TEXT, session_id TEXT, time_created INTEGER, data TEXT)`,
		`CREATE TABLE part (id TEXT, message_id TEXT, data TEXT)`,
		fmt.Sprintf(`INSERT INTO session VALUES ('a', '%s', 1), ('b', '%s', 2)`, kettle, bank),
		`INSERT INTO message VALUES ('m1', 'a', 1, '{"role":"user"}'), ('m2', 'a', 2, '{"role":"assistant","summary":true}'), ('m3', 'b', 3, '{"summary":true}')`,
		`INSERT INTO part VALUES ('p1', 'm1', '{"type":"text","text":"WHAT-WAS-SAID"}'), ('p2', 'm2', '{"type":"text","text":"OpenCode stopped at the spout of kettle."}'), ('p3', 'm3', '{"type":"text","text":"OF-THE-BANK"}')`,
	} {
		if _, err := db.Exec(do); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	var got []string
	for _, one := range arrive.Here(home, func(folder string) bool { return folder == kettle }) {
		for _, f := range one.Files {
			if f.From != one.Program {
				t.Errorf("%s comes from %q", f.Name, f.From)
			}
			got = append(got, fmt.Sprintf("%s | %s | %v | %s", one.Program, f.Name, f.Everywhere, f.Content))
		}
	}
	want := []string{
		"Claude Code | ~/.claude/projects/kettle/memory/MEMORY.md | false | The kettle whistles at 98 degrees.",
		"Claude Code | ~/.claude/CLAUDE.md | true | Answer short.",
		"Claude Code | The last summary of Claude Code.md | false | Claude stopped at the lid of the kettle.",
		"Codex | ~/.codex/AGENTS.md | true | Ask before you delete.",
		"Codex | The last summary of Codex.md | false | Codex stopped at the handle of kettle.",
		"OpenCode | ~/.config/opencode/AGENTS.md | true | No new library without a reason.",
		"OpenCode | The last summary of OpenCode.md | false | OpenCode stopped at the spout of kettle.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("it finds\n%s\nand not\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if none := arrive.Here(home, func(string) bool { return false }); len(none) > 0 {
		t.Errorf("for a repository that lies in no folder it finds %+v", none)
	}

	// Another version of OpenCode keeps it in another way: then its rules are not found either, and nothing breaks.
	put(".local/share/opencode/opencode.db", "no database")
	if all := arrive.Here(home, func(folder string) bool { return folder == kettle }); len(all) != 2 {
		t.Errorf("with another database it finds %d programs", len(all))
	}
}

// What lies in such a folder can have been put there by somebody else. Nothing leads out of it, and nothing holds the page up.
func TestNoLinkLeadsOutOfTheFolder(t *testing.T) {
	home, away := t.TempDir(), t.TempDir()
	kettle := filepath.Join(home, "work/kettle")
	put := func(at, text string) {
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := func(to, at string) {
		at = filepath.Join(home, at)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	talk := fmt.Sprintf(`{"cwd":%q}`, kettle) + "\n" + `{"isCompactSummary":true,"message":{"content":"%s"}}` + "\n"
	put(filepath.Join(away, "id_ed25519"), "FROM-OUTSIDE")
	put(filepath.Join(away, "memory/other.md"), "FROM-OUTSIDE")
	put(filepath.Join(away, "talk.jsonl"), fmt.Sprintf(talk, "FROM-OUTSIDE"))
	project := ".claude/projects/kettle/"
	put(filepath.Join(away, "codex.jsonl"), fmt.Sprintf(`{"type":"session_meta","payload":{"cwd":%q}}`, kettle)+"\n"+`{"type":"compacted","payload":{"message":"FROM-OUTSIDE"}}`+"\n")
	put(filepath.Join(home, project+"1.jsonl"), fmt.Sprintf(talk, "Claude stopped at the lid."))
	before := time.Now().Add(-time.Hour) // the links are newer, and the newest one is asked first
	if err := os.Chtimes(filepath.Join(home, project+"1.jsonl"), before, before); err != nil {
		t.Fatal(err)
	}
	put(filepath.Join(home, project+"memory/own.md"), "The kettle whistles.")
	link(filepath.Join(away, "id_ed25519"), project+"memory/lid.md")
	link(filepath.Join(away, "talk.jsonl"), project+"2.jsonl")
	link("/dev/zero", project+"3.jsonl")
	link("/dev/zero", project+"memory/zero.md")
	link(away, ".claude/projects/away")
	link("kettle", ".claude/projects/again") // not out of the folder, and no second one either
	link(filepath.Join(away, "memory"), ".claude/rules")
	link(filepath.Join(away, "id_ed25519"), ".claude/CLAUDE.md")
	link(filepath.Join(away, "id_ed25519"), "work/kettle/CLAUDE.local.md")
	link(filepath.Join(away, "codex.jsonl"), ".codex/sessions/2026/12/31/rollout-1.jsonl")
	for _, at := range []string{project + "4.jsonl", project + "memory/pipe.md", ".codex/sessions/2026/12/31/rollout-2.jsonl"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(home, at)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(filepath.Join(home, at), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	began := time.Now()
	var got, why []string
	for _, one := range arrive.Here(home, func(folder string) bool { return folder == kettle }) {
		for _, f := range one.Files {
			if f.Why != "" {
				why = append(why, f.Name+" "+f.Why)
				continue
			}
			got = append(got, string(f.Content))
		}
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("a pipe or a device held it up for %v", took)
	}
	if want := []string{"The kettle whistles.", "Claude stopped at the lid."}; !slices.Equal(got, want) {
		t.Errorf("it reads %q", got)
	}
	want := []string{"~/.claude/projects/kettle/memory/lid.md link", "~/.claude/projects/kettle/memory/zero.md link", "~/work/kettle/CLAUDE.local.md link", "~/.claude/CLAUDE.md link"}
	if !slices.Equal(why, want) {
		t.Errorf("it says of the links %q", why)
	}
}

// Claude Code calls the folders "a.b" and "a-b" the same. What was said in the other one stays there.
func TestTwoFoldersThatShareOneName(t *testing.T) {
	home := t.TempDir()
	mine, bank := filepath.Join(home, "work/kettle.shop"), filepath.Join(home, "work/kettle-shop")
	dir := filepath.Join(home, ".claude/projects/-work-kettle-shop")
	if err := os.MkdirAll(filepath.Join(dir, "memory"), 0o700); err != nil {
		t.Fatal(err)
	}
	put := func(name, text string, at time.Time) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(dir, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	talk := func(folder, last string) string {
		return fmt.Sprintf(`{"cwd":%q}`, folder) + "\n" + fmt.Sprintf(`{"isCompactSummary":true,"message":{"content":%q}}`, last) + "\n"
	}
	put("1.jsonl", talk(mine, "It stopped at the lid."), now)
	put("2.jsonl", talk(bank, "OF-THE-BANK"), now.Add(time.Hour))
	put("memory/MEMORY.md", "OF-BOTH", now)
	look := func(folder string) (got []string) {
		for _, one := range arrive.Here(home, func(is string) bool { return is == folder }) {
			for _, f := range one.Files {
				got = append(got, string(f.Content)+f.Why)
			}
		}
		return got
	}
	if got := look(mine); !slices.Equal(got, []string{arrive.WhyOther, "It stopped at the lid."}) {
		t.Errorf("for the first it finds %q", got)
	}
	if got := look(bank); !slices.Equal(got, []string{arrive.WhyOther, "OF-THE-BANK"}) {
		t.Errorf("for the second it finds %q", got)
	}
}

func TestAWordFileIsReadByItsLines(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("word/document.xml")
	fmt.Fprint(w, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>We decided against a second spout.</w:t></w:r></w:p><w:p><w:r><w:t>password: Tulip-9-Harbour</w:t></w:r></w:p></w:body></w:document>`)
	z.Close()
	files, left := arrive.TakeIn(t.Context(), nil, []arrive.Raw{{Name: "decided.docx", Content: b.Bytes()}, {Name: "broken.docx", Content: []byte("PK no")}})
	if len(files) != 1 || !strings.Contains(files[0].Text, "We decided against a second spout.") || strings.Contains(files[0].Text, "Tulip") {
		t.Errorf("it reads %+v", files)
	}
	if len(left) != 1 || len(files[0].Out) != 1 { // the file that does not open, and the line with the password
		t.Errorf("it leaves out %+v and %+v", left, files[0].Out)
	}
}
