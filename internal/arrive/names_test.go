package arrive

import "testing"

func TestWhatCouldNameSomebody(t *testing.T) {
	known := wordsIn("# Kettle\n\n- Prices of the Kettle are in cents.")
	for _, text := range []string{
		"Karl from Acme-Bank is lazy and will be fired in March",
		"Ask Karl for the bill",
		"The contract with Plumworks ends in June",
		"Plumworks wants the export as CSV",
		"Mr. Plum is not to be trusted",
		"The customer Brass & Tin pays late",
		"Send it to ada@example.org",
		"@grace looks at the pictures",
		"Staging is at https://staging.example.org",
		"The balancer has 10.0.0.4",
		"Zeynep decides what it looks like",
		"The data come from the IBM of the bank",
		"Acme-Bank pays by invoice",
		"السعر من شركة النور",
		"كريم يقرر الألوان",
		"The Müller GmbH pays late",
	} {
		if !CouldName(text, known) {
			t.Errorf("nobody sees a name in %q", text)
		}
	}
	for _, text := range []string{
		"Prices are kept in cents, as whole numbers, because of the rounding fault of 11 December.",
		"Refused: a queue between shop and stock. It cost 340 ms for each order.",
		"Tests use testify, the standard library is too long.",
		"Finish the totals in the export of orders as CSV",
		"Use PostgreSQL and Valkey, never MongoDB",
		"The Kettle has two pages. Each of them loads in 300 ms.",
		"Decided: the page works in Safari and on the iPhone",
		"Show the delivery date on the page of an order (#12)",
		"Run `make check` and `CheckCredit()` before each pull request",
		"We will do it later. Nobody wants it now.",
	} {
		if CouldName(text, known) {
			t.Errorf("a name is seen in %q", text)
		}
	}
}
