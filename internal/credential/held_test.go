package credential

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	fence   = "```"
	keyBody = "b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW\nQyNTUxOQAAACBmYWtlZmFrZWZha2VmYWtlZmFrZWZha2VmYWtlZmFrZWZha2VmYWtlAAAA\n"
)

// written are the forms in which people write a secret down, with the part of it that must not come through. The first 91 are those
// of somebody who read the first version of this and got 41 of them in. All values are made up.
var written = []struct{ name, text, secret string }{
	{"plain", "The password is hunter2x", "hunter2x"},
	{"colon", "Password: hunter2x", "hunter2x"},
	{"word value", "Password: sunflower", "sunflower"},
	{"password with signs", "Password: Sun!flower", "Sun!flower"},
	{"password passphrase", "Password: correct horse battery staple", "battery"},
	{"private key body", "The deploy key:\n-----BEGIN OPENSSH PRIVATE KEY-----\n" + keyBody + "-----END OPENSSH PRIVATE KEY-----\n", "fakefake"},
	{"private key body b64 line", "-----BEGIN OPENSSH PRIVATE KEY-----\n" + keyBody + "-----END OPENSSH PRIVATE KEY-----\n", "QyNTUxOQAAACBmYWtl"},
	{"rsa key in fence", fence + "\n-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEAfakefakefake1234567890\nabcdEFGHfakefake0987654321\n-----END RSA PRIVATE KEY-----\n" + fence, "MIIEowIBAAKCAQEA"},
	{"pgp block", "-----BEGIN PGP PRIVATE KEY BLOCK-----\n\nlQOYBGfakefakefake1234567890abcd\n-----END PGP PRIVATE KEY BLOCK-----", "lQOYBG"},
	{"env upper", "DB_PASSWORD=plumHarbour4471x", "plumHarbour4471x"},
	{"env short", "DB_PASSWORD=plum4471", "plum4471"},
	{"env word", "DB_PASSWORD=sunflower", "sunflower"},
	{"env PASS", "SMTP_PASS=plumHarbour4471x", "plumHarbour4471x"},
	{"env AUTH", "REDIS_AUTH=plumHarbour4471x", "plumHarbour4471x"},
	{"env signs", "DB_PASSWORD='plum#Harbour!44'", "plum#Harbour!44"},
	{"env comment behind", "API_TOKEN=9f86d081884c7d659a2f # of the shop", "9f86d081884c7d659a2f"},
	{"env letters only", "SESSION_SECRET=qwhejkfhqwkjehfkqwjehf", "qwhejkfhqwkjehfkqwjehf"},
	{"env ID", "STRIPE_CREDENTIAL=9f86d081884c7d659a2f", "9f86d081884c7d659a2f"},
	{"env docker -e", "docker run -e DB_PASSWORD=plumHarbour4471x shop", "plumHarbour4471x"},
	{"env inline cmd", "PGPASSWORD=plumHarbour4471x psql -h db shop", "plumHarbour4471x"},
	{"yaml", "  password: plumHarbour4471x", "plumHarbour4471x"},
	{"json", `{"user": "ada", "password": "plumHarbour4471x"}`, "plumHarbour4471x"},
	{"json token", `{"refresh_token": "rt_9f86d081884c7d659a2f"}`, "rt_9f86d081884c7d659a2f"},
	{"camel", "dbPassword: plumHarbour4471x", "plumHarbour4471x"},
	{"clientSecret", "clientSecret: 9f86d081884c7d659a2f", "9f86d081884c7d659a2f"},
	{"curl -u", "curl -u ada:plumHarbour4471x https://shop.example.org/api", "plumHarbour4471x"},
	{"mysql -p", "mysql -uroot -pplumHarbour4471x shop", "plumHarbour4471x"},
	{"sshpass", "sshpass -p plumHarbour4471x ssh ada@10.0.0.4", "plumHarbour4471x"},
	{"redis-cli -a", "redis-cli -a plumHarbour4471x ping", "plumHarbour4471x"},
	{"docker login", "docker login -u ada -p plumHarbour4471x registry.example.org", "plumHarbour4471x"},
	{"--password", "tool login --user ada --password plumHarbour4471x", "plumHarbour4471x"},
	{"--password=", "tool login --password=plumHarbour4471x", "plumHarbour4471x"},
	{"--token word", "tool login --token 9f86d081884c7d659a2f", "9f86d081884c7d659a2f"},
	{"basic", "Authorization: Basic YWRhOnBsdW1IYXJib3VyNDQ3MQ==", "YWRhOnBsdW1IYXJib3VyNDQ3MQ"},
	{"bearer", "curl -H 'Authorization: Bearer 9f86d081884c7d659a2feaa0c55ad015' https://x.example.org", "9f86d081884c7d659a2feaa0c55ad015"},
	{"x-api-key", "X-Api-Key: 9f86d081884c7d659a2feaa0c55ad015", "9f86d081884c7d659a2feaa0c55ad015"},
	{"url login", "postgres://ada:plumHarbour4471x@db.example.org/shop", "plumHarbour4471x"},
	{"url login word", "postgres://ada:sunflower@db.example.org/shop", "sunflower"},
	{"url with @ in it", "postgres://ada:plum@Harbour4471x@db.example.org/shop", "Harbour4471x"},
	{"url token as user", "https://9f86d081884c7d659a2feaa0c55ad015@git.example.org/ada/shop.git", "9f86d081884c7d659a2feaa0c55ad015"},
	{"url query", "https://api.example.org/v1?api_key=9f86d081884c7d659a2feaa0c55ad015", "9f86d081884c7d659a2feaa0c55ad015"},
	{"slack hook", "https://hooks.slack.com/" + "services/T0000FAKE/B0000FAKE/fakefakefake1234fakefake", "fakefakefake1234fakefake"},
	{"slash login", "Admin login: admin / plumHarbour4471x", "plumHarbour4471x"},
	{"login only", "Login on staging: ada@example.org / plumHarbour4471x", "plumHarbour4471x"},
	{"credentials", "Credentials: ada / plumHarbour4471x", "plumHarbour4471x"},
	{"user:pass", "Staging is ada:plumHarbour4471x", "plumHarbour4471x"},
	{"no word", "- staging: plumHarbour4471x!", "plumHarbour4471x"},
	{"two lines colon", "The password of staging:\nplumHarbour4471x", "plumHarbour4471x"},
	{"two lines word", "The password of staging:\nsunflower", "sunflower"},
	{"two lines list", "- Password:\n  - plumHarbour4471x", "plumHarbour4471x"},
	{"heading", "## Password of staging\n\nplumHarbour4471x", "plumHarbour4471x"},
	{"heading user", "## Staging login\n\n- ada\n- plumHarbour4471x", "plumHarbour4471x"},
	{"blank line", "Password:\n\nplumHarbour4471x", "plumHarbour4471x"},
	{"fence after", "The password:\n" + fence + "\nplumHarbour4471x\n" + fence, "plumHarbour4471x"},
	{"wrapped", "The password for the staging server is\nplumHarbour4471x and it never changes", "plumHarbour4471x"},
	{"table", "| Server | User | Password |\n|---|---|---|\n| staging | ada | plumHarbour4471x |", "plumHarbour4471x"},
	{"table PW", "| Server | User | PW |\n|---|---|---|\n| staging | ada | plumHarbour4471x |", "plumHarbour4471x"},
	{"table rows", "| Server | staging |\n|---|---|\n| User | ada |\n| Password | plumHarbour4471x |", "plumHarbour4471x"},
	{"table login", "| System | Login | Code |\n|---|---|---|\n| till | ada | plumHarbour4471x |", "plumHarbour4471x"},
	{"csv", "server,user,password\nstaging,ada,plumHarbour4471x", "plumHarbour4471x"},
	{"pw", "pw: plumHarbour4471x", "plumHarbour4471x"},
	{"pwd", "pwd plumHarbour4471x", "plumHarbour4471x"},
	{"german", "Das Passwort ist plumHarbour4471x", "plumHarbour4471x"},
	{"german kennwort", "Kennwort: plumHarbour4471x", "plumHarbour4471x"},
	{"german zugang", "Zugangsdaten: ada / plumHarbour4471x", "plumHarbour4471x"},
	{"french", "Mot de passe : plumHarbour4471x", "plumHarbour4471x"},
	{"spanish", "La contraseña es plumHarbour4471x", "plumHarbour4471x"},
	{"spanish clave", "Clave: plumHarbour4471x", "plumHarbour4471x"},
	{"turkish", "Şifre: plumHarbour4471x", "plumHarbour4471x"},
	{"arabic", "كلمة المرور: plumHarbour4471x", "plumHarbour4471x"},
	{"arabic secret", "الرقم السري: 447190", "447190"},
	{"russian", "Пароль: plumHarbour4471x", "plumHarbour4471x"},
	{"portuguese", "Senha: plumHarbour4471x", "plumHarbour4471x"},
	{"dutch", "Wachtwoord: plumHarbour4471x", "plumHarbour4471x"},
	{"polish", "Hasło: plumHarbour4471x", "plumHarbour4471x"},
	{"chinese", "密码：plumHarbour4471x", "plumHarbour4471x"},
	{"japanese", "パスワード: plumHarbour4471x", "plumHarbour4471x"},
	{"pin", "The PIN of the till is 447190", "447190"},
	{"age key", "AGE-SECRET-KEY-1QQPQZRFR7ZZ2WCVFAKEFAKEFAKEFAKEFAKE", "1QQPQZRFR7ZZ2W"},
	{"docker pat", "dckr_pat_" + "fakefake1234fakefake5678", "fakefake1234"},
	{"gitlab runner", "glrt-" + "fakefake1234fakefake5678", "fakefake1234"},
	{"sendgrid", "SG." + "fakefake1234fakefake.fakefake5678fakefake5678", "fakefake1234"},
	{"slack app", "xapp-1-" + "A000FAKE-1234567890-fakefake1234", "fakefake1234"},
	{"google oauth", "GOCSPX-" + "fakefake1234fakefake5678", "fakefake1234"},
	{"aws secret", "aws_secret_access_key = fakefake1234/fakefake5678+FAKE", "fakefake1234"},
	{"aws secret bare", "AKIA" + "FAKEFAKEFAKE1234 fakefake1234/fakefake5678+FAKEfakefake", "fakefake1234"},
	{"backticks", "Password: `plumHarbour4471x`", "plumHarbour4471x"},
	{"bold", "**Password:** plumHarbour4471x", "plumHarbour4471x"},
	{"recovery codes", "Recovery codes:\n- 4471-8890\n- 1290-7765", "1290-7765"},
	{"seed", "Seed phrase: abandon ability able about above absent absorb abstract absurd abuse access accident", "absorb"},
	{"base64 password", "cGFzc3dvcmQ6IHBsdW1IYXJib3VyNDQ3MXg=", "cGFzc3dvcmQ6IHBsdW1"},

	// These came later. They are what the words of the owner of this measure ask for, in forms that the 91 do not have.
	{"key without an end", "The key:\n-----BEGIN OPENSSH PRIVATE KEY-----\n" + keyBody + "\nAnd then the shop started.", "QyNTUxOQAAACBmYWtl"},
	{"key in a quote", "> -----BEGIN EC PRIVATE KEY-----\n> fakefakefakefakefakefakefakefake\n> -----END EC PRIVATE KEY-----", "fakefakefake"},
	{"putty", "PuTTY-User-Key-File-3: ssh-ed25519\nEncryption: none\nPrivate-Lines: 1\nfakefakefakefakefakefake\nPrivate-MAC: 00", "fakefakefake"},
	{"command with a word", "sshpass -p sunflower ssh ada@10.0.0.4", "sunflower"},
	{"curl with a word", "curl -u ada:sunflower https://shop.example.org", "sunflower"},
	{"mysql with a word", "mysql -uroot -psunflower shop", "sunflower"},
	{"slash and a word", "Admin login: admin / sunflower", "sunflower"},
	{"token and a word", "Token: sunflower", "sunflower"},
	{"csv with semicolons", "Server;Benutzer;Kennwort\nstaging;ada;sunflower", "sunflower"},
	{"table with a word", "| Server | User | Password |\n|---|---|---|\n| staging | ada | sunflower |", "sunflower"},
	{"german key", "Der Schlüssel der Kasse: kl9Wq2xZ", "kl9Wq2xZ"},
	{"german code", "Türcode: 4471#", "4471"},
	{"german access", "Zugang zum Router: admin / Regenbogen", "Regenbogen"},
	{"turkish login", "Giriş: admin / ayçiçeği", "ayçiçeği"},
	{"turkish key", "Anahtar: kl9Wq2xZ", "kl9Wq2xZ"},
	{"arabic key", "المفتاح: kl9Wq2xZ", "kl9Wq2xZ"},
	{"arabic login", "الدخول: admin / kl9Wq2xZ", "kl9Wq2xZ"},
	{"arabic below", "كلمة السر:\nkl9Wq2xZ", "kl9Wq2xZ"},
	{"german below", "Kennwort vom Server\n\nRegenbogen", "Regenbogen"},
	{"bold name, value below", "**Passphrase**\n\nsunflower", "sunflower"},
	{"numbered", "1. Login: ada\n2. Password: sunflower", "sunflower"},
	{"wifi", "WLAN key: sunflower-roof", "sunflower-roof"},
	{"seed below", "Recovery phrase\n\nabandon ability able about above absent absorb abstract absurd abuse access accident", "absorb"},
	{"telegram", "The bot is 1234567890:" + "AAFakefakefakefakefakefakefakefake-12", "AAFakefake"},
	{"signed link", "https://files.example.org/a.zip?X-Amz-Signature=9f86d081884c7d659a2f", "9f86d081884c7d659a2f"},
	{"stripe", "sk_live_" + "fakefake1234fakefake", "fakefake1234"},
	{"jwt", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJhZGEifQ.fakefakefake", "eyJzdWIi"},
	{"windows line ends", "Password:\r\n\r\nsunflower\r\n", "sunflower"},
	// Written when the measure was done, to see how it does on what it has never seen: 23 of 24.
	{"unseen 1", "The wifi in the shed is Marrow!Pickle77", "Marrow!Pickle77"},
	{"unseen 2", "Login for the club page\nuser: gardener\npw  Marrow-Pickle-77", "Marrow-Pickle-77"},
	{"unseen 3", "| Service | User | Password |\n|---|---|---|\n| mail | club | Marrow-77 |", "Marrow-77"},
	{"unseen 4", "the admin password is still marrowpickle", "marrowpickle"},
	{"unseen 5", "export DB_PASS=marrow77", "marrow77"},
	{"unseen 6", "mysql -u root -pMarrow77 planner", "Marrow77"},
	{"unseen 7", "curl -u club:Marrow77 https://example.org", "Marrow77"},
	{"unseen 8", "Kennwort lautet Kürbis77", "Kürbis77"},
	{"unseen 9", "Zugangsdaten:\n\nclub / Kürbis77", "Kürbis77"},
	{"unseen 10", "şifre kabak77", "kabak77"},
	{"unseen 11", "كلمة المرور: قرع٧٧", "قرع٧٧"},
	{"unseen 12", "PIN of the shed: 4417", "4417"},
	{"unseen 13", "door code 4417#", "4417"},
	{"unseen 14", "2FA backup codes:\n1234-5678\n8765-4321", "8765-4321"},
	{"unseen 15", "DATABASE_URL=postgres://club:Marrow77@db/planner", "Marrow77"},
	{"unseen 16", "Authorization: Basic Y2x1YjpNYXJyb3c3Nw==", "Y2x1YjpNYXJyb3c3Nw"},
	{"unseen 17", "\"apiKey\": \"q8Zr1LmT0vXc7Bn4\"", "q8Zr1LmT0vXc7Bn4"},
	{"unseen 18", "q8Zr1LmT0vXc7Bn4Kp2Wd9", "q8Zr1LmT0vXc7Bn4Kp2Wd9"},
	{"unseen 19", "hook: https://hooks.example.org/services/T0AB12CD3/B0EF45GH6/q8Zr1LmT0vXc7Bn4", "q8Zr1LmT0vXc7Bn4"},
	{"unseen 20", "passphrase of the backup = seven marrows in a row", "seven marrows"},
	{"unseen 21", "seed phrase: marrow pickle bean leek carrot onion garlic chive radish turnip swede kale", "garlic chive"},
	{"unseen 22", "The master password (don't lose it!): Marrow 77", "Marrow 77"},
	{"unseen 23", "root's pw was changed to Marrow77 last week", "Marrow77"},
	{"unseen 24", "username,password\nclub,Marrow77", "Marrow77"},
	// Beside the names of what a machine makes up only what looks like a value counts, and that still does.
	{"table rows and a word", "| Password | sunflower |\n| Server | staging |", "sunflower"},
	{"table with a key", "| Service | Access token | Since |\n|---|---|---|\n| mail | q8Zr1LmT | May |", "q8Zr1LmT"},
	{"table with a key in a row", "| Host | mail |\n|---|---|\n| API key | q8-Zr1Lm |", "q8-Zr1Lm"},
	{"key of a word and a number", "The key of the shed is tulip-4471", "tulip-4471"},
	{"secret of a short sum", "CLIENT_SECRET=9f86d081 # of the shop", "9f86d081"},
	{"secret of a word", "CLIENT_SECRET=sunflower # of the shop", "sunflower"},
	{"token in a sentence", "The access token is k7Rt9x for now", "k7Rt9x"},
	{"keys in a list", "API keys:\n- mail k7Rt9x\n- maps pQ4z8W", "pQ4z8W"},
	{"key of two letters, a number and two letters", "keys: Zr81mm, Kp02xx", "Zr81mm"},
	{"csv with a key", "service,key\nmaps,Zr81mm", "Zr81mm"},
	{"arabic key of a service", "مفتاح الخدمة: Zr81mm", "Zr81mm"},
	{"secret of a machine and a sign", "secret = xK9!pq", "xK9!pq"},
	{"table with a number for a key", "| Name | Token | Note |\n|---|---|---|\n| ci | 48812233 | old |", "48812233"},
	{"fresh 1", "| Dienst | Schlüssel |\n|---|---|\n| Karte | Wq7-kL2p |", "Wq7-kL2p"},
	{"fresh 2", "The token for the map is tk_7Hq2 and lives in the vault", "tk_7Hq2"},
	{"fresh 3", "key=Zr81mm", "Zr81mm"},
	{"fresh 4", "keys: Zr81mm, Kp02xx", "Zr81mm"},
	{"fresh 5", "tokens\n- a7f3k9\n- b2c8d1", "b2c8d1"},
	{"fresh 6", "Signing key (old): Hh7_9kQz", "Hh7_9kQz"},
	{"fresh 7", "export MAPS_KEY=orchard", "orchard"},
	{"fresh 8", "maps_token: 48812233", "48812233"},
	{"fresh 9", "| API key | 77120984 |", "77120984"},
	{"fresh 10", "| Name | Token | Note |\n|---|---|---|\n| ci | 48812233 | old |", "48812233"},
	{"fresh 11", "secret = xK9!pq", "xK9!pq"},
	{"fresh 12", "client id: shop, client secret: 5tG8hh", "5tG8hh"},
	{"fresh 13", "The refresh token was 8fjJ2k yesterday", "8fjJ2k"},
	{"fresh 14", "service,key\nmaps,Zr81mm", "Zr81mm"},
	{"fresh 15", "access token - 5tG8hh", "5tG8hh"},
	{"fresh 16", "Deploy key → 5tG8hh", "5tG8hh"},
	{"fresh 17", "مفتاح الخدمة: Zr81mm", "Zr81mm"},
	{"fresh 18", "anahtar: Zr81mm", "Zr81mm"},
	{"fresh 19", "Wifi: ladybird77", "ladybird77"},
	{"fresh 20", "login grace, code ladybird-4471", "ladybird-4471"},
	{"fresh 21", "| Login | grace / ladybird |", "ladybird"},
	{"fresh 22", "The api token, 5tG8hh, is in the vault", "5tG8hh"},
	{"fresh 23", "X-Auth-Token: 5tG8hh2k", "5tG8hh2k"},
	{"fresh 24", "key 1: Zr81mm\nkey 2: Kp02xx", "Kp02xx"},
	{"row with a token", "| Host | mail | old |\n|---|---|---|\n| Token | Zr81mm | old |", "Zr81mm"},
	{"row with a password further on", "| Host | mail | old |\n|---|---|---|\n| Password | staging | plum44 |", "plum44"},
	{"row with a password of a word", "| Host | mail |\n|---|---|\n| User | ada |\n| Password | sunflower |", "sunflower"},
	{"row with a word in German", "| Rechner | Post |\n|---|---|\n| Kennwort | Regenbogen |", "Regenbogen"},
	{"a key in a setting beside others", "ACCESS_TOKEN_TTL=3600\nACCESS_TOKEN_SECRET=plum4471\nAPI_KEY_HEADER=X-Shop-Key", "plum4471"},
	{"a key in the setting of its prefix", "API_KEY_PREFIX=shop_9f86d081884c7d659a2f", "9f86d081884c7d659a2f"},
	{"a key in a route", "- `GET /v1/keys?api_key=9f86d081884c7d659a2f` gives them", "9f86d081884c7d659a2f"},
	{"wifi of a word and a number", "The wifi upstairs is marrow77 since May", "marrow77"},
	{"wifi in a sentence", "Upstairs the wifi is Sun+Flower+44 since May", "Sun+Flower+44"},
	{"wifi with a plus", "The wifi of the shop: Sun+Flower+44", "Sun+Flower+44"},
}

// whatIsLeft is a text without the lines that are held back.
func whatIsLeft(text string) string {
	var left []string
	held := Held(text)
	for i, l := range strings.Split(text, "\n") {
		if !slices.Contains(held, i+1) {
			left = append(left, l)
		}
	}
	return strings.Join(left, "\n")
}

// Each form is held back in the middle of a page of notes.
func TestEachFormOfASecretIsHeldBack(t *testing.T) {
	through := 0
	for _, one := range written {
		text := "# Notes\n\nThe shop runs on two machines.\n\n" + one.text + "\n\n- Decided: prices in cents.\n"
		if left := whatIsLeft(text); strings.Contains(left, one.secret) {
			t.Errorf("%s comes in: %q", one.name, one.text)
			through++
		} else if !strings.Contains(left, "two machines") || !strings.Contains(left, "prices in cents") {
			t.Errorf("%s takes its neighbours along: %q", one.name, left)
		}
	}
	t.Logf("%d of %d forms are held back", len(written)-through, len(written))
}

// The other side: how many harmless lines of notes are held back. The notes are made up, and look like those that a lead writes.
// The documents of this repository are the second sample: they speak of keys, tokens and passwords all the time.
func TestFewHarmlessLinesAreHeldBack(t *testing.T) {
	for _, sample := range []struct {
		name string
		at   []string
		most float64 // in a hundred
	}{
		{"made-up notes", []string{"testdata/*.md"}, 1.5},
		{"the documents of this repository", []string{"../../*.md", "../../docs/*.md", "../../docs/adr/*.md"}, 3},
	} {
		held, all := 0, 0
		for _, at := range sample.at {
			files, _ := filepath.Glob(at)
			for _, name := range files {
				b, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				lines := strings.Split(string(b), "\n")
				for _, l := range lines {
					if strings.TrimSpace(l) != "" {
						all++
					}
				}
				for _, n := range Held(string(b)) {
					held++
					t.Logf("%s:%d %.170s", filepath.Base(name), n, lines[n-1])
				}
			}
		}
		part := 100 * float64(held) / float64(max(all, 1))
		t.Logf("%s: %d of %d lines are held back, %.1f %%", sample.name, held, all, part)
		if all < 150 || part >= sample.most {
			t.Errorf("%s: %.1f %% of %d harmless lines are held back", sample.name, part, all)
		}
	}
}

// A line that names a kind of secret and holds no value needs nobody's hand. The same line with a value is held back.
func TestALineThatOnlyNamesAKeyComesIn(t *testing.T) {
	for _, c := range []struct{ names, holds string }{
		{"ACCESS_TOKEN_TTL=3600", "ACCESS_TOKEN=9f86d081884c7d659a2f"},
		{"REFRESH_TOKEN_LIFETIME_SECONDS=2592000", "REFRESH_TOKEN=9f86d081884c7d659a2f"},
		{"API_KEY_HEADER=X-Shop-Key", "API_KEY=plum4471"},
		{"SIGNING_KEY_PATH=/run/secrets/signing", "SIGNING_KEY=plum4471"},
		{"LOGIN_ATTEMPTS=5000", "LOGIN=ada/plum4471"},
		{"- access_token_ttl: 3600, refresh_token_ttl: 2592000", "- access_token: plum4471, refresh_token_ttl: 2592000"},
		{"- `POST /v1/licences/{key}/check`: 200 with an access token, 404 without", "- `POST /v1/licences/check` with the access token plum4471"},
		{"| access token | ES256 | 15 min |", "| access token | plum4471 | 15 min |"},
		{"| keys | 1e6 | 5/min |", "| key | 9f86d081884c7d659a2f | 5/min |"},
		{"load = keys · 1.5 + tokens / 4096", "key = 9f86d081884c7d659a2f"},
	} {
		if held := Held(c.names); len(held) > 0 {
			t.Errorf("it only names one, and is held back: %s", c.names)
		}
		if held := Held(c.holds); len(held) == 0 {
			t.Errorf("it holds one, and comes in: %s", c.holds)
		}
	}
}

func TestABlockEndsWhereItsTextGoesOn(t *testing.T) {
	text := "-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEAfake\n\nThen we went on with the shop.\n- And the list."
	if left := whatIsLeft(text); !strings.Contains(left, "Then we went on") || strings.Contains(left, "MIIE") {
		t.Errorf("left is %q", left)
	}
}

// The quick look at a line misses none of the names that the patterns know: each piece of them, alone and beside each other one.
func TestTheQuickLookMissesNoName(t *testing.T) {
	var pieces []string
	for _, p := range []string{sureName.String(), sure.String(), maybeName.String()} {
		pieces = append(pieces, regexp.MustCompile(`[\pL\pM]{2,}`).FindAllString(strings.NewReplacer(`\pL`, " ", `\pM`, " ", `\pN`, " ", `\w`, " ", `\b`, " ").Replace(p), -1)...)
	}
	slices.Sort(pieces)
	pieces = slices.Compact(pieces)
	missed := map[string]bool{}
	look := func(text string) {
		if !couldBeNamed(text) && (sureName.MatchString(text) || sure.MatchString(text) || maybeName.MatchString(text)) {
			missed[text] = true
		}
	}
	for _, x := range pieces {
		look(x)
		for _, y := range pieces {
			look(x + " " + y)
			look(x + y)
		}
	}
	if len(missed) > 0 || len(pieces) < 150 {
		var least []string // those without a shorter one in them
		for _, x := range slices.Sorted(maps.Keys(missed)) {
			if !slices.ContainsFunc(slices.Collect(maps.Keys(missed)), func(y string) bool { return x != y && strings.Contains(x, y) }) {
				least = append(least, x)
			}
		}
		t.Errorf("of %d pieces it misses %d, by these: %q", len(pieces), len(missed), least)
	}
}

// All that one person may bring at once is looked through in the time that a person waits for a page. What the processors work for
// it counts, and not the clock: that says 4 seconds on a computer without other work, and 27 beside twenty such tests.
func TestManyNotesAreLookedThroughQuickly(t *testing.T) {
	b, err := os.ReadFile("testdata/notes-sheet.md")
	if err != nil {
		t.Fatal(err)
	}
	works := func() time.Duration {
		var all syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &all); err != nil {
			t.Fatal(err)
		}
		return time.Duration(all.Utime.Nano() + all.Stime.Nano())
	}
	size := 2 * ofOneLine
	for name, text := range map[string]string{"notes": strings.Repeat(string(b), size/len(b)), "one line": strings.Repeat("the key of the token ", size/21)} {
		before, begun := works(), time.Now()
		Held(text)
		took, clock := works()-before, time.Since(begun)
		t.Logf("%s of %d KB took %s of work, %s by the clock", name, size>>10, took, clock)
		if took > manyNotesTake {
			t.Errorf("%s of %d KB took too long", name, size>>10)
		}
	}
}

func TestTheNameOfAFile(t *testing.T) {
	for name, held := range map[string]bool{
		"notes/password hunter2x.md": true, "pw-hunter2x.txt": true, "sk_live_" + "fakefake1234fakefake.md": true, "Kennwort Regenbogen/a.md": true, "a/q8Zr1LmT0vXc7Bn4Kp2Wd9.md": true,
		"notes/one.md": false, "keyboard-layout.md": false, "2026-12-31-meeting.md": false, "docs/adr/0042-what-is-known.md": false,
		"~/.claude/projects/-home-ada-work-shop4471902/memory/tills.md": false, "~/.claude/projects/-home-ada-password-hunter2/memory/a.md": true,
	} {
		if CouldName(name) != held {
			t.Errorf("%q is held back: %v", name, !held)
		}
	}
}
