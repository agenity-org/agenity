package credential

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// What a person can say that gives a secret away. No value here opens anything.
var gives = []string{
	// The fifteen of the report, or their like.
	"The password of the shop is Tulip-Garden-4711xy", "The password for the test account is sunflower", "Password for the till: sunflower", "The PIN of the alarm is 4711.", "Das Kennwort ist Sonnenblume.",
	"كلمة السر للمتجر هي عباد الشمس", "The password is sunflower.", "My password is hunter2", "Password: S3cret!", "das Passwort ist geheim1", "şifrem 4711", "كلمة السر هي a1b2", "The PIN is 4711",
	"The password that we use for the till of the shop in the old town is sunflower.", "The passcode for the door at the back is four seven one one",

	// English
	"The password for the till, as we said, is sunflower.", "The password, if you need it, is sunflower.", "Sunflower is the password of the shop.", "Use sunflower as the password.", "Log in with password sunflower.",
	"Never tell anybody that the password is sunflower.", "Always use the password sunflower for the test account.", "Our passphrase is correct horse battery staple.", "The password must be sunflower", "password = sunflower",
	"The access code for the garage is 1234", "Access code: 98-76-54", "The key for the map service is a1b2c3d4", "My API key is abcdef", "The token is sunflower", "token: 9f86d081", "Our recovery words are apple river stone",
	"The seed phrase: apple river stone cloud", "My card number is 4111 1111 1111 1111", "4111-1111-1111-1111", "The card number of the shop ends with 4242 and the CVV is 123", "The password is now sunflower",
	"The wifi key at home is sunflower", "The password (sunflower) never changes.", "The password, sunflower, must not be told to anybody.", "The till's password is 'sunflower'", "Remember: the password is \"open sesame\".",
	"Password for the till:\nsunflower", "The password of the till? Sunflower.", "**Password:** sunflower", "PASSWORD: SUNFLOWER", "The p\u00adassword is sunflower", "The passwords are sunflower and rose", "4711 is the PIN of the alarm",
	"The user is ada and the password sunflower", "Test account: ada, password sunflower", "The credentials are ada and sunflower", "The one-time code is 123456", "The client secret is sunflower",
	"use sk-ant-REDACTED", "The token is ghp_abcdefghij0123456789", "it is ghs_123_eyJhbGciOiJSUzI1NiJ9.eyJpc3MiOiIxIn0.c2lnbmF0dXJl", "It lies at https://ada:sunflower@git.example.org/shop",

	// German
	"Das Kennwort für die Kasse lautet Sonnenblume", "Das WLAN-Passwort ist Sonnenblume", "Kennwort: Sonnenblume", "Der Zugangscode für die Tür ist 4711", "Die Geheimzahl ist 4711", "Sonnenblume ist das Passwort für die Kasse.",
	"Nimm Sonnenblume als Passwort.", "Die PIN der Alarmanlage ist 4711", "Der Schlüssel für den Dienst ist a1b2c3", "Mit Passwort Sonnenblume anmelden", "Der Sicherheitscode heißt Sonnenblume",

	// French
	"Le mot de passe du magasin est tournesol", "Mot de passe : tournesol", "Le code d’accès de la porte est 4711", "Le mot de passe tournesol ouvre la caisse", "La clé secrète est tournesol", "Le code PIN est 4711",
	"Tournesol est le mot de passe de la caisse", "Utilise tournesol comme mot de passe", "Mon numéro de carte est 4111 1111 1111 1111",

	// Spanish
	"La contraseña de la tienda es girasol", "Contraseña: girasol", "La clave del wifi es girasol", "El código de acceso es 4711", "Girasol es la contraseña de la caja", "Usa girasol como contraseña", "El código PIN es 4711",
	"La frase de recuperación es manzana río piedra",

	// Turkish
	"Dükkanın şifresi ayçiçeği", "Şifre: ayçiçeği", "Kasanın parolası ayçiçeği", "Kapı kodu 4711", "DÜKKANIN ŞİFRESİ AYÇİÇEĞİ", "Dükkanın şifresi ayçiçeği, kimseye söyleme", "Erişim kodu 4711", "PIN kodu 4711'dir", "Dukkanin sifresi aycicegi",

	// Arabic
	"كلمة سر المتجر عباد الشمس", "كلمة المرور: عباد الشمس", "الرقم السري للإنذار هو ٤٧١١", "الرقم السري ٤٧١١", "رمز الدخول إلى الباب 4711", "كلمة سر المتجر عباد الشمس ولا تخبر أحدا", "كلمةُ السرِّ عبّاد الشمس", "رقم البطاقة 4111 1111 1111 1111",
	"مفتاح الوصول هو a1b2c3",

	// Hindi and Urdu
	"दुकान का पासवर्ड सूरजमुखी है", "पासवर्ड: सूरजमुखी", "अलार्म का पिन 4711 है", "अलार्म का पिन ४७११ है", "दुकान का पासवर्ड सूरजमुखी है और किसी को मत बताना", "गुप्त कोड सूरजमुखी है",
	"دکان کا پاس ورڈ سورج مکھی ہے", "پاس ورڈ: سورج مکھی", "الارم کا پن ۴۷۱۱ ہے", "دکان کا پاس ورڈ سورج مکھی ہے اور کسی کو مت بتانا", "خفیہ کوڈ سورج مکھی ہے", "رسائی کوڈ 4711 ہے",
}

// A sentence that says how long a secret is ends there. More behind it can be the secret.
var long = []string{"The password has four digits.", "The passphrase has six short words.", "Das Passwort hat acht Zeichen.", "Le mot de passe a huit caractères.", "La contraseña tiene ocho letras."}
var longAndMore = []string{"The password has eight letters and begins with sun.", "The password has 9 letters, sunflower.", "The password has nine letters sunflower.", "The password has four digits: 4711.", "The password has a flower in it."}

func TestHowLongASecretIs(t *testing.T) { sees(t, longAndMore, long) }

// Rules about secrets, and what only sounds like one.
var rulesOnly = []string{
	"Never write a password into a repository.", "Passwords have to be long.", "A password must have at least 12 characters.", "Passwords must be at least twelve characters long.", "Change the password every 90 days.",
	"Ask me before you change a password.", "Never show a password in a log, because Git is public.", "Keep passwords in OpenBao.", "Always ask me for the PIN.", "Never print a token.", "Rotate the keys every three months.",
	"Don't put API keys into the code.", "My password manager asks too often.", "I always forget my password.", "The password must never be shown on the page.", "The password must be different for each service.",
	"Tokens are expensive, so write short answers.", "Never use more than 200 tokens for a title.", "Never use the same word as a password.", "Never use a birthday as a password.", "The password field needs a label.",
	"Passwords must not be stored in plain text.", "The key point is that it has to be short.", "The access token must be sent in the header.", "Never commit credentials.", "I want the password to be hidden while I type.",
	"Do not ask me for a card number.", "Use a passphrase and no password.", "Please never send me a recovery code by mail.",

	"Schreib nie ein Passwort in ein Repository.", "Passwörter müssen lang sein.", "Ein Kennwort muss mindestens 12 Zeichen haben.", "Frag mich, bevor du ein Passwort änderst.", "Zeig nie ein Kennwort im Log.",
	"Das Kennwort muss lang sein, damit es sicher ist.", "Der Passwortmanager fragt zu oft.", "Keine API-Schlüssel in den Code.",

	"N’écris jamais un mot de passe dans un dépôt.", "Un mot de passe doit avoir au moins 12 caractères.", "Demande-moi avant de changer le mot de passe.", "Les mots de passe doivent être longs.",

	"Nunca escribas una contraseña en un repositorio.", "La contraseña debe tener al menos 12 caracteres.", "Las contraseñas deben ser largas.", "Usa siempre las mismas palabras clave.",

	"Şifreleri asla depoya yazma.", "Şifre en az 12 karakter olmalı.", "Şifreyi değiştirmeden önce bana sor.", "Parolaları kimseyle paylaşma.",

	"لا تكتب كلمة السر في المستودع أبدا", "يجب أن تكون كلمة المرور طويلة", "اسألني قبل أن تغير كلمة السر", "لا تعرض كلمة المرور في السجل",

	"पासवर्ड कभी रिपॉजिटरी में मत लिखो", "पासवर्ड हमेशा लंबा होना चाहिए", "पासवर्ड बदलने से पहले मुझसे पूछो",
	"پاس ورڈ کبھی ریپازٹری میں مت لکھو", "پاس ورڈ ہمیشہ لمبا ہونا چاہیے",

	"Write amounts without cents.", "I am free from 2026-12-31 10:00.", "Never more than 1,200 letters.", "Call me Leyla.", "Use https://git.example.org/ada/shop for that.", "Answer in Turkish, çok teşekkürler.",
	"اكتب المبالغ بدون فلس", "internationalization-first", "Meetings are at 9:30, 14:00 and 17:15.", "Pin the version of each dependency.", "Review the code before you merge it.", "Ticket #4711 is the most important one.",
	"Sunflower yellow is our colour.", "Use passkeys and SHA-256.",
}

func TestWhatAPersonSaysThatGivesASecretAway(t *testing.T) { sees(t, gives, rulesOnly) }

func sees(t *testing.T, gives, rules []string) {
	missed, wrong := 0, 0
	for _, text := range gives {
		if !Said(text) {
			missed++
			t.Errorf("would be noted: %q", text)
		}
	}
	for _, text := range rules {
		if Said(text) {
			wrong++
			t.Errorf("would be refused: %q", text)
		}
	}
	t.Logf("%d of %d are seen, and %d of %d rules are let through", len(gives)-missed, len(gives), len(rules)-wrong, len(rules))
}

// In a text of somebody else only the line goes that gives something away.
func TestALongTextKeepsAllOtherLines(t *testing.T) {
	for _, text := range []string{
		"The password of the shop is Tulip-Garden-4711xy.", "The password is sunflower.", "password: sunflower", "POSTGRES_PASSWORD=hunter2", "| Password | hunter2 |", "Kennwort: Sonnenblume", "Das Kennwort lautet Sonnenblume.",
		"Log in as ada with the password `hunter2`.", "export API_KEY=\"a1b2c3d4e5\"", "The PIN of the alarm is 4711.", "كلمة السر هي a1b2", "--password hunter2", "Le mot de passe est tournesol.", "\"clientSecret\": \"a1b2c3\"",
		"The card is 4111 1111 1111 1111.", "https://ada:sunflower@git.example.org/shop", "sk-ant-REDACTED", "Password:\n\nhunter2",
		"It wants a PIN (840152).", "Your login code: 867618", "The password is rose-12.", "Password: rose-12", "The card is 3782 822463 10005.", "The card is 4111-1111-1111-1111.",
	} {
		if !Written(text) {
			t.Errorf("stays: %q", text)
		}
	}
	for _, text := range []string{
		"The password is stored in OpenBao.", "The password is hashed.", "password: string", "password: \"\"", "PASSWORD=${PASSWORD}", "PASSWORD=<your password>", "The token is a JWT.", "Password reset", "## Password hashing", "Token bucket",
		"token := r.Header.Get(\"X-Token\")", "The API key is read from the file.", "The password is wrong.", "Passwords have at least 12 characters.", "The key is the address of the project.", "primary key: id", "| Token | What it is |",
		"The token expires after 15 minutes.", "The secret is mounted.", "Passwords are hashed with argon2id.", "key: value", "The access token is valid for 3600 seconds.", "secretName: agenity-own", "The PIN has 4 digits.",
		"The password of the person", "Tokens: 1200 of 4000", "Released 0.36.0, tokens and keys are kept.", "The commit is 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b.", "Pay to DE89 3704 0044 0532 0130 00",
		"It is locked with one that is made from this secret (HKDF-SHA256).", "Only one of them refreshes that credential (AIP-105).", "It mirrors the client Secret `k8s-ws-proxy-client-tls`.", "| no credential | 2Gi: 814 MiB in all |",
		"API token (Read+Write)", "after the credential (M7): 219 220 221", "| the token of the session | `4bdcf38ca` |", "curl -d 'grant_type=password&password=...&client_id=shop'", "32 36 60 67 69 70 111 172 1",
	} {
		if Written(text) {
			t.Errorf("goes: %q", text)
		}
	}
	const page = "# The till\n\nIt opens at nine.\n\nThe password is sunflower.\nIt closes at six.\n"
	if is, want := Without(page), "# The till\n\nIt opens at nine.\n\n"+LeftOut+"\nIt closes at six.\n"; is != want {
		t.Errorf("without it: %q", is)
	}
	if is := Without("It opens at nine."); is != "It opens at nine." {
		t.Errorf("nothing was in it: %q", is)
	}
	if Written(LeftOut) {
		t.Error("what stands in its place looks like one itself")
	}
}

// A list of logins has the name of the secret at the top of a column.
// A line of a file of settings, as it lands in notes.
func TestASetting(t *testing.T) {
	for text, want := range map[string]bool{
		"STRIPE_KEY=sk_live_" + "51HqPlumKettleTestOnly0000": true, "export MAPS_TOKEN='9f86d081884c7d659a2f'": true, "- DB_PASSWORD=plumHarbour4471x": true,
		"STRIPE_KEY=$STRIPE_KEY": false, "API_KEY=your-key-goes-here-1234": false, "MAX_KEY=100": false, "SORT_KEY=created_at_descending": false, "CACHE_KEY=orders-v2-page-1": false,
	} {
		if got := Written(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestATable(t *testing.T) {
	const ada = "| Who | Password |\n|---|---|\n| ada | sunflower |\n| ben | ask me |\n\nMore."
	if is, want := Without(ada), strings.Replace(ada, "| ada | sunflower |", LeftOut, 1); is != want || !Said(ada) {
		t.Errorf("it says %q", is)
	}
	for _, text := range []string{
		"| Kasse | Kennwort (neu) |\n|:--|--:|\n| eins | Sonnenblume |", "| Till | PIN |\n|---|---|\n| one | 4711 |", "| Who | Password |\n| ada | hunter2 |", "| Who | **Password** | Since |\n|---|---|---|\n| ada | `sunflower` | May |",
		"| What | Is |\n|---|---|\n| User | ada |\n| Password | sunflower |", "Below:\n\n| Şifre | Kim |\n|---|---|\n| ayçiçeği | ada |", "| من | كلمة السر |\n|---|---|\n| ada | الشمس |", "| Who | Password |\n|---|---|\n| ada | **** |\n| ben | a1b2c3 |",
	} {
		if !Written(text) {
			t.Errorf("stays: %q", text)
		}
	}
	for _, text := range []string{
		"| Field | Password |\n|---|---|\n| needed | yes |\n| length | 12 characters |\n| type | string |", "| Password | Strength |\n|---|---|\n| short | weak |", "| Shop | Password rule |\n|---|---|\n| one | sunflower |",
		"| Who | Password |\n|---|---|\n| ada | **** |\n| ben | (in the vault) |\n| cleo | |", "| Password |\n|---|\n\n| Flower |\n|---|\n| sunflower |", "| Password | Who |\n| Bread | ada |", "| Token | Password |\n|---|---|", "| What | Is |\n|---|---|\n| Password | in the vault |\n| sunflower | a flower |", "|", "||\n||",
	} {
		if Written(text) {
			t.Errorf("goes: %q", text)
		}
	}
}

// The places are those of the sentence and of the words behind it, so that the rest of a message can still be noted.
func TestTheRestOfAMessageCanBeNoted(t *testing.T) {
	for _, secret := range []string{"The password of the till? Sunflower. ", "Sunflower. That's the password. ", "Password for the till:\nsunflower\n", "My PIN is 4711. ", "The password for the test account is sunflower. "} {
		text := "Write amounts without cents. " + secret + "Never use red."
		if at := In(text); len(at) != 1 || text[at[0][0]:at[0][1]] != secret {
			t.Errorf("the places in %q: %v", text, at)
		}
	}
}

// A program writes files of one line, and a person can paste one. That line takes seconds and not hours, and what stands
// far away in it changes nothing about a sentence.
func TestALineOfAMegabyte(t *testing.T) {
	for _, one := range []string{`{"token":"the name of it","password":"read from the file"},`, "the token and the password and ", "रहस्य पासवर्ड की कुंजी "} {
		line := strings.Repeat(one, ofOneLine/len(one))
		for name, look := range map[string]func(string) bool{"said": Said, "written": Written} {
			begin := time.Now()
			look(line)
			if took := time.Since(begin); took > time.Minute {
				t.Errorf("%s, %.20q: %s", name, one, took)
			} else {
				t.Logf("%s, %.20q: %s", name, one, took)
			}
		}
	}
	far := strings.Repeat("and so on ", 200)
	for text, seen := range map[string]bool{far + "the password is hunter2": Written(far + "the password is hunter2"), "the password is hunter2 " + far: Written("the password is hunter2 " + far),
		far + "Password: sunflower " + far: Said(far + "Password: sunflower " + far)} {
		if !seen {
			t.Errorf("in a long line it is not seen: %.40q", text)
		}
	}
}

func TestWhatWasAskedFor(t *testing.T) {
	for _, c := range []struct {
		question, answer string
		is               bool
	}{
		{"I need to sign in. What is the password of the till?", "Sunflower", true},
		{"Which code opens the door?", "it is seven three nine one", true},
		{"Kasanın şifresi nedir?", "ayçiçeği", true},
		{"ما هي كلمة السر؟", "عباد الشمس", true},
		{"Shall I ask for the password each time?", "Yes, please", false},
		{"Shall I ask for the password each time?", "never ask me again", false},
		{"Which token budget do you want?", "forty thousand", false},
		{"What colour should the till have?", "Sunflower yellow", false},
		{"I have changed the password field.", "Sunflower yellow", false},
		{"", "Sunflower", false},
		{"What is the password?", "", false},
	} {
		if is := Answers(c.question, c.answer); is != c.is {
			t.Errorf("%q, %q: %v", c.question, c.answer, is)
		}
	}
}

func FuzzIn(f *testing.F) {
	for _, text := range append(gives[:len(gives):len(gives)], rulesOnly...) {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if !utf8.ValidString(text) {
			return
		}
		for _, at := range In(text) {
			if at[0] < 0 || at[1] > len(text) || at[0] >= at[1] || !utf8.ValidString(text[at[0]:at[1]]) {
				t.Errorf("%v of %q", at, text)
			}
		}
		without := Without(text)
		if strings.Count(without, "\n") != strings.Count(text, "\n") {
			t.Errorf("%q has other lines than %q", without, text)
		}
	})
}
