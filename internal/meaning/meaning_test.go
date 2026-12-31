package meaning

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/pinned"
)

// small makes a model with these words. The row of a word has 100 where its number is, and nothing else.
func small(t *testing.T, words map[string]int32, whole map[string]int32) (dir string, files []pinned.File) {
	t.Helper()
	rows := len(words) + len(whole)
	table := make([]byte, rows*Size)
	for i := range rows {
		table[i*Size+i] = 100
	}
	head, _ := json.Marshal(map[string]any{"embeddings": map[string]any{"dtype": "I8", "shape": []int{rows, Size}, "data_offsets": []int{0, len(table)}}})
	content := binary.LittleEndian.AppendUint64(nil, uint64(len(head)))
	content = append(append(content, head...), table...)
	added := []map[string]any{{"id": words["[UNK]"], "content": "[UNK]", "special": true}}
	for w, id := range whole {
		added = append(added, map[string]any{"id": id, "content": w})
	}
	said, _ := json.Marshal(map[string]any{"added_tokens": added, "model": map[string]any{"unk_token": "[UNK]", "vocab": words}})
	dir = t.TempDir()
	for i, b := range [][]byte{content, said} {
		name, sum := Files[i].Name, sha256.Sum256(b)
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, pinned.File{Name: name, Size: int64(len(b)), Sum: hex.EncodeToString(sum[:])})
	}
	return dir, files
}

func TestATextIsTakenApart(t *testing.T) {
	dir, files := small(t, map[string]int32{"[UNK]": 0, "supply": 1, "##ier": 2, "suppl": 3, "i\u0307stanbul": 4, ",": 5, "müll": 6, "##er": 7, "中": 8, "ı": 9},
		map[string]int32{"合同": 10, "合同法": 11})
	m, err := open(dir, files)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	for text, want := range map[string][]int32{
		"Supplier, SUPPLY":  {3, 2, 5, 1},
		"supplyx":           nil, // what is not whole is unknown
		"İstanbul Müller":   {4, 6, 7},
		"ein\u00adsup":      nil,
		"sup\u00adply":      {1}, // a hyphen that nobody sees
		"中中":                {8, 8},
		"中合同法 supply合同中":    {8, 11, 1, 10, 8},
		"[UNK] ":            nil,
		"":                  nil,
		"合":                 nil,
		"\xff\xfe supplier": {3, 2},
	} {
		if is := m.pieces(text); !slices.Equal(is, want) {
			t.Errorf("%q: %v, and not %v", text, is, want)
		}
	}
	v, err := m.Of("supply supply, unknown")
	if err != nil || len(v) != Size {
		t.Fatalf("%v %v", v, err)
	}
	if v[1] != float32(2/math.Sqrt(5)) || v[5] != float32(1/math.Sqrt(5)) {
		t.Errorf("%v", v[:8])
	}
	if v, err := m.Of("unknown"); err != nil || v != nil {
		t.Errorf("a text without a word that it knows: %v %v", v, err)
	}
	m.pieces(strings.Repeat("ü", 100_000)) // a file without a space
}

func TestAnotherFileIsNoModel(t *testing.T) {
	dir, files := small(t, map[string]int32{"[UNK]": 0, "a": 1}, nil)
	for i, f := range files {
		at := filepath.Join(dir, f.Name)
		was, err := os.ReadFile(at)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, bytes.Replace(was, []byte{'a'}, []byte{'b'}, 1), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := open(dir, files); err == nil || !strings.Contains(err.Error(), "checksum") {
			t.Errorf("file %d: %v", i, err)
		}
		if err := os.WriteFile(at, was, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if m, err := open(dir, files); err != nil {
		t.Error(err)
	} else {
		_ = m.Close()
	}
	dir, files = small(t, map[string]int32{"[UNK]": 0, "a": 7}, nil)
	if _, err := open(dir, files); err == nil || !strings.Contains(err.Error(), "row 7") {
		t.Errorf("a word without a row: %v", err)
	}
	if _, err := Open(t.TempDir()); err == nil {
		t.Error("an empty folder")
	}
}

// The real model finds the sentence that says the same in another language, among others with the same words or the same sort.
// Its files: go run ./scripts/meaning-files FOLDER.
func TestTheModelUnderstands(t *testing.T) {
	dir := os.Getenv("AGENITY_MEANING_FILES")
	if dir == "" {
		t.Skip("AGENITY_MEANING_FILES names no folder")
	}
	began := time.Now()
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	t.Logf("opened in %v", time.Since(began))
	texts := []string{
		"The supplier must report a contamination of the grain within one day.",
		"Employees may work from home on two days of each week.",
		"Invoices are paid thirty days after the goods have arrived.",
		"The password of the database is changed every ninety days.",
		"Visitors have to wear a helmet in the hall where the machines stand.",
	}
	for _, q := range []struct {
		text string
		want int
	}{
		{"How long do we have to settle a bill?", 2},
		{"Is home office allowed?", 1},
		{"Wie schnell muss ein Lieferant melden, wenn das Getreide verunreinigt ist?", 0},
		{"Besucher tragen in der Werkhalle einen Schutzhelm.", 4},
		{"Çalışanlar haftada iki gün evden çalışabilir.", 1},
		{"Veritabanının parolası ne sıklıkla değiştirilir?", 3},
		{"متى تُدفع الفواتير بعد وصول البضائع؟", 2},
		{"访客在车间必须戴安全帽。", 4},
	} {
		of, err := m.Of(q.text)
		if err != nil {
			t.Fatal(err)
		}
		var near []float64
		for _, text := range texts {
			v, err := m.Of(text)
			if err != nil {
				t.Fatal(err)
			}
			is := 0.0
			for i := range v {
				is += float64(v[i]) * float64(of[i])
			}
			near = append(near, math.Round(is*100)/100)
		}
		if best := slices.Index(near, slices.Max(near)); best != q.want {
			t.Errorf("%q: %v, wanted %d", q.text, near, q.want)
		} else {
			t.Logf("%q: %v", q.text, near)
		}
	}
	page := strings.Repeat(strings.Join(texts, " ")+" ", 8)
	began = time.Now()
	for range 100 {
		if _, err := m.Of(page); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("a page of %d words takes %v", len(strings.Fields(page)), time.Since(began)/100)
}
