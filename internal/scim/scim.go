// Package scim is the part of SCIM 2.0 (RFC 7643, RFC 7644) with which a sign-in service says by itself who uses an application: the
// users, the groups and what changes of them. It knows nothing of who is here, and nothing of any one service. What services write in
// more than one way, all of these are read.
package scim

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// The names that the standard gives to what is sent.
const (
	OfUser   = "urn:ietf:params:scim:schemas:core:2.0:User"
	OfGroup  = "urn:ietf:params:scim:schemas:core:2.0:Group"
	OfList   = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	OfError  = "urn:ietf:params:scim:api:messages:2.0:Error"
	OfConfig = "urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"
	OfType   = "urn:ietf:params:scim:schemas:core:2.0:ResourceType"
	OfSchema = "urn:ietf:params:scim:schemas:core:2.0:Schema"
)

// User is somebody as the service sends them. What else it says of them, such as roles, is left out: what somebody may do here is said
// here.
type User struct {
	External string `json:"external,omitempty"` // the ID that they have there
	UserName string `json:"user_name"`
	Shown    string `json:"shown,omitempty"`
	Name     Name   `json:"name,omitzero"`
	Mails    []Mail `json:"mails,omitempty"`
	Off      bool   `json:"off,omitempty"` // they are not active there
}

// Name is how somebody is called, in parts.
type Name struct {
	Formatted string `json:"formatted,omitempty"`
	Given     string `json:"given,omitempty"`
	Family    string `json:"family,omitempty"`
}

// Mail is one of their addresses.
type Mail struct {
	Value   string `json:"value"`
	Type    string `json:"type,omitempty"`
	Primary bool   `json:"primary,omitempty"`
}

// Called is their name as others read it.
func (u User) Called() string {
	return cmp.Or(u.Shown, u.Name.Formatted, strings.TrimSpace(u.Name.Given+" "+u.Name.Family), u.UserName)
}

// Mail is the address that counts: the first one, or the one at work, or any.
func (u User) Mail() string {
	for _, fits := range []func(Mail) bool{
		func(m Mail) bool { return m.Primary },
		func(m Mail) bool { return strings.EqualFold(m.Type, "work") },
		func(Mail) bool { return true },
	} {
		if i := slices.IndexFunc(u.Mails, fits); i >= 0 {
			return u.Mails[i].Value
		}
	}
	return ""
}

// Same says whether two are the same in everything.
func (u User) Same(o User) bool {
	mails := slices.Equal(u.Mails, o.Mails)
	u.Mails, o.Mails = nil, nil
	a, _ := json.Marshal(u)
	b, _ := json.Marshal(o)
	return mails && string(a) == string(b)
}

// Group is a group as the service sends it. Members are the IDs that this side has given to its users.
type Group struct {
	External string
	Name     string
	Members  []string
}

// Wrong is what cannot be taken over. Type is the word of the standard for it.
type Wrong struct{ Type, Says string }

func (w *Wrong) Error() string { return w.Says }

func wrong(kind, says string, with ...any) error { return &Wrong{kind, fmt.Sprintf(says, with...)} }

const (
	longest   = 254 // letters of a text
	mostMails = 10
)

// object is what was sent. All its names are in small letters: the standard says that nobody may tell them apart by that.
type object = map[string]any

func small(is any) any {
	switch is := is.(type) {
	case map[string]any:
		o := object{}
		for name, v := range is {
			o[strings.ToLower(name)] = small(v)
		}
		return o
	case []any:
		for i := range is {
			is[i] = small(is[i])
		}
	}
	return is
}

func read(body []byte) (object, error) {
	var is map[string]any
	if json.Unmarshal(body, &is) != nil || is == nil {
		return nil, wrong("invalidSyntax", "This is no object in JSON.")
	}
	return small(is).(object), nil
}

// text is one of the texts, trimmed. One that is none, or that nobody could read, is refused.
func (r *reader) text(o object, name string) string {
	is, there := o[name]
	if !there || is == nil {
		return ""
	}
	s, ok := is.(string)
	if s = strings.TrimSpace(s); !ok || len(s) > longest || strings.ContainsFunc(s, unicode.IsControl) {
		r.no = cmp.Or(r.no, wrong("invalidValue", "%s is no text of at most %d letters.", name, longest))
		return ""
	}
	return s
}

// yes reads what some services send as a word.
func (r *reader) yes(o object, name string, otherwise bool) bool {
	switch is := o[name].(type) {
	case nil:
		return otherwise
	case bool:
		return is
	case string:
		if strings.EqualFold(is, "true") || strings.EqualFold(is, "false") {
			return strings.EqualFold(is, "true")
		}
	}
	r.no = cmp.Or(r.no, wrong("invalidValue", "%s is neither true nor false.", name))
	return otherwise
}

type reader struct{ no error }

func all(is any) []any {
	switch is := is.(type) {
	case nil:
		return nil
	case []any:
		return is
	}
	return []any{is}
}

func userOf(o object) (u User, err error) {
	r := &reader{}
	u = User{External: r.text(o, "externalid"), UserName: r.text(o, "username"), Shown: r.text(o, "displayname"), Off: !r.yes(o, "active", true)}
	if name, is := o["name"].(object); is {
		u.Name = Name{r.text(name, "formatted"), r.text(name, "givenname"), r.text(name, "familyname")}
	}
	for _, one := range all(o["emails"]) {
		mail, is := one.(object)
		if !is {
			return u, wrong("invalidValue", "emails is a list of objects with a value.")
		}
		if value := r.text(mail, "value"); value != "" && len(u.Mails) < mostMails {
			u.Mails = append(u.Mails, Mail{value, r.text(mail, "type"), r.yes(mail, "primary", false)})
		}
	}
	if r.no == nil && u.UserName == "" {
		r.no = wrong("invalidValue", "userName is missing.")
	}
	return u, r.no
}

func (u User) object() object {
	o := object{"username": u.UserName, "externalid": u.External, "displayname": u.Shown, "active": !u.Off,
		"name": object{"formatted": u.Name.Formatted, "givenname": u.Name.Given, "familyname": u.Name.Family}}
	mails := []any{}
	for _, m := range u.Mails {
		mails = append(mails, object{"value": m.Value, "type": m.Type, "primary": m.Primary})
	}
	o["emails"] = mails
	return o
}

func groupOf(o object) (g Group, err error) {
	r := &reader{}
	g = Group{External: r.text(o, "externalid"), Name: r.text(o, "displayname")}
	known := map[string]bool{}
	for _, one := range all(o["members"]) {
		member, is := one.(object)
		if !is {
			return g, wrong("invalidValue", "members is a list of objects with a value.")
		}
		if strings.EqualFold(r.text(member, "type"), "group") { // nobody is in two levels of groups here
			continue
		}
		if id := r.text(member, "value"); id != "" && !known[id] {
			known[id], g.Members = true, append(g.Members, id)
		}
	}
	if r.no == nil && g.Name == "" {
		r.no = wrong("invalidValue", "displayName is missing.")
	}
	return g, r.no
}

func (g Group) object() object {
	members := []any{}
	for _, id := range g.Members {
		members = append(members, object{"value": id})
	}
	return object{"externalid": g.External, "displayname": g.Name, "members": members}
}

// ReadUser reads a whole user.
func ReadUser(body []byte) (User, error) {
	o, err := read(body)
	if err != nil {
		return User{}, err
	}
	return userOf(o)
}

// ReadGroup reads a whole group.
func ReadGroup(body []byte) (Group, error) {
	o, err := read(body)
	if err != nil {
		return Group{}, err
	}
	return groupOf(o)
}

// Patched is the user after the changes of a PATCH, all of them or none.
func (u User) Patched(body []byte) (User, error) {
	o := u.object()
	if err := patches(o, body, nil); err != nil {
		return u, err
	}
	return userOf(o)
}

// Patched is the group after the changes of a PATCH, all of them or none. now is the ID that a member has today, by the one that the
// service knows.
func (g Group) Patched(body []byte, now func(id string) string) (Group, error) {
	o := g.object()
	if err := patches(o, body, now); err != nil {
		return g, err
	}
	return groupOf(o)
}

// ─── what changes ────────────────────────────────────────────────

const mostChanges = 1000 // in one PATCH

func patches(o object, body []byte, now func(string) string) error {
	is, err := read(body)
	if err != nil {
		return err
	}
	changes := all(is["operations"])
	if len(changes) == 0 || len(changes) > mostChanges {
		return wrong("invalidSyntax", "Operations is a list of 1 to %d changes.", mostChanges)
	}
	for _, one := range changes {
		change, is := one.(object)
		if !is {
			return wrong("invalidSyntax", "A change is an object.")
		}
		op, _ := change["op"].(string)
		op = strings.ToLower(op)
		if op != "add" && op != "replace" && op != "remove" {
			return wrong("invalidSyntax", "op is add, replace or remove.")
		}
		path, _ := change["path"].(string)
		if strings.TrimSpace(path) != "" {
			if err := oneChange(o, op, path, change["value"], now); err != nil {
				return err
			}
			continue
		}
		if op == "remove" {
			return wrong("noTarget", "What to remove is missing.")
		}
		parts, is := change["value"].(object)
		if !is {
			return wrong("invalidValue", "Without a path the value is an object.")
		}
		for name, v := range parts { // each name of it can be a path itself
			if err := oneChange(o, op, name, v, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// isPath is attribute, attribute[filter], attribute.part or attribute[filter].part.
var isPath = regexp.MustCompile(`^([a-zA-Z$][\w$-]*)(?:\[(.*)\])?(?:\.([a-zA-Z$][\w$-]*))?$`)

// oneChange makes one change.
func oneChange(o object, op, path string, v any, now func(string) string) error {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(strings.ToLower(path), "urn:") {
		own := ""
		for _, schema := range []string{OfUser, OfGroup} {
			if len(path) > len(schema) && strings.EqualFold(path[:len(schema)+1], schema+":") {
				own = path[len(schema)+1:]
			}
		}
		if path = own; path == "" {
			return nil // it belongs to what nobody reads here
		}
	}
	m := isPath.FindStringSubmatch(path)
	if m == nil {
		return wrong("invalidPath", "The path %q cannot be read.", path)
	}
	name, which, part := strings.ToLower(m[1]), m[2], strings.ToLower(m[3])
	if name == "emails" || name == "members" {
		if name != "members" || now == nil {
			now = func(is string) string { return is }
		}
		return inList(o, op, name, which, part, v, now)
	}
	if which != "" {
		return nil // a list that nobody reads here
	}
	at := o
	if part != "" {
		in, is := o[name].(object)
		if !is {
			in = object{}
		}
		o[name], at, name = in, in, part
	}
	if op == "remove" {
		delete(at, name)
		return nil
	}
	if has, is := at[name].(object); is {
		with, is := v.(object)
		if !is {
			return wrong("invalidValue", "%s is an object.", name)
		}
		for k, v := range with {
			has[k] = v
		}
		return nil
	}
	at[name] = v
	return nil
}

// inList changes one of the lists: all of it, or the entries that a filter finds.
func inList(o object, op, name, which, part string, v any, now func(string) string) error {
	list, fits := all(o[name]), func(object) bool { return true }
	if which != "" {
		f, err := ReadFilter(which)
		if err != nil {
			return err
		}
		f.Value = now(f.Value)
		fits = func(one object) bool { return f.Fits(one[strings.ToLower(f.Name)]) }
		if part == "" && op != "remove" {
			return wrong("invalidPath", "After the filter the part is missing that changes.")
		}
		if op != "remove" && !slices.ContainsFunc(list, func(one any) bool { return fits(one.(object)) }) {
			list = append(list, object{strings.ToLower(f.Name): f.Value})
		}
	}
	if part != "" {
		if which == "" && len(list) == 0 && op != "remove" {
			list = append(list, object{})
		}
		for _, one := range list {
			if one := one.(object); !fits(one) {
				continue
			} else if op == "remove" {
				delete(one, part)
			} else {
				one[part] = v
			}
		}
		o[name] = list
		return nil
	}
	named := map[string]bool{}
	for _, one := range all(v) {
		is, ok := one.(object)
		if !ok {
			return wrong("invalidValue", "%s is a list of objects with a value.", name)
		}
		if value, text := is["value"].(string); text {
			is["value"] = now(value)
			named[now(value)] = true
		}
	}
	same := func(one any) bool { value, _ := one.(object)["value"].(string); return named[value] }
	switch {
	case op == "replace":
		list = all(v)
	case op == "add":
		list = append(slices.DeleteFunc(slices.Clone(list), same), all(v)...)
	case which != "":
		list = slices.DeleteFunc(slices.Clone(list), func(one any) bool { return fits(one.(object)) })
	case v != nil: // some say in the value whom they take out
		list = slices.DeleteFunc(slices.Clone(list), same)
	default:
		list = nil
	}
	o[name] = list
	return nil
}

// ─── who is looked for ───────────────────────────────────────────

// Filter finds what has this value.
type Filter struct{ Name, Value string }

var isFilter = regexp.MustCompile(`(?i)^\s*(?:urn:ietf:params:scim:schemas:core:2\.0:(?:User|Group):)?([a-z$][\w$.-]*)\s+eq\s+("(?:[^"\\]|\\.)*"|true|false)\s*$`)

// ReadFilter reads the one form that services use when they look for somebody: a name, eq and a value.
func ReadFilter(s string) (f Filter, err error) {
	m := isFilter.FindStringSubmatch(s)
	if m == nil {
		return f, wrong("invalidFilter", `This filter cannot be read. One has the form: userName eq "somebody".`)
	}
	f = Filter{m[1], strings.ToLower(m[2])}
	if strings.HasPrefix(m[2], `"`) && json.Unmarshal([]byte(m[2]), &f.Value) != nil {
		return f, wrong("invalidFilter", "The value of the filter cannot be read.")
	}
	return f, nil
}

// Fits compares as the standard does for these names: large and small letters are the same.
func (f Filter) Fits(is any) bool {
	switch is := is.(type) {
	case string:
		return strings.EqualFold(is, f.Value)
	case bool:
		return fmt.Sprint(is) == f.Value
	}
	return false
}
