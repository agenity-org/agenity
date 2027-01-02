package memory

import (
	"html"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Fifty questions by hand, each with the clause that answers it (ticket G1). The contracts are made up for this test, and
// the questions have other words than the clauses where a person would have them too. Six of them have so few words of
// their clause that only the meaning could lead there ("expensive" for a price that rises). For these the answer is
// "nothing", or the clause beside it, and five of them are among what comes near.
//
// "= " begins an article, "- " a paragraph of it, "-- " a point. The numbers come from Word, or from the web page.

const deliveryAgreement = `# Delivery Agreement
= Subject
- The Supplier delivers bread, rolls and cakes to the shops of the Customer that are listed in Annex 1.
- The Supplier may use bakers of other firms only when the Customer has agreed in writing.
= Orders
- The Customer orders before noon for the next day, by telephone or on the ordering page.
- An order can be changed or withdrawn until four in the afternoon at no cost. After that the Customer pays half of the price.
- When the Supplier does not answer an order within two hours, the order counts as accepted.
= Delivery
- Goods are handed over at the ramp behind the shop between five and six in the morning.
- The driver has a list signed by whoever receives the goods.
- For each hour of delay the price of the late goods falls by five percent, at most by half.
- The Supplier is not liable for a delay that is caused by
-- snow, ice or flood,
-- a strike that is not one of its own staff, or
-- a road that the police has closed.
= Quality
- Bread is baked in the night before it is delivered. Cakes may be one day older.
- Goods with nuts are packed apart from all others and bear a red label.
- The Customer checks the goods when they arrive and reports what is broken or missing on the same day.
- What is hidden and shows itself later, such as mould inside, is reported within three days of its discovery.
= Prices and payment
- The prices stand in Annex 2 and hold for twelve months.
- When the price of wheat at the Paris exchange rises by more than ten percent, the Supplier may ask for a new price. Until both agree the old one holds.
- Invoices are sent on the last day of a month and are due after fourteen days.
- Who pays late owes interest of eight percent a year.
= Returns
- Unsold bread is taken back on the next morning, up to a tenth of what was delivered, and the Customer gets a third of its price.
- Boxes and trays remain the property of the Supplier. For each one that is lost the Customer pays twelve euros.
= Confidentiality
- Recipes, prices and the names of buyers are kept secret, also for two years after the end of this Agreement.
- This does not apply to what a court or an authority demands.
= Insurance and liability
- The Supplier is insured for damage to people and things with at least two million euros.
- Nobody is liable for lost profit, unless they acted on purpose.
= Term
- This Agreement begins on the first of March and runs for two years. It is prolonged by a year each time, unless one side ends it three months before.
- Either side may end it at once when the other one
-- is insolvent,
-- has not paid two invoices in a row, or
-- has lost its permit to handle food.
- A notice to end it is valid only on paper with a signature.
= Law and court
- The law of Austria applies. The courts of Graz decide.
- Before anybody goes to court, both sides try for a month to settle the matter with a mediator.
`

const shopLease = `# Lease of the shop in Mill Lane
= The premises
- The landlord lets to the tenant the shop on the ground floor with 84 square metres, the cellar and two parking spaces in the yard.
- The attic is not part of the lease.
= Use
- The premises may be used for selling food and for a café with at most twenty seats.
- Music that is heard outside ends at ten in the evening.
- Another use needs the consent of the landlord, who refuses it only for good reason.
= Rent
- The rent is 1,450 euros a month and is paid in advance by the third working day.
- Heating, water and the cleaning of the stairs are charged by area once a year.
- The rent follows the consumer price index each January, never by more than three percent.
= Deposit
- The tenant leaves three monthly rents as security, in cash or as a guarantee of a bank.
- The landlord returns them within six months of moving out, less what is needed for damage.
= Repairs
- The tenant pays for small repairs up to 150 euros each, and at most 900 euros in a year.
- The roof, the outer walls, the pipes and the heating boiler are the business of the landlord.
- A defect is reported without delay. If the landlord does nothing for two weeks, the tenant may have it mended and deduct the cost.
= Alterations
- Walls may be moved and windows enlarged only with a written permission and the approval of an engineer.
- A sign above the door is allowed when it is no higher than sixty centimetres and does not blink.
= Subletting
- The tenant may let a part of the shop to somebody else when that person's name and trade are known to the landlord one month before.
= Entry
- The landlord may enter after a notice of three days, during opening hours. When there is fire or flooding no notice is needed.
= End of the lease
- The lease runs until the end of 2031. The tenant may extend it once by five years, with a letter six months before.
- The landlord may end it early when the rent for two months is missing.
- On the last day the premises are handed back empty, swept and with all keys.
= Animals
- Dogs may lie in the café. No animal enters the kitchen.
`

const staffRules = `# Rules for the staff
= Working hours
- The first shift begins at three in the morning and ends at eleven. Nobody works more than five nights in a row.
- Swapping a shift is fine when both have told the shift leader the day before.
= Holidays
- Everybody has twenty-six days off a year. They are asked for four weeks ahead, in December eight weeks ahead.
- Days that are left over expire at the end of March.
= Illness
- Who is ill calls before the shift begins. From the third day on a certificate of a doctor is needed.
- With vomiting or an open wound on the hand nobody touches dough, and comes back 48 hours after the last sign.
= Clothes and hygiene
- White coat, cap and closed shoes are worn in the bakery. The firm washes the coats.
- Rings, watches and painted nails stay out of the bakery.
= Money
- Wages arrive on the 28th. Night work between ten and six brings a quarter more.
- Who breaks a machine by carelessness pays at most one week's wage.
- Two loaves a day are free for everybody who works that day.
= Complaints
- Who is treated badly speaks to Ms Okafor, or drops a letter without a name into the box beside the lockers.
`

const hausordnung = `# Hausordnung
= Ruhezeiten
- Zwischen 13 und 15 Uhr sowie nach 22 Uhr ist Lärm im Haus zu vermeiden.
= Müll
- Papier, Glas und Biomüll werden getrennt. Sperrmüll holt die Stadt nur nach einer Anmeldung ab.
= Treppenhaus
- Fahrräder und Kinderwagen dürfen nicht im Treppenhaus stehen, weil es ein Fluchtweg ist.
- Jede Woche putzt eine andere Partei die Treppe.
= Schlüssel
- Wer einen Schlüssel verliert, meldet es am selben Tag und trägt die Kosten für ein neues Schloss.
`

const uyelik = `# Üyelik Sözleşmesi
= Ücret
- Aylık aidat 450 liradır ve her ayın beşine kadar ödenir.
= Fesih
- Üye, bir ay önceden haber vererek üyelikten çıkabilir.
- Üç ay aidat ödemeyen üyenin kaydı silinir.
= Kitaplar
- Bir üye aynı anda en çok altı kitap ödünç alabilir. Süre üç haftadır.
`

var clauseQuestions = []struct{ of, clause, question string }{
	{"delivery", "2.1", "Until when can we order for tomorrow?"},
	{"delivery", "2.2", "What does it cost to cancel an order in the evening?"},
	{"delivery", "2.3", "Does silence of the supplier count as accepting an order?"},
	{"delivery", "1.2", "May the supplier use other bakers?"},
	{"delivery", "3.1", "Where are the goods handed over?"},
	{"delivery", "3.3", "What do we get when bread is an hour late?"},
	{"delivery", "3.4", "Is the supplier liable when snow causes a delay?"},
	{"delivery", "4.1", "How old may a cake be?"},
	{"delivery", "4.2", "How are goods with nuts packed?"},
	{"delivery", "4.4", "By when must hidden mould be reported?"},
	{"delivery", "5.2", "What happens when wheat gets more expensive?"},
	{"delivery", "5.3", "When are invoices due?"},
	{"delivery", "5.4", "How much interest is owed for paying late?"},
	{"delivery", "6.1", "What becomes of unsold bread?"},
	{"delivery", "6.2", "What do we pay for a lost tray?"},
	{"delivery", "7.1", "How long do recipes stay secret after the agreement ends?"},
	{"delivery", "8.1", "How much insurance must the supplier have?"},
	{"delivery", "8.2", "Is anybody liable for lost profit?"},
	{"delivery", "9.1", "How long does the delivery agreement run?"},
	{"delivery", "9.2", "Can we end the agreement when the supplier loses its permit to handle food?"},
	{"delivery", "9.3", "Is a notice by e-mail valid without a signature?"},
	{"delivery", "10.1", "Which court decides?"},
	{"delivery", "10.2", "Do we need a mediator before we go to court?"},
	{"lease", "1.1", "How many square metres does the shop have?"},
	{"lease", "1.2", "Does the attic belong to the lease?"},
	{"lease", "2.1", "How many seats may the café have?"},
	{"lease", "2.2", "When must the music end?"},
	{"lease", "3.1", "How much is the rent a month?"},
	{"lease", "3.3", "By how much can the rent rise each year?"},
	{"lease", "4.2", "When does the landlord return the deposit?"},
	{"lease", "5.2", "Who repairs the roof?"},
	{"lease", "5.3", "What can the tenant do when the landlord does not mend a defect?"},
	{"lease", "6.2", "How high may the sign above the door be?"},
	{"lease", "7.1", "May we let a part of the shop to somebody else?"},
	{"lease", "8.1", "Can the landlord enter without notice?"},
	{"lease", "9.1", "Until when does the lease run, and can it be extended?"},
	{"lease", "9.3", "How must the premises be handed back on the last day?"},
	{"lease", "10.1", "Are dogs allowed in the café?"},
	{"staff", "1.1", "When does the first shift begin?"},
	{"staff", "2.1", "How many days off does everybody have?"},
	{"staff", "2.2", "When do left over holidays expire?"},
	{"staff", "3.1", "From which day on is a certificate of a doctor needed?"},
	{"staff", "4.2", "May I wear a ring in the bakery?"},
	{"staff", "5.1", "How much more does night work bring?"},
	{"staff", "5.3", "How many loaves are free?"},
	{"haus", "3.1", "Dürfen Fahrräder im Treppenhaus stehen?"},
	{"haus", "4.1", "Was muss ich tun, wenn ich den Schlüssel verliere?"},
	{"haus", "1.1", "Wann muss es im Haus ruhig sein?"},
	{"uyelik", "3.1", "Bir üye kaç kitap ödünç alabilir?"},
	{"uyelik", "1.1", "Aylık aidat ne kadar?"},
}

// What none of these texts says, though each question has words of them.
var noClause = []string{"Who pays for the rent of the bakery's ovens in Vienna?", "What does a wedding cake with marzipan cost?", "How long is the guarantee on a new laptop?",
	"Which airline delivers flowers to Lisbon?", "How many shares does the founder hold?", "Wie hoch ist die Kündigungsfrist für das Fitnessstudio?"}

var beginsAt = regexp.MustCompile(`^(=|--?|#) `)

// asWord writes such a text as a Word file whose numbers Word makes itself.
func asWord(t testing.TB, text string) string {
	var body []string
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		style := map[string]string{"#": "Title", "=": "Heading1", "-": "Clause2", "--": "Clause3"}[strings.Fields(line)[0]]
		body = append(body, para(style, html.EscapeString(beginsAt.ReplaceAllString(line, ""))))
	}
	return string(wordFile(t, body...))
}

// asPage writes it as a web page with "Article 3" above each, and numbered lists.
func asPage(text string) string {
	var b strings.Builder
	articles, open := 0, false
	b.WriteString("<!doctype html><html lang=en><head><title>Lease</title><style>p{margin:0}</style></head><body><nav>Home Contact</nav>")
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		says := html.EscapeString(beginsAt.ReplaceAllString(line, ""))
		switch strings.Fields(line)[0] {
		case "#":
			b.WriteString("<h1>" + says + "</h1>")
		case "=":
			if open {
				b.WriteString("</ol>")
			}
			articles, open = articles+1, true
			b.WriteString("<h2>Article " + string("0123456789"[articles/10]) + string("0123456789"[articles%10]) + "</h2><p>" + says + "</p><ol>")
		case "-":
			b.WriteString("<li>" + says + "</li>")
		}
	}
	return strings.ReplaceAll(b.String(), "Article 0", "Article ") + "</ol></body></html>"
}

func TestExamOverContracts(t *testing.T) {
	askAbout(t, map[string]string{"docs/delivery.docx": asWord(t, deliveryAgreement), "docs/lease.html": asPage(shopLease), "docs/staff.docx": asWord(t, staffRules), "docs/haus.docx": asWord(t, hausordnung), "docs/uyelik.docx": asWord(t, uyelik)})
}

// The same contracts, printed.
func TestExamOverPrintedContracts(t *testing.T) {
	readsPDF(t)
	files := map[string]string{}
	for name := range printed {
		content, err := os.ReadFile("testdata/pdf/" + name + ".pdf")
		if err != nil {
			t.Fatal(err)
		}
		files["docs/"+strings.TrimPrefix(name, "exam-")+".pdf"] = string(content)
	}
	askAbout(t, files)
}

func askAbout(t *testing.T, files map[string]string) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("docs: contracts", files)
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		who := Reader{Project: shop}
		if len(clauseQuestions) != 50 {
			t.Fatalf("%d questions", len(clauseQuestions))
		}
		first, among, near := 0, 0, 0
		for _, q := range clauseQuestions {
			article, paragraph, _ := strings.Cut(q.clause, ".")
			want := "#art_" + article + "__para_" + paragraph
			is := func(h Hit) bool {
				return strings.Contains(h.ID, "docs/"+q.of+".") && (strings.HasSuffix(h.ID, want) || strings.Contains(h.ID, want+"__") || strings.Contains(h.ID, want+"-"))
			}
			answer := k.ask(t, who, q.question)
			hits := answer.Results
			at := slices.IndexFunc(hits, is)
			if at < 0 && slices.ContainsFunc(answer.Near, is) {
				near++
			}
			if at == 0 {
				first++
			}
			if at >= 0 {
				among++
			}
			if at != 0 {
				var got []string
				for _, h := range hits {
					got = append(got, strings.TrimPrefix(h.ID, "file:docs/"))
				}
				t.Logf("%q: %s of %s is number %d in %v", q.question, q.clause, q.of, at+1, got)
			}
		}
		t.Logf("%d of 50 at the top, %d among the results, %d more come near", first, among, near)
		if first < 43 || among < 44 {
			t.Errorf("only %d of 50 questions lead to their clause at once, and %d at all", first, among)
		}
		guesses := 0
		for _, question := range noClause {
			if hits := k.ask(t, who, question).Results; len(hits) > 0 {
				guesses++
				t.Logf("a guess: %q leads to %s: %.120q", question, hits[0].ID, hits[0].Text)
			}
		}
		if guesses > 1 {
			t.Errorf("%d of %d questions without an answer got one", guesses, len(noClause))
		}
	})
}
