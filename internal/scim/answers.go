package scim

import (
	"cmp"
	"strconv"
	"time"
)

// What this side answers, in the names and letters of the standard.

// Type is how an answer is written.
const Type = "application/scim+json"

// Meta says of a user or a group where it is, and since when.
type Meta struct {
	Kind    string    `json:"resourceType"`
	Since   time.Time `json:"created,omitzero"`
	Changed time.Time `json:"lastModified,omitzero"`
	At      string    `json:"location"`
}

// Member is somebody in a group, by the ID that this side has given them.
type Member struct {
	Value string `json:"value"`
	Shown string `json:"display,omitempty"`
}

// Answer is a user as the service reads them here, with the ID that they have here.
func (u User) Answer(id string, m Meta) map[string]any {
	m.Kind = "User"
	is := map[string]any{"schemas": []string{OfUser}, "id": id, "userName": u.UserName, "active": !u.Off, "meta": m}
	if u.External != "" {
		is["externalId"] = u.External
	}
	if u.Shown != "" {
		is["displayName"] = u.Shown
	}
	if u.Name != (Name{}) {
		is["name"] = map[string]string{"formatted": cmp.Or(u.Name.Formatted, u.Called()), "givenName": u.Name.Given, "familyName": u.Name.Family}
	}
	if len(u.Mails) > 0 {
		is["emails"] = u.Mails
	}
	return is
}

// Answer is a group as the service reads it here. Without members, when it does not want them: there can be many.
func (g Group) Answer(id string, members []Member, m Meta) map[string]any {
	m.Kind = "Group"
	is := map[string]any{"schemas": []string{OfGroup}, "id": id, "displayName": g.Name, "meta": m}
	if g.External != "" {
		is["externalId"] = g.External
	}
	if members != nil {
		is["members"] = members
	}
	return is
}

// List is a part of a list, from the one with the number from on. The first one is number 1.
func List(all int, from int, part []map[string]any) map[string]any {
	return map[string]any{"schemas": []string{OfList}, "totalResults": all, "startIndex": from, "itemsPerPage": len(part), "Resources": part}
}

// No is why something was not done.
func No(status int, kind, says string) map[string]any {
	is := map[string]any{"schemas": []string{OfError}, "status": strconv.Itoa(status), "detail": says}
	if kind != "" {
		is["scimType"] = kind
	}
	return is
}

// Config says what this side can do.
func Config(at string, most int) map[string]any {
	no := map[string]any{"supported": false}
	return map[string]any{
		"schemas": []string{OfConfig}, "patch": map[string]any{"supported": true},
		"bulk":           map[string]any{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":         map[string]any{"supported": true, "maxResults": most},
		"changePassword": no, "sort": no, "etag": no,
		"authenticationSchemes": []map[string]any{{"type": "oauthbearertoken", "name": "A key of its own", "description": "The key that Agenity shows once, as the bearer of each call.", "primary": true}},
		"meta":                  Meta{Kind: "ServiceProviderConfig", At: at + "/ServiceProviderConfig"},
	}
}

// Kinds are what this side keeps.
func Kinds(at string) []map[string]any {
	kind := func(name, path, schema string) map[string]any {
		return map[string]any{"schemas": []string{OfType}, "id": name, "name": name, "endpoint": path, "schema": schema, "meta": Meta{Kind: "ResourceType", At: at + "/ResourceTypes/" + name}}
	}
	return []map[string]any{kind("User", "/Users", OfUser), kind("Group", "/Groups", OfGroup)}
}

// Schemas are what is read of a user and of a group.
func Schemas(at string) []map[string]any {
	type of = map[string]any
	part := func(name, kind string, with of) of {
		is := of{"name": name, "type": kind, "multiValued": false, "required": false, "caseExact": false, "mutability": "readWrite", "returned": "default", "uniqueness": "none"}
		for k, v := range with {
			is[k] = v
		}
		return is
	}
	text := func(name string) of { return part(name, "string", nil) }
	schema := func(id, name string, parts ...of) of {
		return of{"schemas": []string{OfSchema}, "id": id, "name": name, "attributes": parts, "meta": Meta{Kind: "Schema", At: at + "/Schemas/" + id}}
	}
	return []map[string]any{
		schema(OfUser, "User",
			part("userName", "string", of{"required": true, "uniqueness": "server"}), text("displayName"), part("active", "boolean", nil),
			part("name", "complex", of{"subAttributes": []of{text("formatted"), text("givenName"), text("familyName")}}),
			part("emails", "complex", of{"multiValued": true, "subAttributes": []of{text("value"), text("type"), part("primary", "boolean", nil)}})),
		schema(OfGroup, "Group",
			part("displayName", "string", of{"required": true, "uniqueness": "server"}),
			part("members", "complex", of{"multiValued": true, "subAttributes": []of{text("value"), part("display", "string", of{"mutability": "readOnly"})}})),
	}
}
