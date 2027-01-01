// Command serve is the stand-in of Microsoft as a program of its own, for a test of the page that runs Agenity itself
// (web/tests/elsewhere.spec.ts), and for whoever wants to walk through it by hand:
//
//	go run ./internal/sources/microsoft/standin/serve
//	AGENITY_MICROSOFT_LOGIN=<login> AGENITY_MICROSOFT_GRAPH=<graph> AGENITY_MICROSOFT_CLIENT=<client> chepherd run
//
// It prints these three as one line of JSON. Ann and Ben are its people, and what lies there is made up.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/sources/microsoft/standin"
)

const (
	client = "11111111-2222-3333-4444-555555555555"
	ann    = "ann" // at example.com
	ben    = "ben"
)

func main() {
	var is *standin.Service
	is = standin.At(client, func(service http.Handler) *httptest.Server {
		mux := http.NewServeMux()
		mux.Handle("/", service)
		mux.HandleFunc("POST /does", func(w http.ResponseWriter, r *http.Request) { does(is, w, r) })
		return httptest.NewServer(mux)
	})
	is.Back = "http://localhost:9090/api/v1/sources/callback"
	bakery(is)
	_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"url": is.URL, "login": is.Login(), "graph": is.Graph(), "client": client})
	select {}
}

func bakery(is *standin.Service) {
	is.Drive("own", "OneDrive", ann, "")
	is.Put("own", "suppliers", "", "Suppliers/", "")
	is.Put("own", "flour", "suppliers", "Flour agreement.md", "# Agreement for flour\n\n## 4. Price\n\nThe heliotrope flour costs 41 dirhams for a sack of 25 kilograms.\n\n## 5. Notice\n\nEither side ends this agreement with a notice of ninety days.\n")
	is.Put("own", "scan", "suppliers", "Stall plan.pptx", "made up")
	is.Put("own", "older", "suppliers", "Older/", "")
	is.Put("own", "private", "", "Private/", "")
	is.Put("own", "letter", "private", "Letter.md", "# A letter\n\nThe wisteria is for nobody else.\n")
	is.Drive("ofben", "OneDrive", ben, "")
	is.Drive("legal", "Contracts", "", "/sites/legal")
	is.Put("legal", "rent", "", "Rent of the shop.md", "# Rent of the shop\n\n## 2. Term\n\nThe tuberose shop is rented until the end of May.\n")
	is.Put("legal", "boss", "", "Salaries.md", "# Salaries\n\nThe oleander list is for Ann alone.\n", ann)
	for n := range 18 {
		is.Put("legal", fmt.Sprint("order", n), "", fmt.Sprintf("Order %02d.md", n), fmt.Sprintf("# Order %d\n\nSo many trays: %d.\n", n, 3*n))
	}
}

// does changes the made-up world: {"do": "delete", "of": ["legal", "rent"]}.
func does(is *standin.Service, w http.ResponseWriter, r *http.Request) {
	var ask struct {
		Do string
		Of []string
	}
	if err := json.NewDecoder(r.Body).Decode(&ask); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch of := append(ask.Of, "", "", "", "", ""); ask.Do {
	case "back": // where the browser goes back to
		is.Back = of[0]
	case "put":
		is.Put(of[0], of[1], of[2], of[3], of[4])
	case "delete":
		is.Delete(of[0], of[1])
	case "only":
		is.Only(of[0], of[1], of[2])
	case "allow":
		is.Allow(ask.Of...)
	case "out":
		is.Out(of[0], of[1] != "back")
	case "dead":
		is.Dead(of[0] != "back")
	case "busy":
		is.Busy(time.Hour, time.Hour)
	case "entered":
		is.Entered(strings.TrimSpace(of[0]), of[1])
	default:
		http.Error(w, "nothing is called "+ask.Do, http.StatusBadRequest)
	}
}
