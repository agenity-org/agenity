package connectors

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors/there"
	"github.com/agenity-org/agenity/internal/connectors/there/standin"
	"github.com/agenity-org/agenity/internal/connectors/toolstest"
)

const ofLake = "version: agenity.org/v1\nkind: connector\nid: lake\nname: Lake\nabout: Boats.\n"

// reads is a connector of this file that nobody has added yet.
func reads(t *testing.T, file string) (*Shelf, Item, error) {
	t.Helper()
	alone(t)
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	it, err := s.Read(Files{FileName: []byte(ofLake + file)}, nil, nil)
	return s, it, err
}

func nobodys(string, To) string { return "" }

// A file with nothing but an address is enough: the service says itself that it wants a sign-in, and where that is.
func TestAServiceWantsASignIn(t *testing.T) {
	at := standin.New(t)
	s, it, err := reads(t, `gives: [{kind: tools, address: "`+at.At+`"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(it.Asks) != 1 || !it.Asks[0].Implied || it.Asks[0].With != WithThere || it.Asks[0].Name != "Lake" {
		t.Fatalf("what it asks for: %+v", it.Asks)
	}
	tells, _, err := it.tells()
	if err != nil || strings.Contains(strings.ToLower(joined(tells)), "sign") || strings.Contains(joined(tells), "account") {
		t.Errorf("it tells of a sign-in that its file does not name: %s %v", joined(tells), err)
	}
	found := s.Try(t.Context(), it, nobodys)
	if len(found) != 1 || found[0].Came != WantsSignIn || found[0].Says != "It wants you to sign in." || found[0].Door == nil || "http://"+found[0].Door.Host() != at.Login {
		t.Fatalf("%+v", found)
	}
	if calls := it.Calls(); !slices.Equal(calls, []string{OriginOf(at.At)}) {
		t.Errorf("it talks with %v before anybody has said yes", calls)
	}
	if heard := at.Heard(); len(heard) > 0 {
		t.Errorf("somebody made themselves known there: %v", heard)
	}
}

func joined(all []spoken) string {
	var b strings.Builder
	for _, one := range all {
		b.WriteString(one.text + "\n")
	}
	return b.String()
}

// A service that is open, and one that says no and nothing more, are as they were.
func TestAServiceWithoutASignIn(t *testing.T) {
	open := toolstest.New(t)
	lets := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+toolstest.Key)
		open.Config.Handler.ServeHTTP(w, r)
	}))
	defer lets.Close()
	for at, came := range map[string]string{lets.URL: Works, open.URL: Fails} {
		s, it, err := reads(t, `gives: [{kind: tools, address: "`+at+`/mcp"}]`)
		if err != nil {
			t.Fatal(err)
		}
		if found := s.Try(t.Context(), it, nobodys); len(found) != 1 || found[0].Came != came || found[0].Door != nil {
			t.Errorf("%+v, want %s", found, came)
		}
	}
}

// When a sign-in cannot be had, the try says why, and not only that there is none.
func TestWhyNobodyCanSignInThere(t *testing.T) {
	at := standin.New(t)
	s, it, err := reads(t, `gives: [{kind: tools, address: "`+at.At+`", account: account}, {kind: documents, address: "https://elsewhere.example/dav", account: account}]`+"\n"+`asks: [{id: account, name: Lake, with: sign-in-there}]`)
	if err != nil {
		t.Fatal(err)
	}
	found := s.Try(t.Context(), it, nobodys)
	i := slices.IndexFunc(found, func(f Found) bool { return f.Kind == Tools })
	if found[i].Came != Fails || found[i].Says != "It wants a sign-in. Its file sends this account to more than one place." {
		t.Errorf("%+v", found[i])
	}
	at.Set(func(d *standin.Does) {
		d.Login = func(is map[string]any) { delete(is, "code_challenge_methods_supported") }
	})
	s, it, _ = reads(t, `gives: [{kind: tools, address: "`+at.At+`"}]`)
	if found := s.Try(t.Context(), it, nobodys); found[0].Came != Fails || !strings.Contains(found[0].Says, "PKCE") {
		t.Errorf("%+v", found[0])
	}
}

// What a file can say of it beforehand.
func TestAFileThatNamesASignInThere(t *testing.T) {
	const tools = `gives: [{kind: tools, address: "https://lake.example/mcp"}]` + "\n"
	for file, wrong := range map[string]string{
		tools + `asks: [{id: account, name: Lake, with: sign-in-there}]`:                                               "",
		tools + `asks: [{id: account, name: Lake, with: sign-in-there, fields: [{id: key, name: Key, secret: true}]}]`: "do not go together",
		tools + `asks: [{id: account, name: Lake, with: sign-in-over-there}]`:                                          "want fields, browser, program or sign-in-there",
		`gives: [{kind: models, form: openai, address: "https://lake.example/v1", account: account, models: {offers: {openai: "https://lake.example/v1"}}}]` + "\n" +
			`asks: [{id: account, name: Lake, with: sign-in-there}]`: "",
	} {
		_, it, err := reads(t, file)
		switch {
		case strings.Contains(file, "kind: models"):
			if err == nil {
				t.Error("models take the key of a sign-in")
			}
		case wrong != "" && (err == nil || !strings.Contains(err.Error(), wrong)):
			t.Errorf("%v, want %q", err, wrong)
		case wrong == "" && err != nil:
			t.Error(err)
		case wrong == "":
			if tells, _, err := it.tells(); err != nil || !strings.Contains(joined(tells), "For Lake you sign in where it says itself.") {
				t.Errorf("it does not tell of the sign-in: %s %v", joined(tells), err)
			}
		}
	}
}

// Nobody is sent to an address at which a cloud gives its keys, however it is written, and the network here is the network here.
func TestWhereAHostIs(t *testing.T) {
	for host, is := range map[string]there.Place{
		"93.184.216.34": there.Outside, "2606:2800:220:1::1": there.Outside,
		"127.0.0.1": there.Here, "::1": there.Here, "localhost": there.Here, "a.localhost.": there.Here, "10.1.2.3": there.Here, "192.168.1.1": there.Here, "100.64.0.1": there.Here,
		"fd12:3456::1": there.Here, "::ffff:10.1.2.3": there.Here,
		"169.254.169.254": there.Never, "fe80::1": there.Never, "fd00:ec2::254": there.Never, "0.0.0.0": there.Never, "::": there.Never, "::ffff:169.254.169.254": there.Never,
		"2130706433": there.Never, "0x7f.1": there.Never, "0177.0.0.01": there.Never, "127.1": there.Never, "100.100.100.200": there.Never, "224.0.0.1": there.Never,
	} {
		if got := where(t.Context(), host); got != is {
			t.Errorf("%s is %v, want %v", host, got, is)
		}
	}
}
