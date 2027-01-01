package steps

import (
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// All keys here are made up.
const (
	aToken    = "ghx_7Qm2VtR9sLw4KpZ8aBcD1eFgH5jN0uXy"
	aPassword = "tr!cky/pa$$ w@rd+42%"
	aBody     = "b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW\nQyNTUxOQAAACDmadeupmadeupmadeupmadeupmadeupmadeupmadeupma0000000012345\nQvXyZ9k3Lm7Rt2WnBc5DfGh8JpSs4TuVa6EeYi1OoPl0KjHgFdSaZxCvBnMqWeRtYuIoPa"
	aPEM      = "-----BEGIN OPENSSH PRIVATE KEY-----\n" + aBody + "\n-----END OPENSSH PRIVATE KEY-----\n"
	aConfig   = `apiVersion: v1
kind: Config
clusters:
- name: shop-cluster
  cluster:
    server: https://cluster.example:6443
    certificate-authority-data: Y2VydGlmaWNhdGU=
contexts:
- name: shop
  context: {cluster: shop-cluster, user: deployer}
users:
- name: deployer
  user:
    token: eyJhbGciOiJSUzI1NiIsImtpZCI6Im1hZGUtdXAifQ.c2VjcmV0LW1hZGUtdXA.Zm9vYmFyYmF6cXV4
`
)

// through is what is left of a text, written in pieces of random sizes.
func through(t *testing.T, text string, all ...string) string {
	t.Helper()
	var out strings.Builder
	var some [][]byte
	for _, one := range all {
		some = append(some, []byte(one))
	}
	c, err := Covers(&out, 1<<20, some...)
	if err != nil {
		t.Fatal(err)
	}
	for text != "" {
		n := min(1+rand.IntN(40), len(text))
		if _, err := c.Write([]byte(text[:n])); err != nil {
			t.Fatal(err)
		}
		text = text[n:]
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// leaks says which piece of a secret text stands in another one, "" for none. It looks as somebody would who wants it:
// without line ends and blanks.
func leaks(form, out string) string {
	bare := func(s string) string { return strings.Join(strings.Fields(s), "") }
	form, out = bare(form), bare(out)
	for i := 0; i+stretch <= len(form); i++ {
		if strings.Contains(out, form[i:i+stretch]) {
			return form[i : i+stretch]
		}
	}
	return ""
}

func TestAKeyIsCoveredInEachForm(t *testing.T) {
	folded := func(s string, n int) string {
		var b strings.Builder
		for i := 0; i < len(s); i += n {
			b.WriteString(s[i:min(i+n, len(s))] + "\n")
		}
		return b.String()
	}
	for name, key := range map[string]string{"a token": aToken, "a password": aPassword} {
		named, inner := b64("deploy:"+key), b64("me:"+key)
		file := `{"auths":{"registry.example":{"auth":"` + inner + `"}}}`
		begins := strings.Index(file, inner)
		twice := b64(file)
		for form, is := range map[string]struct{ before, text, after string }{
			"as it is":              {text: key},
			"base64":                {text: b64(key)},
			"base64 with its name":  {before: named[:10], text: named[10:]},
			"base64 twice":          {before: twice[:(begins+4)*4/3+2], text: twice[(begins+4)*4/3+2 : (begins+len(inner)-4)*4/3], after: twice[(begins+len(inner)-4)*4/3:]},
			"base64 for addresses":  {text: base64.RawURLEncoding.EncodeToString([]byte(key))},
			"hex":                   {text: hex.EncodeToString([]byte(key))},
			"hex in capitals":       {text: strings.ToUpper(hex.EncodeToString([]byte(key)))},
			"hex with colons":       {text: strings.ReplaceAll(fmt.Sprintf("% x", key), " ", ":")},
			"quoted":                {before: "x=", text: fmt.Sprintf("%+q", key)},
			"in an address":         {before: "https://me:", text: url.QueryEscape(key), after: "@registry.example/v2/"},
			"in a path":             {before: "https://registry.example/", text: url.PathEscape(key), after: "/x"},
			"cut by the line's end": {text: key[:len(key)/2] + "\n" + key[len(key)/2:]},
			"folded":                {text: folded(b64(key), 9)},
			"with blanks":           {text: strings.Join(strings.Split(key, ""), " ")},
			"in capitals":           {text: strings.ToUpper(key)},
			"coloured in between":   {text: key[:5] + "\x1b[31m" + key[5:9] + "\x1b[0m" + key[9:]},
			"with a dash":           {text: strings.Join(strings.Split(strings.ReplaceAll(key, " ", ""), ""), "-")},
		} {
			t.Run(name+" "+form, func(t *testing.T) {
				for range 20 {
					out := through(t, "before it\n"+is.before+is.text+is.after+"\nbehind it\n", key)
					if piece := leaks(strings.NewReplacer("\x1b[31m", "", "\x1b[0m", "").Replace(is.text), out); piece != "" {
						t.Fatalf("%q of it is there:\n%s", piece, out)
					}
					if !strings.Contains(out, covered) || !strings.HasPrefix(out, "before it\n") || !strings.HasSuffix(out, "\nbehind it\n") {
						t.Fatalf("around it something else is missing:\n%s", out)
					}
				}
			})
		}
	}
}

func TestAKeyWithAStructure(t *testing.T) {
	token := strings.TrimSpace(aConfig[strings.LastIndex(aConfig, "token: ")+7:])
	out := through(t, "Error: Kubernetes cluster unreachable: Get \"https://cluster.example:6443/version\": deployer of shop-cluster, context shop\n"+
		"token "+token+"\n"+b64(aConfig)+"\n"+aConfig, aConfig)
	for _, text := range []string{token, b64(aConfig)} {
		if piece := leaks(text, out); piece != "" {
			t.Errorf("%q is there:\n%s", piece, out)
		}
	}
	for _, line := range []string{"Error: Kubernetes cluster unreachable: Get \"https://cluster.example:6443/version\": deployer of shop-cluster, context shop\n", "    server: https://cluster.example:6443\n", "kind: Config\n"} {
		if !strings.Contains(out, line) {
			t.Errorf("%q cannot be read any more:\n%s", line, out)
		}
	}

	body := strings.ReplaceAll(aBody, "\n", "")
	out = through(t, aPEM+"\n1: "+body[:50]+"\n2: "+body[50:101]+"\n"+b64(aPEM)+"\n-----BEGIN OPENSSH PRIVATE KEY-----", aPEM)
	if piece := leaks(body, out) + leaks(b64(aPEM), out); piece != "" {
		t.Errorf("%q is there:\n%s", piece, out)
	}
	if !strings.Contains(out, "BEGIN OPENSSH PRIVATE KEY") {
		t.Errorf("what is in each such file cannot be read:\n%s", out)
	}

	// The last line of a file ends with one = as often as not, and somebody prints that line alone.
	const last = "Kq7Zt3Lw9Xb2Vn5Mc8Rj4Hs6Gd1Fp0Ya"
	padded := strings.Replace(aPEM, "\n-----END", "\n"+last+"=\n-----END", 1)
	if out = through(t, "tail: "+last+"=\n", padded); leaks(last, out) != "" {
		t.Errorf("the last line of a key: %s", out)
	}
	if err := Fits([]byte("-----BEGIN KEY-----\n" + last + "=\n-----END KEY-----\n")); err != nil {
		t.Error(err)
	}

	account := `{"type":"service_account","project_id":"shop","private_key":"` + strings.ReplaceAll(aPEM, "\n", `\n`) + `","token_uri":"https://oauth.example/token"}`
	if out = through(t, "Uses https://oauth.example/token of shop\n"+aPEM+account, account); leaks(body, out) != "" || !strings.Contains(out, "Uses https://oauth.example/token of shop") {
		t.Errorf("a file of an account:\n%s", out)
	}
}

func TestAShortKeyIsRefused(t *testing.T) {
	for _, key := range []string{"", "abc", "1234567", "user: ada\npassword: short\n"} {
		if Fits([]byte(key)) == nil {
			t.Errorf("%q fits", key)
		}
	}
	for _, key := range []string{aToken, aPassword, aPEM, aConfig, "correct horse battery staple", "!!??$$%%&&"} {
		if err := Fits([]byte(key)); err != nil {
			t.Errorf("%q: %v", key, err)
		}
	}
	if out := through(t, "it is !!??$$%%&& there", "!!??$$%%&&"); out != "it is ••• there" {
		t.Errorf("a key without a letter: %q", out)
	}
}

func TestWhatIsNoKeyStays(t *testing.T) {
	text := "Release \"shop\" has been upgraded. Happy Helming!\nLAST DEPLOYED: Thu Dec 31 12:15:03 2026\nsha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08\n" + strings.Repeat("-", 3*widest) + "\nü, 日本, end"
	if out := through(t, text, aToken, aPEM, aConfig); out != text {
		t.Errorf("%q", out)
	}
	c, _ := Covers(&strings.Builder{}, 10, []byte(aToken))
	for range 1000 {
		if _, err := c.Write([]byte("much more than ten bytes")); err != nil {
			t.Fatal(err)
		}
	}
	if n := c.(*cover).wrote; n > 100 {
		t.Errorf("it kept %d bytes", n)
	}
}

const (
	aSecret  = "Kq7Zt3Lw9Xb2Vn5Mc8Rj" // letters and digits alone
	fewWords = "x7!kQ#9z$%&"          // 11 signs, and 6 of them letters or digits
	manySign = "k@9(Tz!4:Rm)2*"       // some of them are written in another way in an address
)

// Each of them is a key as people have them, and something that a program prints of it.
func TestWhatIsSecretInAKeyIsCovered(t *testing.T) {
	folded := func(s string, n int) (out string) {
		for i := 0; i < len(s); i += n {
			out += s[i:min(i+n, len(s))] + "\n"
		}
		return out
	}
	numbered := func(s string) (out string) {
		for i, line := range strings.Split(strings.TrimSpace(s), "\n") {
			out += fmt.Sprintf("%6d\t%s\n", i+1, line)
		}
		return out
	}
	dumped := func(s string) (out string) { // as xxd does it
		for i := 0; i < len(s); i += 16 {
			part := s[i:min(i+16, len(s))]
			out += fmt.Sprintf("%08x: % -47x  %s\n", i, part, part)
		}
		return out
	}
	each := func(form string) (out string) {
		for _, b := range []byte(aToken) {
			out += fmt.Sprintf(form, b)
		}
		return out
	}
	backwards := []byte(aToken)
	slices.Reverse(backwards)
	inScript := strings.NewReplacer("%28", "(", "%29", ")", "%21", "!", "%2A", "*", "%27", "'").Replace(url.QueryEscape(manySign))
	inJSON, _ := json.Marshal(aPEM)
	settings := "DATABASE_URL=postgres://app:" + aSecret + "@db.example/shop\nMAIL_TOKEN=made-up-0123456789ab\n"
	for _, c := range []struct{ name, key, printed, secret string }{
		{"an address in a file of settings", settings, "connecting to postgres://app:" + aSecret + "@db.example/shop", aSecret},
		{"the password of that address alone", settings, "password " + aSecret, aSecret},
		{"a webhook", `{"url":"https://hooks.example/services/T0/B0/` + aSecret + `","token":"made-up-0123456789ab"}`, "POST https://hooks.example/services/T0/B0/" + aSecret + " 404", aSecret},
		{"a webhook whose host is the secret", "https://" + strings.ToLower(aSecret) + ".hooks.example/run", "no route to " + strings.ToLower(aSecret) + ".hooks.example", strings.ToLower(aSecret)},
		{"the token in an address without a password", "https://" + aSecret + "@git.example/shop.git", "bad credentials: " + aSecret, aSecret},
		{"a password in the server of a cluster", "kind: Config\nclusters:\n- cluster:\n    server: https://admin:" + aSecret + "@cluster.example\nusers:\n- user:\n    token: made-up-0123456789ab\n", "Get https://admin:" + aSecret + "@cluster.example: refused", aSecret},
		{"a token in braces", "kind: Config\nusers:\n- name: ada\n  user: {token: " + aSecret + "}\n", "token " + aSecret, aSecret},
		{"a password with a slash in an address", "https://me:ab/" + aSecret + "@git.example/x", "password ab/" + aSecret, aSecret},
		{"a password with few letters behind a name", "deploy-robot:" + fewWords, "login with " + fewWords + " failed", fewWords},
		{"the same as docker keeps it", `{"auths":{"registry.example":{"auth":"` + b64("deploy-robot:"+fewWords) + `"}}}`, "login with " + fewWords + " failed", fewWords},
		{"the same as curl keeps it", "user = \"deploy-robot:" + fewWords + "\"\nurl = \"https://registry.example\"\n", "login with " + fewWords + " failed", fewWords},
		{"the same without a blank", "user:" + fewWords + "\ntoken: made-up-0123456789ab\n", "login with " + fewWords + " failed", fewWords},
		{"the same in an address", "https://deploy-robot:" + fewWords + "@registry.example", "login with " + fewWords + " failed", fewWords},
		{"the same in base64", "deploy-robot:" + fewWords, "password " + b64(fewWords), b64(fewWords)[:14]},
		{"a password in an address as a browser writes it", manySign, "https://me:" + inScript + "@registry.example", inScript},
		{"and as Go does", manySign, "https://me:" + url.QueryEscape(manySign) + "@registry.example", url.QueryEscape(manySign)},
		{"a private key in JSON", aPEM, "body " + string(inJSON), strings.Split(aBody, "\n")[2]},
		{"a private key with line numbers", aPEM, numbered(aPEM), strings.ReplaceAll(aBody, "\n", "")[:60]},
		{"a token cut in four, with line numbers", aToken, numbered(folded(aToken, 4)), aToken[:4]},
		{"base64 cut in four, with line numbers", aToken, numbered(folded(b64(aToken), 4)), b64(aToken)[4:8]},
		{"a dump", aToken, dumped(aToken), aToken},
		{"the hex of a dump", aToken, dumped(aToken), "67 68 78 5f"},
		{"hex as in C", aToken, each("0x%02x, "), "0x67, 0x68, 0x78"},
		{"decimal numbers", aToken, each("%d "), "103 104 120"},
		{"backwards", aToken, string(backwards), string(backwards[:8])},
		{"what stands behind base64 without its end", base64.RawURLEncoding.EncodeToString([]byte("robot:" + aSecret)), "as robot with " + aSecret, aSecret},
		{"a number in JSON", `{"password":84729103655,"token":"made-up-0123456789ab"}`, "password 84729103655", "84729103655"},
	} {
		t.Run(c.name, func(t *testing.T) {
			for range 20 {
				out := through(t, "before it\n"+c.printed+"\n", c.key)
				if strings.Contains(strings.Join(strings.Fields(out), " "), c.secret) || len(c.secret) >= stretch && leaks(c.secret, out) != "" {
					t.Fatalf("it is there:\n%s", out)
				}
				if !strings.HasPrefix(out, "before it\n") {
					t.Fatalf("something else is missing:\n%s", out)
				}
			}
		})
	}
}

func TestAPasswordOfAnySignsIsCovered(t *testing.T) {
	const signs = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!#$%&()*+,-./:;<=>?@[]^_{|}~"
	for range 1000 {
		b := make([]byte, 8+rand.IntN(17))
		for i := range b {
			b[i] = signs[rand.IntN(len(signs))]
		}
		p := string(b)
		for _, text := range []string{p, b64(p), hex.EncodeToString(b), url.QueryEscape(p), p[:len(p)/2] + "\n" + p[len(p)/2:]} {
			if out := through(t, "it is "+text+" there", p); leaks(text, out) != "" {
				t.Fatalf("%s as %s: %s", p, text, out)
			}
		}
		for _, key := range []string{"deploy-robot:" + p, "https://me:" + url.PathEscape(p) + "@git.example/x"} {
			if out := through(t, "it is "+p+" there", key); leaks(p, out) != "" {
				t.Fatalf("%s of %s: %s", p, key, out)
			}
		}
	}
}

// A part of a key with fewer than eight signs is a word.
func TestAShortPartIsCoveredWhereItStandsAlone(t *testing.T) {
	const key = "bot:hunt3!"
	if err := Fits([]byte(key)); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"password hunt3! is wrong\n":                         "password ••• is wrong\n",
		"password=hunt3!":                                    "password=•••",
		`{"password":"hunt3!"}`:                              `{"password"•••"}`,
		"mysql -phunt3! shop":                                "mysql -p••• shop",
		"HUNT3!":                                             "•••",
		`it says hunt3\!` + "\n":                             "it says •••\n",
		"https://x:hunt3%21@db.example":                      "https://x•••@db.example",
		"https%3A%2F%2Fx%3Ahunt3%21%40db":                    "https%3A%2F%2Fx•••%40db",
		"base64 " + b64("hunt3!") + "\n":                     "base64 •••\n",
		"hex " + hex.EncodeToString([]byte("hunt3!")) + "\n": "hex •••\n",
		"robots, a both and xhunt3! stay\n":                  "robots, a both and xhunt3! stay\n",
	} {
		for range 20 {
			if out := through(t, text, key); out != want {
				t.Fatalf("%q is %q, want %q", text, out, want)
			}
		}
	}
}

// Such a part can have signs in it that end one elsewhere.
func TestAShortPartWithAnySignsIsCovered(t *testing.T) {
	for _, password := range []string{"1>!g", ":U&D", ",j=@", "a|4;", "X;&r,", "8@n(j", "&f?L"} {
		for _, key := range []string{
			"machine git.example\n  login robot\n  password " + password + "\n",
			"db.example:5432:shop:app:" + password + "\ndb2.example:5432:shop:app:made-up-0123456789ab\n",
			"host=db.example user=app password=" + password + " dbname=shop",
			"registry=https://r.example/\n//r.example/:_authToken=" + password + "\n//r.example/:username=robot\n",
			"user = \"robot:" + password + "\"\nurl = \"https://r.example\"\n",
		} {
			if Fits([]byte(key)) != nil { // refused, so no step gets it
				continue
			}
			for _, form := range []string{password, url.PathEscape(password), strings.TrimRight(b64(password), "=")} {
				if out := through(t, "it says "+form+"\n", key); strings.Contains(out, form) {
					t.Errorf("%q of %q is printed: %q", form, key, out)
				}
			}
		}
	}
}

// Of an address the host can be read, because whoever looks for a fault needs it. All else of it cannot.
func TestTheHostOfAnAddressStays(t *testing.T) {
	const key = "DATABASE_URL=postgres://app:" + aSecret + "@db.shop.example:5432/customers\nserver: https://cluster-a1b2c3d4.example:6443\nTOKEN=" + aToken + "\n"
	for text, want := range map[string]string{
		"dial tcp: lookup db.shop.example:5432: no such host\n": "dial tcp: lookup db.shop.example:5432: no such host\n",
		"as app onto /customers\n":                              "as ••• onto •••\n",
		"Get https://cluster-a1b2c3d4.example:6443/version\n":   "Get https://cluster-•••.example:6443/version\n",
	} {
		if out := through(t, text, key); out != want {
			t.Errorf("%q is %q, want %q", text, out, want)
		}
	}
}

// What is kept ends in the middle of a key, or the program does.
func TestAnEndInTheMiddleShowsNoKey(t *testing.T) {
	text := "begins " + aToken + " " + aToken + " ends"
	for most := range int64(len(text)) {
		var out strings.Builder
		c, _ := Covers(&out, most, []byte(aToken))
		_, _ = c.Write([]byte(text))
		_ = c.Close()
		if leaks(aToken, out.String()) != "" {
			t.Fatalf("after %d bytes: %s", most, out.String())
		}
	}
	for n := range len(aToken) {
		if out := through(t, "x "+aToken[:n], aToken); leaks(aToken, out) != "" {
			t.Fatalf("after %d signs: %s", n, out)
		}
	}
}

// twos is what hexdump, od and od -x show: numbers of two bytes, eight in a line, behind the address of the first.
func twos(text, address, two string) string {
	var out strings.Builder
	for i := 0; i < len(text); i += 2 {
		if i%16 == 0 {
			fmt.Fprintf(&out, "\n"+address, i)
		}
		is := int(text[i])
		if i+1 < len(text) {
			is |= int(text[i+1]) << 8
		}
		fmt.Fprintf(&out, " "+two, is)
	}
	return strings.TrimPrefix(out.String(), "\n") + "\n"
}

// asXxd is what xxd shows.
func asXxd(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); i += 16 {
		line := text[i:min(i+16, len(text))]
		var pairs []string
		for j := 0; j < len(line); j += 2 {
			pairs = append(pairs, hex.EncodeToString([]byte(line[j:min(j+2, len(line))])))
		}
		fmt.Fprintf(&out, "%08x: %-39s  %s\n", i, strings.Join(pairs, " "), line)
	}
	return out.String()
}

// What the tools print with which somebody looks at the bytes of a key, wherever in their first line it begins. Of the text
// beside the numbers only what is not of the key may stay.
func TestADumpShowsNoKey(t *testing.T) {
	for _, key := range []string{aToken, aPassword, "kP9xvQ2mZ7tLw4"} {
		for before := range 17 {
			text := strings.Repeat("=", before) + key + "\n"
			for name, shown := range map[string]string{
				"hexdump": twos(text, "%07x", "%04x"), "od": twos(text, "%07o", "%06o"), "od -x": twos(text, "%07o", "%04x"),
				"hexdump -C": hex.Dump([]byte(text)), "xxd": asXxd(text),
			} {
				out := through(t, shown, key)
				var left []string // the text in the last column, and all numbers
				numbers := ""
				for line := range strings.Lines(out) {
					line = strings.TrimSuffix(line, "\n")
					if _, column, is := strings.Cut(line, "|"); is {
						left = append(left, strings.TrimSuffix(column, "|"))
					} else if at := strings.LastIndex(line, "  "); at > 0 && name == "xxd" {
						left = append(left, line[at+2:])
					}
					if _, rest, is := strings.Cut(line, " "); is {
						numbers += rest
					}
				}
				if is := leaks(key, strings.Join(left, "")); is != "" {
					t.Errorf("%s at %d shows %q beside the numbers:\n%s", name, before, is, out)
				}
				if rest := strings.Trim(strings.ReplaceAll(strings.Join(left, ""), covered, ""), "=."); rest != "" { // also not its last signs, in a line of their own
					t.Errorf("%s at %d leaves %q beside the numbers:\n%s", name, before, rest, out)
				}
				hexes := hex.EncodeToString([]byte(key))
				if is := leaks(hexes, numbers); is != "" {
					t.Errorf("%s at %d shows %s:\n%s", name, before, is, out)
				}
				if name == "hexdump" || name == "od" || name == "od -x" {
					if left := strings.ReplaceAll(numbers, covered, ""); len(strings.Fields(left)) > 3 && len(strings.Fields(left)) > before/2+3 {
						t.Errorf("%s at %d leaves %q", name, before, left)
					}
				}
			}
		}
	}
	// What is no key stays, with its addresses.
	other := asXxd("nothing of it is a secret at all") + hex.Dump([]byte("nor of this one"))
	if out := through(t, other, aToken); out != other {
		t.Errorf("it covers %q", out)
	}
}

func TestOtherWaysToWriteAKey(t *testing.T) {
	for _, key := range []string{aToken, "kP9xvQ2mZ7tLw4"} {
		for before := range 6 {
			form := base32.StdEncoding.EncodeToString([]byte(strings.Repeat("=", before) + key + "\n"))
			if out := through(t, form, key); leaks(form[(before*8+4)/5:(before+len(key))*8/5], out) != "" {
				t.Errorf("base32 at %d: %s", before, out)
			}
		}
		for _, big := range []string{strings.ToUpper(key), strings.ToLower(key)} {
			for name, form := range map[string]string{"hex": hex.EncodeToString([]byte(big)), "base64": b64(big)} {
				if out := through(t, form, key); leaks(form, strings.TrimSuffix(out, "=")) != "" {
					t.Errorf("%s of %s: %s", name, big, out)
				}
			}
		}
	}
	// A password with few signs, behind what sets a colour and takes it back (tput bold, tput sgr0).
	for _, text := range []string{"\x1b[1mhunter2\x1b(B\x1b[m", "\x1b(B\x1b[mhunter2\x1b(B\n", "\x1b)0hunter2 "} {
		if out := through(t, text, "bot:hunter2"); strings.Contains(out, "hunter") || !strings.Contains(out, covered) {
			t.Errorf("%q", out)
		}
	}
}
