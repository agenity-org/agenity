package paddleocr_test

import (
	"os"
	"path/filepath"
	"testing"

	_ "github.com/agenity-org/agenity/connectors" // the tool that draws the pages
	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pdf"
)

// The true models on true pages. It takes the files, so it runs where a release is made, and nowhere else.
func TestTheModelsRead(t *testing.T) {
	dir := os.Getenv("AGENITY_SCAN_FILES")
	if dir == "" {
		t.Skip("AGENITY_SCAN_FILES names no folder")
	}
	draws := pdf.Built.IDs()
	if len(draws) == 0 {
		t.Skip("no tool of the image draws the pages")
	}
	pages, _ := pdf.Built.Of(draws[0])
	tool, _ := ocr.Built.Of("paddleocr")
	all, closing, err := tool.Open(t.Context(), dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer closing()
	for name, most := range map[string]float64{"supply": 0.01, "exam-haus": 0.01, "exam-uyelik": 0.03, "lease-ar": 0.05} {
		content, err := os.ReadFile(filepath.Join("..", "..", "internal", "memory", "testdata", "pdf", name+".pdf"))
		if err != nil {
			t.Fatal(err)
		}
		words := map[string]int{}
		if _, _, err := pages.Read(t.Context(), content, func(p pdf.Page) {
			for _, w := range p.Words {
				if p.Nr == 1 {
					words[w.Text]++
				}
			}
		}); err != nil {
			t.Fatal(err)
		}
		picture, width, height, err := pages.Draw(t.Context(), content, 1)
		if err != nil {
			t.Fatal(err)
		}
		is, err := all[0].Read(t.Context(), picture, width, height)
		if err != nil {
			t.Fatal(err)
		}
		// Letters that are too many or too few, whatever their order.
		count := map[rune]int{}
		of := 0
		for w, n := range words {
			for _, r := range w {
				count[r] += n
				of += n
			}
		}
		for _, w := range is.Words {
			for _, r := range w.Text {
				count[r]--
			}
		}
		wrong := 0
		for _, n := range count {
			wrong += max(n, -n)
		}
		if part := float64(wrong) / 2 / float64(of); part > most || of < 100 {
			t.Errorf("%s: %.2f %% of %d letters are wrong: %v", name, 100*part, of, is.Words)
		}
	}
}
