package memory_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// world are made-up documents, and what follows from them: which rules a company has to do with, and which contracts name it.
type world struct {
	laws      map[string]string // by the titles of the rules, the law that each follows
	files     map[string]string
	contracts []string            // addresses
	rules     map[string]string   // title, then address
	companies map[string][]string // of a contract
	touch     map[string][]string // a company, then the titles of the rules that an inspection of it, or its protocol, names
}

// aWorld has so many documents: contracts with two or three of the suppliers, inspections of one supplier each, the protocols of
// these, the rules that they name, and letters that name suppliers and nothing else. One company, the buyer, stands in each
// contract. No text says that a rule has to do with a contract.
func aWorld(documents int) *world {
	luck := rand.New(rand.NewPCG(31, 12))
	used := map[string]bool{}
	word := func() string {
		for {
			var s strings.Builder
			for range 3 {
				s.WriteByte("bdfgklmnprtvz"[luck.IntN(13)])
				s.WriteByte("aeiou"[luck.IntN(5)])
			}
			if w := strings.ToUpper(s.String()[:1]) + s.String()[1:]; !used[w] {
				used[w] = true
				return w
			}
		}
	}
	const buyer = "Harbour Foods GmbH"
	w := &world{files: map[string]string{}, rules: map[string]string{}, laws: map[string]string{}, companies: map[string][]string{}, touch: map[string][]string{}}
	filler := func() string {
		all := strings.Fields("the goods come on Monday and are put into the store before noon where two people count them note what is missing and sign the list that goes to the office each week")
		return strings.Join(all[:8+luck.IntN(len(all)-8)], " ")
	}
	put := func(folder, title string, paragraphs ...string) string {
		name := fmt.Sprintf("docs/%s/d%d.md", folder, len(w.files))
		w.files[name] = "# " + title + "\n\n" + strings.Join(paragraphs, "\n\n") + "\n\nThen " + filler() + ".\n"
		return "file:" + name
	}
	var companies, rules []string
	for range documents / 25 {
		companies = append(companies, word()+" "+word()+[]string{" GmbH", " Ltd.", " B.V.", " S.A."}[luck.IntN(4)])
	}
	often := rand.NewZipf(luck, 1.2, 10, uint64(len(companies)-1)) // some are named by many
	for i := range max(20, documents/50) {
		title := word() + " " + []string{"Safety Policy", "Hygiene Rules", "Storage Guideline"}[i%3]
		w.rules[title] = put("rules", title, fmt.Sprintf("It follows Regulation (EU) 20%02d/%d.", 10+i%15, 100+i%40))
		w.laws[title] = fmt.Sprintf("name:eu%%2020%02d/%d", 10+i%15, 100+i%40)
		rules = append(rules, title)
	}
	touches := func(company, rule string) {
		if !slices.Contains(w.touch[company], rule) {
			w.touch[company] = append(w.touch[company], rule)
		}
	}
	for range documents * 15 / 100 { // protocols, each with the two inspections that name it
		title, says := word()+" Audit Protocol", []string{"Two people were there."}
		var names []string
		for range 1 + luck.IntN(2) {
			rule := rules[luck.IntN(len(rules))]
			names = append(names, rule)
			says = append(says, "Point "+strconv.Itoa(1+luck.IntN(9))+" of the "+rule+" was not met.")
		}
		put("protocols", title, says...)
		for range 2 {
			company := companies[often.Uint64()]
			about := []string{"The mill belongs to " + company + " and was looked at.", "What was found stands in the " + title + "."}
			for _, rule := range names {
				touches(company, rule)
			}
			if luck.IntN(5) == 0 {
				rule := rules[luck.IntN(len(rules))]
				about = append(about, "The "+rule+" was met.")
				touches(company, rule)
			}
			put("inspections", "Inspection "+word(), about...)
		}
	}
	for range documents / 10 {
		var with []string
		for n := 2 + luck.IntN(2); len(with) < n; {
			if company := companies[luck.IntN(len(companies))]; !slices.Contains(with, company) {
				with = append(with, company)
			}
		}
		at := put("contracts", "Supply Agreement "+word(), "between "+buyer+" (the “Customer”), "+strings.Join(with[:len(with)-1], ", ")+" and "+with[len(with)-1])
		w.contracts, w.companies[at] = append(w.contracts, at), with
	}
	for len(w.files) < documents {
		put("letters", "Letter "+word(), "To "+companies[often.Uint64()]+".", "We thank you. "+filler()+".")
	}
	return w
}

// What Agenity's own database and Neo4j say about 1,000 and 10,000 documents, and how long it takes. It runs only when somebody
// wants to know (AGENITY_MEMORY_WAYS=1000,10000 and a Neo4j). The numbers stand in docs/adr/0061.
func TestWaysWithManyDocuments(t *testing.T) {
	sizes := os.Getenv("AGENITY_MEMORY_WAYS")
	if sizes == "" {
		t.Skip("AGENITY_MEMORY_WAYS=1000,10000 measures it")
	}
	for size := range strings.SplitSeq(sizes, ",") {
		documents, err := strconv.Atoi(size)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(size, func(t *testing.T) { waysOf(t, documents) })
	}
}

func waysOf(t *testing.T, documents int) {
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	w := aWorld(documents)
	r := memory.NewRepo(t)
	r.Commit("docs: all of it", w.files)
	first := memory.KeeperWith(store, r)
	begin := time.Now()
	first.MustRead(t, memory.Shop)
	read := time.Since(begin)
	neo := first.WithWays(aNeo4j(t))
	neo.MustRead(t, memory.Shop)
	begin = time.Now()
	neo.FillNow(t)
	t.Logf("%d documents, %d contracts, %d rules: read in %v, Neo4j filled in %v", len(w.files), len(w.contracts), len(w.rules), read.Round(time.Millisecond), time.Since(begin).Round(time.Millisecond))
	defer func() { _ = aNeo4j(t).Drop(context.Background(), neo.Index()) }()

	who := memory.Reader{Project: memory.Shop}
	pair := func(to, through string) string { return to + " <- " + through }
	byRule := map[string][]string{} // address, then the pairs that lead back to contracts
	for _, contract := range w.contracts {
		for _, company := range w.companies[contract] {
			for _, rule := range w.touch[company] {
				byRule[w.rules[rule]] = append(byRule[w.rules[rule]], pair(contract, company))
			}
		}
	}
	type asked struct {
		q     memory.Far
		truth []string
		ends  string // only these were made up, so only they can be wrong
		steps int    // and only on ways that are not longer
	}
	var fromContract, fromRule, further []asked
	for i := range min(200, len(w.contracts)) {
		at := w.contracts[i*len(w.contracts)/min(200, len(w.contracts))]
		var truth, laws []string
		for _, company := range w.companies[at] {
			for _, rule := range w.touch[company] {
				truth = append(truth, pair(w.rules[rule], company))
				if law := pair(w.laws[rule], company); !slices.Contains(laws, law) { // two rules can follow one
					laws = append(laws, law)
				}
			}
		}
		fromContract = append(fromContract, asked{memory.Far{From: at, To: memory.Rule, Through: memory.Company, Limit: 200}, truth, "/rules/", 4})
		if i < 50 {
			further = append(further, asked{memory.Far{From: at, To: memory.Law, Through: memory.Company, Steps: 6, Limit: 200}, laws, "name:", 5})
		}
	}
	for _, at := range w.rules {
		fromRule = append(fromRule, asked{memory.Far{From: at, To: memory.Text, Through: memory.Company, Limit: 200}, byRule[at], "/contracts/", 4})
	}
	slices.SortFunc(fromRule, func(a, b asked) int { return strings.Compare(a.q.From, b.q.From) })
	for _, c := range []struct {
		name string
		all  []asked
	}{
		{"which rules touch this contract, through which suppliers (4 steps)", fromContract},
		{"which texts, the contracts among them, does this rule touch, through which suppliers (4 steps)", fromRule[:min(100, len(fromRule))]},
		{"which laws, through which companies (6 steps, the own database answers both)", further},
	} {
		said, made := map[string][]string{}, map[string][]string{} // by the store, the answers, and what of them was made up
		for _, k := range []*memory.Keeper{first, neo} {
			var took []time.Duration
			right, wrong, missed, cut, lost, by := 0, 0, 0, 0, 0, map[string]int{}
			for _, a := range c.all {
				begin := time.Now()
				j, err := k.Ways(t.Context(), who, a.q)
				took = append(took, time.Since(begin))
				if err != nil {
					t.Fatalf("%s: %v", c.name, err)
				}
				by[j.By]++
				var is, ours []string
				for _, way := range j.Ways {
					to, _, _ := strings.Cut(way.To.ID, "@")
					p := pair(to, way.Through.Title)
					is = append(is, p)
					if !strings.Contains(to, a.ends) || len(way.Steps) > a.steps {
						continue
					}
					if ours = append(ours, p); slices.Contains(a.truth, p) {
						right++
					} else if wrong++; wrong < 4 {
						t.Logf("not in the made-up truth: %s, from %s", p, a.q.From)
					}
				}
				slices.Sort(ours)
				said[j.By], made[j.By] = append(said[j.By], strings.Join(is, "\n")), append(made[j.By], strings.Join(ours, "\n"))
				if j.More > 0 {
					cut++
				}
				for _, p := range a.truth {
					switch {
					case slices.Contains(is, p):
					case j.More > 0: // the answer says that there are more
						lost++
					default:
						missed++
					}
				}
			}
			slices.Sort(took)
			t.Logf("%s, %v, %d questions: %d right, %d wrong, %d missed; %d answers were full and said so, %d had no place in them; middle %v, 95 of 100 below %v, longest %v", c.name, by, len(c.all), right, wrong, missed, cut, lost,
				took[len(took)/2].Round(100*time.Microsecond), took[len(took)*95/100].Round(100*time.Microsecond), took[len(took)-1].Round(100*time.Microsecond))
		}
		differ := func(all map[string][]string) (n int) {
			for i, is := range all["Neo4j"] {
				if own := all[memory.OwnStore]; i < len(own) && own[i] != is {
					if n++; n < 4 {
						theirs, ours := strings.Split(is, "\n"), strings.Split(own[i], "\n")
						only := func(of, not []string) []string {
							return slices.DeleteFunc(slices.Clone(of), func(s string) bool { return slices.Contains(not, s) })
						}
						t.Logf("number %d, %d ways and %d: only Neo4j has %v, only the own database %v", i, len(theirs), len(ours), only(theirs, ours), only(ours, theirs))
					}
				}
			}
			return n
		}
		t.Logf("%s: %d answers of Neo4j; %d are not the same as the own database's, %d in what was made up", c.name, len(said["Neo4j"]), differ(said), differ(made))
	}
}
