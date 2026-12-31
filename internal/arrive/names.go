package arrive

import (
	"regexp"
	"strings"
	"unicode"
)

// What can name a person or a company does not go into a repository that everybody can read (docs/adr/0056, 14). Nobody can list all
// names, so this is turned round too: a word that is written like a name and that is not known to be another thing counts as one, and
// the person says so when it is none.

var (
	codeSpan = regexp.MustCompile("`[^`]*`")
	// reaches somebody, or says where something of theirs lies.
	reaches = regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.]+|(?:^|[\s(])@[\w-]+|\b[a-z][a-z0-9+.-]*://\S+|\b\d{1,3}(?:\.\d{1,3}){3}\b|\+\d[\d /()-]{7,}\d|\b(?:[a-z0-9-]+\.)+(?:com|org|net|io|de|tr|om|ae|sa|co|app|dev|cloud|eu|uk|fr|es|ch|at)\b`)
	company = regexp.MustCompile(`(?i:\b(?:gmbh|ltd|llc|inc|corp|plc|ohg|s\.a\.r\.l|sarl)\b)|\b(?:KG|AG|SPC|Holding|A\.?Ş)\b|\be\. ?V\.|شركة|مؤسسة`)
	address = regexp.MustCompile(`\b(?:Mr|Mrs|Ms|Dr|Prof|Herrn?|Frau|Madame|Señora?)\b|\p{Lu}\pL+ (?i:bey|hanım)\b|السيد|السيدة|الأستاذ`)
	begins  = regexp.MustCompile(`(?:^|[.!?:;]\s+|[-*•]\s+|#\d+\s+)["“„'(*_]*$`)
	// builtLike are endings that no name has.
	builtLike = regexp.MustCompile(`..(?:[ts]ions?|ability|ibility|iveness|fulness|ousness|ically)$`)
	// aName is code that is one word like a name.
	aName = regexp.MustCompile("^`+\\p{Lu}\\p{Ll}+`+$")
	// does stands behind a word that says what to do: "Paginate the list".
	does = regexp.MustCompile(`^ (?:the|an|all|each|every|our|its) `)
	// initial is the letter of a first name: "H. pays nothing", "call j. hargreaves".
	initial = regexp.MustCompile(`(?i)(?:^|[\s(])\pL\. \pL{4,}`)
	// speaksTo is somebody whom somebody shall ask or call, also in small letters.
	speaksTo = regexp.MustCompile(`(?i)(?:^|[\s(:])(?:ask|tell|call|phone|ring|remind|chase|e-?mail|meet|invite|thank|pay|frag|frage|ruf|talk (?:to|with)|speak (?:to|with)|write to|wait(?:s|ing)? for|sprich mit) (\pL[\pL'’-]+)(?: (?:for|about|to|if|whether|on|at|when|why|again|before|after|back|until|because|nach|wegen|an|ob)\b|\s*[.,!?]?\s*$)`)
	// ofSomebody is what somebody has, also in small letters.
	ofSomebody = regexp.MustCompile(`(?i)(?:^|(\pL+)?[\s(:]+)(\pL{3,}(?:-\pL+)*)['’](?:s|n?[ıiuü]n)\b`)
	// aboutSomebody are things that are said about a person or a customer and are nobody else's business, whether a name stands there or not.
	aboutSomebody = regexp.MustCompile(`(?i)\b(?:he|she|him|his|hers?|intern|trainee|apprentice|(?:my|our|the) (?:boss|colleague|neighbou?r|wife|husband|brother|sister)|salar(?:y|ies)|payslips?|(?:was|were|is|gets?|got|be|been|being) (?:fired|sacked|laid off|dismissed|hired|promoted)|hired|resign(?:s|ed|ation)|pregnan(?:t|cy)|maternity|parental leave|sick (?:leave|note|until)|(?:is|was|are|be) (?:ill|sick|lazy)|ill (?:until|since)|cancer|surgery|burn-?out|divorc\w+` +
		`|lawyers?|attorney|lawsuits?|landlord|tax office|warning in|owes?|(?:has|have|had|did|does|do)(?:n['’]t| not| never) (?:pa(?:id|y)|answer(?:ed)?)|not paid|paid late|pays? (?:late|nothing|too little|us|in cash|by the|for (?:the|this|it|everything))|earns? \d|\d+ ?% (?:discount|off|rabatt|less) (?:until|if|for|when|bis|wenn)|unpaid bill` +
		`|contracts? (?:with|of|ends?|runs out)|(?:pull|pulls|pulled|drop|dropped) out in|left us|leaves? us|leaves? the company|trial month|(?:his|her) (?:laptop|contract|notice|wage|phone|desk|address)|job interviews?|applicants?|new colleague|keep (?:it |this )?(?:quiet|to yourself|between us)|nobody (?:else )?(?:knows|may know)|acquisition|takeover|complain(?:s|ed) (?:about|again)` +
		`|(?:only|biggest|largest|best|oldest|new|worst) (?:customer|client)|the (?:woman|man|lady|guy|doctor|boss) (?:of|from|on|in|at|next)|people (?:of|from) ` +
		`|gehalt|gehälter|lohn|gekündigt|kündigt|kündigung|abmahnung|krank(?:geschrieben|heit)?|schwanger|elternzeit|zahlt (?:nicht|nie|spät|zu)|rechnung an|schuldet|rabatt|anwalt|vermieter|scheidung|bewerber(?:in)?|probezeit|(?:der|die) kund(?:e|in) (?:aus|von)|frau|herrn?` +
		`|maaş\pL*|işten (?:ayrıl|çık|at)\pL*|hamile|avukat\pL*|zam iste\pL*|borcu|ödeme(?:di|miyor)` +
		`|salaires?|licenci\pL+|démission\pL*|quitte (?:l['’]|la |le |nous)|enceinte|ne paie|nous doit|avocate?|sueldos?|salarios?|despid\pL+|deja la|embarazada|enferm[oa]|cobra \d|no paga|nos debe|abogad[oa])(?:$|[^\pL])|راتب|استقال|مريض|فصل من`)
	// opens is all that stands before the first word of a text.
	opens       = regexp.MustCompile(`^["“„'(*_]*$`)
	onlyLetters = regexp.MustCompile(`^\pL{4,}$`)
	shortCode   = regexp.MustCompile(`^\p{Lu}{1,3}\d+$`) // A4, H2
	aWord       = regexp.MustCompile(`[\p{L}\p{M}][\p{L}\p{M}\p{N}'’-]*`)
	says        = regexp.MustCompile(`^(?:['’]s\b| (?:wants?|pays|earns|complain(?:s|ed)|decides|starts in|gets \d|has \d|did not|has not|hasn['’]t|said|says|thinks?|asked|asks|told|promised|hates?|likes?|agreed|refused|refuses|signed|owes?|quit|left us|will|must not|and \p{Lu}|sagt|sagte|will|möchte|meint|istedi|dedi|diyor)\b)`)
)

// firstNames begin a sentence like any other word, so they are known by themselves.
var firstNames = listed(`ada adam ahmed ahmet aisha alex alexander ali alice amir amy ana andrea andreas andrew angela anil anna anne anton antonio arda arjun asma ayse aylin aysel barbara ben benjamin bernd bob boris burak can carl carla carlos caroline cem charles chris christian christine claudia daniel david deniz diana dieter dirk elena elif emily emine emma emre eric erik esra eva fatima fatma felix fikret florian frank franz fred gabriel george georg gerd grace gul gunter hakan hamza hans hasan hassan heike heinz helen helga henry holger huseyin ibrahim ines ingrid irene jack jakob james jan jana jane jennifer jens jessica jim joe johann john jonas jose joseph juan julia julian jurgen kai karen karin karl katharina kemal ken kevin khalid klaus kurt lars laura layla lea lena leon lisa louis luca lucas luis lukas maria marie mariam mario mark markus marta martin mary matthias max maya mehmet mia michael miguel mike mohamed mohammed monika murat mustafa nadia nina noah nora oliver olga omar oscar osman ozan pablo patrick paul paula pedro peter petra philipp pierre priya rachel rahul ralf rashid richard robert rolf rosa ruth sabine said salim salma sam samir sandra sara sarah selin sergio simon sofia sophie stefan stephan steve steven susan susanne sven tariq thomas tim tobias tom ulrich ursula uwe vera victor volker walter wei william wolfgang yasmin yusuf zeynep`)

// noNames are written with a capital and name neither a person nor a company that would mind: time, languages, places as large as a country,
// and what software is made of.
var noNames = listed(`i ok monday tuesday wednesday thursday friday saturday sunday january february march april may june july august september october november december
	christmas easter ramadan english german french spanish turkish arabic russian chinese japanese hindi urdu dutch italian portuguese polish german-speaking europe european germany france spain turkey oman america american asia africa
	go golang rust python java javascript typescript kotlin swift ruby php node node.js npm deno bun svelte sveltekit react vue angular astro vite tailwind playwright chromium chrome safari firefox webkit electron capacitor tauri iphone ipad android ios ipados macos mac linux ubuntu debian alpine windows unix posix bash make just
	docker podman kubernetes helm flux argo crossplane terraform opentofu cilium kyverno cosign trivy postgres postgresql sqlite mysql mariadb mongodb ferretdb valkey redis memcached nats jetstream kafka rabbitmq keycloak openbao vault traefik nginx caddy envoy grafana loki tempo mimir prometheus opentelemetry
	git github gitlab gitea bitbucket markdown word excel powerpoint latex unicode ascii utf-8 utf utc gmt cet luhn graphql grpc openapi swagger websocket webhook jwt oauth oidc saml tls ssl ssh http https html css json yaml toml xml csv pdf svg png jpeg webp mp3 mp4 sql api sdk cli ui ux id url uri uuid ulid dns ip ipv4 ipv6 tcp udp cpu gpu ram ssd gb mb kb tb ms s3 aws gcp ci cd pr mr todo faq adr mvp e2e qa rpc rest crud orm dom ssr spa pwa seo gdpr dsgvo vat eur usd gbp wcag aria iso rfc p95 p99 p50 lts eol tdd ddd dry yagni solid mcp llm ai ocr rag
	agenity codex claude opencode cursor copilot gemini agents.md claude.md readme changelog main master dockerfile makefile
	decided refused rule rules task tasks open next note notes fact facts because reason why`)

// alsoWords are those first names that are a word too.
var alsoWords = listed(`mark grace jack said christian frank julia adam alice jan max can may will ben tom sam ken wei ana gul deniz victor hans ray rosa`)

func listed(words string) map[string]bool {
	all := map[string]bool{}
	for _, w := range strings.Fields(words) {
		all[w] = true
	}
	return all
}

// CouldName says whether a text could name a person or a company, or say where something of theirs lies. known are words that everybody can read
// already, as wordsIn finds them.
func CouldName(text string, known map[string]bool) bool {
	if reaches.MatchString(text) || company.MatchString(text) || address.MatchString(text) {
		return true
	}
	if initial.MatchString(text) || aboutSomebody.MatchString(text) {
		return true
	}
	if m := speaksTo.FindStringSubmatch(text); m != nil && !isUsual(strings.ToLower(m[1])) {
		return true
	}
	for _, m := range ofSomebody.FindAllStringSubmatch(text, -1) {
		if low := strings.ToLower(m[2]); !isUsual(low) && !known[low] && !does.MatchString(" "+strings.ToLower(m[1])+" ") {
			return true
		}
	}
	text = codeSpan.ReplaceAllStringFunc(text, func(span string) string {
		if word := strings.Trim(span, "`"); aName.MatchString(span) && !isUsual(strings.ToLower(word)) {
			return " " + word + " "
		}
		return " "
	})
	cased, plain := 0, 0
	for _, r := range text {
		if unicode.IsUpper(r) || unicode.IsLower(r) {
			cased++
		} else if unicode.IsLetter(r) {
			plain++
		}
	}
	if plain > cased { // a script without capitals shows no names
		return true
	}
	for _, at := range aWord.FindAllStringIndex(text, -1) {
		word := strings.TrimRight(text[at[0]:at[1]], "'’-")
		if s := strings.TrimSuffix(strings.TrimSuffix(word, "'s"), "’s"); s != word {
			word = s
		}
		low, small := strings.ToLower(word), !unicode.IsUpper([]rune(word)[0])
		if firstNames[low] && (!small && low != "may" && low != "can" && low != "will" && low != "said" || small && len(low) > 2 && !alsoWords[low]) {
			return true
		}
		if first := opens.MatchString(text[:at[0]]); small && (!first || isUsual(low) || known[low] || !onlyLetters.MatchString(word)) || shortCode.MatchString(word) {
			continue
		}
		if noNames[low] || noNames[strings.TrimSuffix(low, "s")] || known[low] {
			continue
		}
		if begins.MatchString(text[:at[0]]) {
			if rest := text[at[0]+len(word):]; says.MatchString(rest) && !starters[low] || !isUsual(low) && !does.MatchString(rest) {
				return true
			}
			if rest := strings.SplitN(word, "-", 2); len(rest) == 2 && rest[1] != "" && unicode.IsUpper([]rune(rest[1])[0]) { // Acme-Bank
				return true
			}
			continue
		}
		return true
	}
	return false
}

// starters begin sentences, and "wants" or "will" can stand behind them.
var starters = listed(`it this that these those there he she we you they who what which whoever nobody somebody everybody everyone anybody one each every all the a an our your their my both some many most none no if when then here now nothing everything something customers customer users user people person agents agent lead server page shop test tests check checks build deploy release code app api worker database`)

// wordsIn are those of a text that everybody can read already.
func wordsIn(text string) map[string]bool {
	all := map[string]bool{}
	for _, w := range aWord.FindAllString(text, -1) {
		all[strings.ToLower(w)] = true
	}
	return all
}
