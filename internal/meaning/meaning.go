// Package meaning says what a text means as a row of numbers: two texts that say nearly the same, in other words or in another
// language, have nearly the same ones (docs/adr/0061).
//
// The model is a table with one row for each of 250,000 pieces of words, and a text is the mean of its rows. So it takes no
// graphics card and no engine: a text of a page takes less than a millisecond. It knows single words and no sentence: "the
// supplier pays the buyer" and "the buyer pays the supplier" are the same to it.
package meaning

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/pinned"
)

const (
	// Size is how many numbers a text has.
	Size = 256
	// Name is the model and its version. What another one says cannot be compared with it.
	Name = "blink-multilingual-64M-int8@6221f959"

	tableFile = "meaning-table.safetensors"
	wordsFile = "meaning-words.json"
	maker     = "https://huggingface.co/minishlab/blink-multilingual-64M-int8/resolve/6221f95907a4522e78e9e7663ec65bf86edcffa7/" // MIT
)

// Files are what the model is made of. An installation has them in its image: nothing is fetched while Agenity runs.
var Files = []pinned.File{
	{Name: tableFile, Size: 64000088, Sum: "728507cfe6788644c6186c18d883c3804468cd14fa317d938a596c12b34df88d", From: maker + "model.safetensors"},
	{Name: wordsFile, Size: 11647800, Sum: "ef35c27d219591f17dede1e0c14f4c5b9ccf5240faad4b1bb24bcbf51470b97d", From: maker + "tokenizer.json"},
}

// Model can be used by several at once.
type Model struct {
	table *os.File // read where it lies: the system keeps in the memory what is used often
	first int64    // where its first row begins
	rows  int32

	begins  map[string]int32 // pieces with which a word begins
	goesOn  map[string]int32 // and those after them
	longest int              // of both, in bytes
	whole   map[string]int32 // words of languages that write no spaces, found as they stand
	wholes  map[rune]int     // how long one is at most that begins with this letter, in letters
}

// Name is Name.
func (m *Model) Name(context.Context) (string, error) { return Name, nil }

// Of gives a row for each text, see one.
func (m *Model) Of(ctx context.Context, texts []string) (all [][]float32, err error) {
	for _, text := range texts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row, err := m.of(text)
		if err != nil {
			return nil, err
		}
		all = append(all, row)
	}
	return all, nil
}

// Open reads the model from a folder.
func Open(dir string) (*Model, error) { return open(dir, Files) }

func open(dir string, files []pinned.File) (*Model, error) {
	words, err := files[1].Open(dir)
	if err != nil {
		return nil, fmt.Errorf("the model for the meaning: %w", err)
	}
	defer words.Close()
	table, err := files[0].Open(dir)
	if err != nil {
		return nil, fmt.Errorf("the model for the meaning: %w", err)
	}
	m := &Model{table: table}
	if err := errors.Join(m.header(), m.words(words)); err != nil {
		_ = table.Close()
		return nil, fmt.Errorf("the model for the meaning: %w", err)
	}
	return m, nil
}

func (m *Model) Close() error { return m.table.Close() }

// header reads what stands before the table: its length, and which table it is.
func (m *Model) header() error {
	var long [8]byte
	if _, err := m.table.ReadAt(long[:], 0); err != nil {
		return err
	}
	n := binary.LittleEndian.Uint64(long[:])
	if n > 1<<20 {
		return errors.New("its table begins with something else")
	}
	head := make([]byte, n)
	if _, err := m.table.ReadAt(head, 8); err != nil {
		return err
	}
	var is struct {
		Embeddings struct {
			Type    string  `json:"dtype"`
			Shape   []int32 `json:"shape"`
			Offsets []int64 `json:"data_offsets"`
		} `json:"embeddings"`
	}
	if err := json.Unmarshal(head, &is); err != nil {
		return err
	}
	e := is.Embeddings
	if e.Type != "I8" || len(e.Shape) != 2 || e.Shape[1] != Size || len(e.Offsets) != 2 {
		return fmt.Errorf("its table is another one: %s %v", e.Type, e.Shape)
	}
	m.first, m.rows = 8+int64(n)+e.Offsets[0], e.Shape[0]
	return nil
}

func (m *Model) words(from io.Reader) error {
	b, err := io.ReadAll(from)
	if err != nil {
		return err
	}
	var is struct {
		Added []struct {
			ID      int32  `json:"id"`
			Content string `json:"content"`
			Special bool   `json:"special"`
		} `json:"added_tokens"`
		Model struct {
			Words   map[string]int32 `json:"vocab"`
			Unknown string           `json:"unk_token"`
		} `json:"model"`
	}
	if err := json.Unmarshal(b, &is); err != nil {
		return err
	}
	m.begins, m.goesOn, m.whole, m.wholes = map[string]int32{}, map[string]int32{}, map[string]int32{}, map[rune]int{}
	special := map[string]bool{is.Model.Unknown: true}
	for _, a := range is.Added {
		if a.Special {
			special[a.Content] = true
			continue
		}
		m.whole[a.Content] = a.ID
		r, _ := utf8.DecodeRuneInString(a.Content)
		m.wholes[r] = max(m.wholes[r], utf8.RuneCountInString(a.Content))
	}
	for word, id := range is.Model.Words {
		if id < 0 || id >= m.rows {
			return fmt.Errorf("it has a word for the row %d, and the table has %d", id, m.rows)
		}
		if special[word] {
			continue
		}
		if after, is := strings.CutPrefix(word, "##"); is && after != "" {
			m.goesOn[after] = id
			word = after
		} else {
			m.begins[word] = id
		}
		m.longest = max(m.longest, len(word))
	}
	for _, id := range m.whole {
		if id < 0 || id >= m.rows {
			return fmt.Errorf("it has a word for the row %d, and the table has %d", id, m.rows)
		}
	}
	return nil
}

// Of gives the numbers of a text, with the length 1. None when it has no word that the model knows.
func (m *Model) of(text string) ([]float32, error) {
	var sum [Size]int64
	var row [Size]byte
	pieces := m.pieces(text)
	for _, id := range pieces {
		if _, err := m.table.ReadAt(row[:], m.first+int64(id)*Size); err != nil {
			return nil, err
		}
		for i, b := range row {
			sum[i] += int64(int8(b))
		}
	}
	length := 0.0
	for _, n := range sum {
		length += float64(n) * float64(n)
	}
	if length == 0 {
		return nil, nil
	}
	length = math.Sqrt(length)
	out := make([]float32, Size)
	for i, n := range sum {
		out[i] = float32(float64(n) / length)
	}
	return out, nil
}

// pieces takes a text apart as the model was taught: first the words that are found as they stand, then what lies between
// them, in small letters and by spaces and signs, each word in the longest pieces that there are.
func (m *Model) pieces(text string) (all []int32) {
	from := 0
	for at := 0; at < len(text); {
		r, size := utf8.DecodeRuneInString(text[at:])
		if long := m.wholes[r]; long > 0 {
			ends := make([]int, 0, long)
			for i, c := range text[at:] {
				if len(ends) == long {
					break
				}
				ends = append(ends, at+i+utf8.RuneLen(c))
			}
			found := false
			for i := len(ends) - 1; i >= 0 && !found; i-- {
				if id, is := m.whole[text[at:min(ends[i], len(text))]]; is {
					all = append(m.plain(all, text[from:at]), id)
					at, found = ends[i], true
					from = at
				}
			}
			if found {
				continue
			}
		}
		at += size
	}
	return m.plain(all, text[from:])
}

const wordMost = 100 // letters. A longer one is taken for several

func (m *Model) plain(all []int32, text string) []int32 {
	word, letters := make([]byte, 0, 64), 0
	end := func() {
		if letters > 0 {
			all = m.word(all, string(word))
			word, letters = word[:0], 0
		}
	}
	for _, r := range text {
		switch {
		case r == '\t' || r == '\n' || r == '\r' || unicode.IsSpace(r):
			end()
		case r == 0 || r == utf8.RuneError || unicode.Is(unicode.C, r): // it is nothing
		case sign(r) || alone(r):
			end()
			word, letters = utf8.AppendRune(word, r), 1
			end()
		default:
			if letters == wordMost {
				end()
			}
			if r == 'İ' { // it is an i with a dot above it
				word, letters = append(word, "i\u0307"...), letters+1
			} else {
				word, letters = utf8.AppendRune(word, unicode.ToLower(r)), letters+1
			}
		}
	}
	end()
	return all
}

// word takes the longest piece again and again. One that does not come out even is unknown, and counts nothing.
func (m *Model) word(all []int32, word string) []int32 {
	begin, of := len(all), m.begins
	for word != "" {
		end := min(len(word), m.longest)
		for ; end > 0; end-- {
			if end < len(word) && !utf8.RuneStart(word[end]) {
				continue
			}
			if id, is := of[word[:end]]; is {
				all = append(all, id)
				break
			}
		}
		if end == 0 {
			return all[:begin]
		}
		word, of = word[end:], m.goesOn
	}
	return all
}

func sign(r rune) bool {
	return r > ' ' && r < 0x7f && !unicode.IsLetter(r) && !unicode.IsDigit(r) || unicode.IsPunct(r)
}

// alone are the letters of Chinese, each a word.
func alone(r rune) bool {
	return r >= 0x3400 && (r <= 0x4dbf || r >= 0x4e00 && r <= 0x9fff || r >= 0xf900 && r <= 0xfaff ||
		r >= 0x20000 && r <= 0x2a6df || r >= 0x2a700 && r <= 0x2b81f || r >= 0x2b920 && r <= 0x2ceaf || r >= 0x2f800 && r <= 0x2fa1f)
}
