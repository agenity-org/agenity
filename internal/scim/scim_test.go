package scim

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const aUser = `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"externalId":"u-7","userName":"ben@example.com","active":true,
	"displayName":"Ben","name":{"givenName":"Ben","familyName":"Stone"},"roles":[{"value":"owner","primary":"True"}],
	"emails":[{"type":"home","value":"ben@home.example"},{"type":"work","value":"ben@example.com","primary":true}]}`

func TestAUserIsRead(t *testing.T) {
	u, err := ReadUser([]byte(aUser))
	if err != nil || u.External != "u-7" || u.UserName != "ben@example.com" || u.Called() != "Ben" || u.Mail() != "ben@example.com" || u.Off {
		t.Fatalf("a user is %+v, %v", u, err)
	}
	u, err = ReadUser([]byte(`{"USERNAME":"cem","Active":"False","emails":[{"value":"a@example.com"},{"type":"Work","value":"b@example.com"}],"name":{"givenName":"Cem","familyName":"Ay"}}`))
	if err != nil || !u.Off || u.Called() != "Cem Ay" || u.Mail() != "b@example.com" {
		t.Fatalf("names in other letters, and false as a word, are %+v, %v", u, err)
	}
	if u, err = ReadUser([]byte(`{"userName":"dan"}`)); err != nil || u.Called() != "dan" || u.Mail() != "" || u.Off {
		t.Fatalf("somebody of whom nothing else is said is %+v, %v", u, err)
	}
}

func TestWhatIsNoUser(t *testing.T) {
	for name, body := range map[string]string{
		"nothing":             ``,
		"a list":              `[]`,
		"null":                `null`,
		"no name":             `{"externalId":"u-7"}`,
		"a name of spaces":    `{"userName":"  "}`,
		"a number":            `{"userName":7}`,
		"a line break":        `{"userName":"ben\nowner"}`,
		"a name without end":  `{"userName":"` + strings.Repeat("b", 300) + `"}`,
		"addresses as texts":  `{"userName":"ben","emails":["ben@example.com"]}`,
		"active as something": `{"userName":"ben","active":"perhaps"}`,
	} {
		u, err := ReadUser([]byte(body))
		if no := (*Wrong)(nil); !errors.As(err, &no) {
			t.Errorf("%s: it is taken as %+v, %v", name, u, err)
		}
	}
}

// Services write the same change in different ways. Each of these is one that is in use.
func TestAUserChanges(t *testing.T) {
	was, _ := ReadUser([]byte(aUser))
	for name, c := range map[string]struct {
		ops string
		is  func(User) bool
	}{
		"out, as a word and with a large letter": {`[{"op":"Replace","path":"active","value":"False"}]`, func(u User) bool { return u.Off }},
		"out, without a path":                    {`[{"op":"replace","value":{"active":false}}]`, func(u User) bool { return u.Off }},
		"out, with the whole name":               {`[{"op":"replace","path":"urn:ietf:params:scim:schemas:core:2.0:User:active","value":false}]`, func(u User) bool { return u.Off }},
		"another name":                           {`[{"op":"Add","path":"displayName","value":"Benjamin"}]`, func(u User) bool { return u.Called() == "Benjamin" }},
		"a part of the name":                     {`[{"op":"Replace","path":"name.familyName","value":"Rock"}]`, func(u User) bool { return u.Name.Family == "Rock" && u.Name.Given == "Ben" }},
		"a part of the name without a path":      {`[{"op":"Replace","value":{"name.familyName":"Rock","externalId":"u-8"}}]`, func(u User) bool { return u.Name.Family == "Rock" && u.External == "u-8" }},
		"the name as an object":                  {`[{"op":"replace","path":"name","value":{"familyName":"Rock"}}]`, func(u User) bool { return u.Name.Family == "Rock" && u.Name.Given == "Ben" }},
		"the address at work":                    {`[{"op":"Replace","path":"emails[type eq \"work\"].value","value":"b@example.com"}]`, func(u User) bool { return u.Mail() == "b@example.com" && len(u.Mails) == 2 }},
		"an address of a kind that was not there": {`[{"op":"Add","path":"emails[type eq \"other\"].value","value":"c@example.com"}]`,
			func(u User) bool { return len(u.Mails) == 3 && u.Mail() == "ben@example.com" }},
		"all addresses":             {`[{"op":"replace","path":"emails","value":[{"value":"d@example.com"}]}]`, func(u User) bool { return len(u.Mails) == 1 && u.Mail() == "d@example.com" }},
		"an address goes":           {`[{"op":"remove","path":"emails[type eq \"work\"]"}]`, func(u User) bool { return u.Mail() == "ben@home.example" }},
		"the name goes":             {`[{"op":"remove","path":"displayName"}]`, func(u User) bool { return u.Called() == "Ben Stone" }},
		"what nobody reads here":    {`[{"op":"add","path":"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department","value":"Owners"},{"op":"add","path":"roles[primary eq \"True\"].value","value":"owner"},{"op":"add","path":"title","value":"Owner"}]`, was.Same},
		"two changes, one of which": {`[{"op":"replace","path":"active","value":false},{"op":"replace","path":"active","value":true}]`, was.Same},
	} {
		is, err := was.Patched([]byte(`{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":` + c.ops + `}`))
		if err != nil || !c.is(is) {
			t.Errorf("%s: %+v, %v", name, is, err)
		}
	}
	for name, ops := range map[string]string{
		"no change":                 `[]`,
		"a change without a name":   `[{"path":"active","value":false}]`,
		"one that there is not":     `[{"op":"move","path":"active"}]`,
		"away with nothing":         `[{"op":"remove"}]`,
		"no path and no object":     `[{"op":"replace","value":false}]`,
		"a path that is none":       `[{"op":"replace","path":"emails[type","value":"x"}]`,
		"a filter that is none":     `[{"op":"replace","path":"emails[type like \"work\"].value","value":"x"}]`,
		"userName goes":             `[{"op":"remove","path":"userName"}]`,
		"a good one and a bad one":  `[{"op":"replace","path":"active","value":false},{"op":"replace","path":"userName","value":""}]`,
		"the name as a text":        `[{"op":"replace","path":"name","value":"Ben"}]`,
		"an address that is a text": `[{"op":"add","path":"emails","value":"x@example.com"}]`,
	} {
		is, err := was.Patched([]byte(`{"Operations":` + ops + `}`))
		if no := (*Wrong)(nil); !errors.As(err, &no) {
			t.Errorf("%s: it is taken: %+v, %v", name, is, err)
		}
	}
}

func TestAGroupChanges(t *testing.T) {
	was, err := ReadGroup([]byte(`{"externalId":"g-7","displayName":"Design","members":[{"value":"p-1"},{"value":"p-2","display":"Ben"},{"value":"p-2"},{"value":"g-8","type":"Group"}]}`))
	if err != nil || was.Name != "Design" || was.External != "g-7" || !slices.Equal(was.Members, []string{"p-1", "p-2"}) {
		t.Fatalf("a group is %+v, %v", was, err)
	}
	for name, c := range map[string]struct {
		ops     string
		called  string
		members []string
	}{
		"somebody comes":                 {`[{"op":"Add","path":"members","value":[{"value":"p-3"},{"value":"p-1"}]}]`, "Design", []string{"p-2", "p-3", "p-1"}},
		"somebody comes, as one":         {`[{"op":"add","path":"members","value":{"value":"p-3"}}]`, "Design", []string{"p-1", "p-2", "p-3"}},
		"somebody goes, by a filter":     {`[{"op":"remove","path":"members[value eq \"p-1\"]"}]`, "Design", []string{"p-2"}},
		"somebody goes, in the value":    {`[{"op":"Remove","path":"members","value":[{"value":"p-2"}]}]`, "Design", []string{"p-1"}},
		"everybody goes":                 {`[{"op":"remove","path":"members"}]`, "Design", nil},
		"others":                         {`[{"op":"replace","path":"members","value":[{"value":"p-9"}]}]`, "Design", []string{"p-9"}},
		"another name":                   {`[{"op":"replace","path":"displayName","value":"Look"}]`, "Look", []string{"p-1", "p-2"}},
		"another name, without a path":   {`[{"op":"replace","value":{"id":"g-1","displayName":"Look"}}]`, "Look", []string{"p-1", "p-2"}},
		"others, and without a path":     {`[{"op":"replace","value":{"members":[]}}]`, "Design", nil},
		"somebody goes, by an older ID":  {`[{"op":"remove","path":"members[value eq \"old-1\"]"},{"op":"remove","path":"members","value":[{"value":"old-2"}]}]`, "Design", nil},
		"somebody comes, by an older ID": {`[{"op":"add","path":"members","value":[{"value":"old-3"},{"value":"old-1"}]}]`, "Design", []string{"p-2", "p-3", "p-1"}},
		"somebody who is not in it goes": {`[{"op":"remove","path":"members[value eq \"p-9\"]"}]`, "Design", []string{"p-1", "p-2"}},
	} {
		is, err := was.Patched([]byte(`{"Operations":`+c.ops+`}`), func(id string) string { return strings.Replace(id, "old-", "p-", 1) })
		if err != nil || is.Name != c.called || !slices.Equal(is.Members, c.members) {
			t.Errorf("%s: %+v, %v", name, is, err)
		}
	}
	if _, err := was.Patched([]byte(`{"Operations":[{"op":"remove","path":"displayName"}]}`), nil); err == nil {
		t.Error("a group has no name")
	}
}

// A group can be as large as a whole company. Each member is in it once, and in the order of the service.
func TestALargeGroupIsRead(t *testing.T) {
	const many = 40_000
	want, body := make([]string, many), strings.Builder{}
	for i := range want {
		want[i] = fmt.Sprintf("p-%d", i)
	}
	body.WriteString(`{"displayName":"All","members":[{"value":"p-0"}`)
	for range 2 {
		for _, id := range want {
			body.WriteString(`,{"value":"` + id + `"}`)
		}
	}
	body.WriteString("]}")
	if g, err := ReadGroup([]byte(body.String())); err != nil || !slices.Equal(g.Members, want) {
		t.Fatalf("%d members, %v", len(g.Members), err)
	}
}

func TestAFilterFinds(t *testing.T) {
	for s, want := range map[string]Filter{
		`userName eq "ben@example.com"`:                                {"userName", "ben@example.com"},
		`externalId EQ "a \"b\" c"`:                                    {"externalId", `a "b" c`},
		`urn:ietf:params:scim:schemas:core:2.0:User:userName eq "ben"`: {"userName", "ben"},
		`active eq true`:                                               {"active", "true"},
	} {
		if f, err := ReadFilter(s); err != nil || f != want {
			t.Errorf("%s is %+v, %v", s, f, err)
		}
	}
	for _, s := range []string{"", "userName", `userName co "b"`, `userName eq "a" or userName eq "b"`, `userName eq ben`, `not (userName eq "ben")`} {
		if f, err := ReadFilter(s); err == nil {
			t.Errorf("%s is read as %+v", s, f)
		}
	}
	if f := (Filter{"userName", "Ben"}); !f.Fits("bEN") || f.Fits("bent") || f.Fits(nil) {
		t.Error("it finds somebody else")
	}
}
