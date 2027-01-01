package runtimehttp

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/scim"
	"github.com/agenity-org/agenity/internal/signin"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The connected sign-in service says by itself who uses this Agenity and in which groups they are (docs/adr/0084), as SCIM 2.0 asks for.
// Every address below this one asks for the key that the first person has made for the service, and nothing is read before it is shown.
// The service sees whom it has sent and the groups that it has sent, and nobody and nothing else. It says who can come in by it. What
// somebody may do here it cannot say: a group has here what somebody here has given it.
//
//	GET                    /scim/v2/ServiceProviderConfig, /ResourceTypes, /Schemas
//	GET, POST              /scim/v2/Users   ?filter=userName eq "…"&startIndex=1&count=100
//	GET, PUT, PATCH, DELETE /scim/v2/Users/{id}
//	GET, POST              /scim/v2/Groups  ?excludedAttributes=members
//	GET, PUT, PATCH, DELETE /scim/v2/Groups/{id}

const scimAt = "/scim/v2"

const (
	mostOfScim  = 1 << 20 // bytes of one call
	scimPart    = 100     // as many of a list in one answer, when the service does not say
	mostScimOne = 200     // as many at most
)

// told is an answer to the service. with is nil when there is nothing to say.
type told struct {
	status int
	with   map[string]any
}

// sending is one call of the service.
type sending struct {
	s      *Server
	from   signin.Service
	brings func() error
	at     string // the address of all this, as the service knows it
	method string
	asks   url.Values
	body   []byte
}

func (s *Server) scimCalled(w http.ResponseWriter, r *http.Request) {
	is := s.scimAnswer(w, r)
	w.Header().Set("Cache-Control", "no-store")
	if is.status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Bearer realm="scim"`)
	}
	if is.with == nil {
		w.WriteHeader(is.status)
		return
	}
	w.Header().Set("Content-Type", scim.Type)
	w.WriteHeader(is.status)
	_ = json.NewEncoder(w).Encode(is.with)
}

func (s *Server) scimAnswer(w http.ResponseWriter, r *http.Request) (is told) {
	k, err := s.signs()
	key := onlyBearer(r)
	if err != nil || !k.Knows(key) {
		return notTold(signin.ErrKey)
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mostOfScim)) // before it is its turn: nobody waits for a slow one
	if err != nil {
		return told{http.StatusRequestEntityTooLarge, scim.No(http.StatusRequestEntityTooLarge, "", "This is too long, or it ended too early.")}
	}
	err = k.Sends(key, func(from signin.Service, brings func() error) {
		c := &sending{s: s, from: from, brings: brings, at: k.Home() + scimAt, method: r.Method, asks: r.URL.Query(), body: body}
		var no error
		if is, no = c.answers(strings.TrimPrefix(r.URL.Path, scimAt)); no != nil {
			is = notTold(no)
		}
	})
	if err != nil {
		return notTold(err)
	}
	return is
}

// onlyBearer is what a call shows, "" when it shows none or more than one.
func onlyBearer(r *http.Request) string {
	all := r.Header.Values("Authorization")
	if len(all) != 1 {
		return ""
	}
	kind, key, _ := strings.Cut(all[0], " ")
	if !strings.EqualFold(kind, "Bearer") {
		return ""
	}
	return key
}

var (
	errNotThere = errors.New("There is no such address here.")
	errNotSo    = errors.New("This cannot be done at this address.")
)

// notTold is an error as the standard wants it. What only this side can do something about stands in the log.
func notTold(err error) told {
	status, kind, says, no := http.StatusInternalServerError, "", "", (*scim.Wrong)(nil)
	switch {
	case errors.Is(err, signin.ErrKey):
		status = http.StatusUnauthorized
	case errors.As(err, &no):
		status, kind = http.StatusBadRequest, no.Type
	case errors.Is(err, people.ErrNobody), errors.Is(err, rights.ErrSent), errors.Is(err, errNotThere):
		status = http.StatusNotFound
	case errors.Is(err, errNotSo):
		status = http.StatusMethodNotAllowed
	case errors.Is(err, people.ErrTaken), errors.Is(err, rights.ErrSentName):
		status, kind = http.StatusConflict, "uniqueness"
	default:
		fmt.Fprintf(os.Stderr, "[sign-in] what the service sends is not taken over: %v\n", err)
		says = trouble.Says("Agenity cannot take this over now.", err)
	}
	return told{status, scim.No(status, kind, cmp.Or(says, err.Error()))}
}

func (c *sending) answers(path string) (told, error) {
	kind, id, _ := strings.Cut(strings.Trim(path, "/"), "/")
	only := func(one map[string]any) (told, error) {
		if c.method != http.MethodGet {
			return told{}, errNotSo
		}
		return told{http.StatusOK, one}, nil
	}
	oneOf := func(all []map[string]any) (told, error) {
		if id == "" {
			return only(scim.List(len(all), 1, all))
		}
		for _, one := range all {
			if one["id"] == id {
				return only(one)
			}
		}
		return told{}, errNotThere
	}
	switch {
	case kind == "Users":
		return c.users(id)
	case kind == "Groups":
		return c.groups(id)
	case kind == "ServiceProviderConfig" && id == "":
		return only(scim.Config(c.at, mostScimOne))
	case kind == "ResourceTypes":
		return oneOf(scim.Kinds(c.at))
	case kind == "Schemas":
		return oneOf(scim.Schemas(c.at))
	}
	return told{}, errNotThere
}

// some are those of a list that the service asks for. has is what one has under a name, known is false for a name that nobody looks for.
func some[T any](asks url.Values, all []T, has func(one T, name string) (values []string, known bool), answer func(T) map[string]any) (told, error) {
	if asks.Get("filter") != "" {
		f, err := scim.ReadFilter(asks.Get("filter"))
		if err != nil {
			return told{}, err
		}
		if _, known := has(*new(T), strings.ToLower(f.Name)); !known {
			return told{}, &scim.Wrong{Type: "invalidFilter", Says: "Nobody can be looked for by " + f.Name + " here."}
		}
		all = slices.DeleteFunc(all, func(one T) bool {
			values, _ := has(one, strings.ToLower(f.Name))
			return !slices.ContainsFunc(values, func(is string) bool { return f.Fits(is) })
		})
	}
	from, count := max(numberOr(asks.Get("startIndex"), 1), 1), min(max(numberOr(asks.Get("count"), scimPart), 0), mostScimOne)
	first := min(from-1, len(all))
	part := []map[string]any{}
	for _, one := range all[first:min(first+count, len(all))] {
		part = append(part, answer(one))
	}
	return told{http.StatusOK, scim.List(len(all), from, part)}, nil
}

func numberOr(s string, otherwise int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return otherwise
}

// ─── who ─────────────────────────────────────────────────────────

func (c *sending) userIs(id string, one people.Person) map[string]any {
	return one.Sent.As.Answer(id, scim.Meta{Since: one.Since, Changed: one.Sent.Said, At: c.at + "/Users/" + id})
}

func userHas(one people.Person, name string) ([]string, bool) {
	as := scim.User{}
	if one.Sent != nil {
		as = one.Sent.As
	}
	switch name {
	case "username":
		return []string{as.UserName}, true
	case "externalid":
		return []string{as.External}, true
	case "id":
		return []string{one.ID}, true
	case "displayname":
		return []string{as.Shown}, true
	case "emails", "emails.value":
		var all []string
		for _, mail := range as.Mails {
			all = append(all, mail.Value)
		}
		return all, true
	}
	return nil, false
}

func (c *sending) users(id string) (told, error) {
	if id == "" {
		switch c.method {
		case http.MethodGet:
			return some(c.asks, c.s.People.AllSent(), userHas, func(one people.Person) map[string]any { return c.userIs(one.ID, one) })
		case http.MethodPost:
			as, err := scim.ReadUser(c.body)
			if err != nil {
				return told{}, err
			}
			if err := c.brings(); err != nil { // from now on only whom it sends comes in, and that has to hold before the first of them is here
				return told{}, err
			}
			return c.takes("", as)
		}
		return told{}, errNotSo
	}
	one, sent := c.s.People.SentAs(id)
	if !sent {
		return told{}, people.ErrNobody
	}
	switch c.method {
	case http.MethodGet:
		return told{http.StatusOK, c.userIs(id, one)}, nil
	case http.MethodPut:
		as, err := scim.ReadUser(c.body)
		if err != nil {
			return told{}, err
		}
		as.External = cmp.Or(as.External, one.Sent.As.External) // leaving it out takes nobody the ID by which they are known
		return c.takes(id, as)
	case http.MethodPatch:
		as, err := one.Sent.As.Patched(c.body)
		if err != nil {
			return told{}, err
		}
		return c.takes(id, as)
	case http.MethodDelete:
		is, err := c.s.People.SendsNoMore(id)
		if err != nil && !is.Gone {
			return told{}, err
		}
		c.s.serviceSays(c.from.Name, is, true)
		return told{status: http.StatusNoContent}, err
	}
	return told{}, errNotSo
}

func (c *sending) takes(id string, as scim.User) (told, error) {
	is, err := c.s.People.Sends(id, as)
	if err != nil && !is.Gone { // who is out is out, also when that cannot be written down
		return told{}, err
	}
	c.s.serviceSays(c.from.Name, is, false)
	if id == "" {
		return told{http.StatusCreated, c.userIs(is.Person.ID, is.Person)}, err
	}
	return told{http.StatusOK, c.userIs(id, is.Person)}, err
}

// serviceSays writes down what the service has said of somebody by itself, and does what follows from it. left is when it does not know
// them any more.
func (s *Server) serviceSays(from string, is people.Heard, left bool) {
	who := calledThere(is.Person)
	says := ""
	switch {
	case left && !is.Gone:
		says = "%s does not know %s any more. They stay, for this Agenity is theirs"
	case left:
		says = "%s has taken %s out"
	case is.New && is.Person.Sent.As.Off:
		says = "%s has sent %s, who is not active there"
	case is.New:
		says = "%s has sent %s, who can sign in here from now on"
	case is.Gone:
		says = "%s says that %s is not active there any more"
	case is.Back:
		says = "%s has let %s in again"
	case is.Changed:
		says = "%s has sent what it knows of %s"
	default:
		return
	}
	s.keepsOfPeople("", fmt.Sprintf(says, from, who))
	if s.rt == nil {
		return
	}
	if is.Back {
		s.rt.TriesWaiting()
	}
	if !is.Gone {
		return
	}
	id := s.whoIs(is.Person.ID, time.Time{})
	s.ownedByFirst(id, !left, fmt.Sprintf(says, from, who))
	if !left {
		s.tellsWaiting(s.rt.PersonPauses(id))
		return
	}
	if err := s.leavesGit(id, nil); err != nil {
		fmt.Fprintf(os.Stderr, "[people] one is out, and their Git accounts are not settled: %v\n", err)
	}
	s.afterwards(id)
}

// ownedByFirst gives the first person every project that nobody else owns who is here, and asks them who does from now on.
func (s *Server) ownedByFirst(person string, stays bool, why string) {
	book := s.rt.Rights()
	if book == nil {
		return
	}
	heirs, err := book.Leaves(person, rights.Nobody, stays, s.projectsHere(), func(string) string { return "" }, func() error { return nil })
	if err != nil {
		fmt.Fprintf(os.Stderr, "[people] the sign-in service has taken somebody out, and what they have here is not settled: %v\n", err)
	}
	if len(heirs) == 0 {
		return
	}
	var all []string
	for project := range heirs {
		all = append(all, project)
		s.keepsOfPeople(project, s.nameOf("")+" owns the project "+project+" until they say who does, because nobody else who is here owns it")
	}
	slices.Sort(all)
	s.rt.CameToProject()
	s.notes("", fmt.Sprintf("%s. Nobody else owned %s, so you do for now. Say under Users who owns %s from now on.",
		why, andSo(all), either(len(all) == 1, "it", "them")))
}

// keepsOfPeople writes into the records what nobody here has done. project is "" for all of this Agenity.
func (s *Server) keepsOfPeople(project, says string) {
	if s.rt != nil {
		s.rt.Keeps("", history.Act{Kind: history.OfPeople, Team: project, Does: says})
	}
}

// calledThere is somebody in a record. Their address never stands there.
func calledThere(one people.Person) string {
	if one.Name == "" || strings.Contains(one.Name, "@") {
		return "somebody without a name"
	}
	return one.Name
}

// ─── in which groups ─────────────────────────────────────────────

// known are the people of a group whom the service has sent, by the IDs under which it finds them.
func (c *sending) known(g rights.Group) (all []scim.Member) {
	all = []scim.Member{}
	for _, m := range g.Members {
		if one, sent := c.s.People.SentAs(cmp.Or(m.Person, c.s.People.First())); sent {
			all = append(all, scim.Member{Value: one.ID, Shown: one.Name})
		}
	}
	return all
}

func asGroup(g rights.Group) scim.Group {
	is := scim.Group{External: g.Sent, Name: g.Name}
	if is.External == g.Name { // then it has sent none, see rights.SendsGroup
		is.External = ""
	}
	return is
}

func groupHas(g rights.Group, name string) ([]string, bool) {
	switch name {
	case "displayname":
		return []string{g.Name}, true
	case "externalid":
		return []string{asGroup(g).External}, true
	case "id":
		return []string{g.ID}, true
	}
	return nil, false
}

func (c *sending) groupIs(g rights.Group) map[string]any {
	members := c.known(g)
	if slices.ContainsFunc(strings.Split(c.asks.Get("excludedAttributes"), ","), func(one string) bool { return strings.EqualFold(strings.TrimSpace(one), "members") }) {
		members = nil
	}
	return asGroup(g).Answer(g.ID, members, scim.Meta{Since: g.Since, At: c.at + "/Groups/" + g.ID})
}

func (c *sending) groups(id string) (told, error) {
	if c.s.rt == nil || c.s.rt.Rights() == nil {
		return told{}, errNotThere
	}
	all := slices.DeleteFunc(c.s.rt.Rights().Groups(), func(g rights.Group) bool { return g.Sent == "" })
	if id == "" {
		switch c.method {
		case http.MethodGet:
			return some(c.asks, all, groupHas, c.groupIs)
		case http.MethodPost:
			as, err := scim.ReadGroup(c.body)
			if err != nil {
				return told{}, err
			}
			is, err := c.takesGroup("", as)
			if err != nil {
				return told{}, err
			}
			return told{http.StatusCreated, c.groupIs(is)}, nil
		}
		return told{}, errNotSo
	}
	i := slices.IndexFunc(all, func(g rights.Group) bool { return g.ID == id })
	if i < 0 {
		return told{}, rights.ErrSent
	}
	switch c.method {
	case http.MethodGet:
		return told{http.StatusOK, c.groupIs(all[i])}, nil
	case http.MethodPut:
		as, err := scim.ReadGroup(c.body)
		if err != nil {
			return told{}, err
		}
		as.External = cmp.Or(as.External, asGroup(all[i]).External)
		is, err := c.takesGroup(id, as)
		if err != nil {
			return told{}, err
		}
		return told{http.StatusOK, c.groupIs(is)}, nil
	case http.MethodPatch:
		was := asGroup(all[i])
		for _, m := range c.known(all[i]) {
			was.Members = append(was.Members, m.Value)
		}
		as, err := was.Patched(c.body, func(id string) string {
			if one, sent := c.s.People.SentAs(id); sent {
				return one.ID // two people became one since the service has heard this ID
			}
			return id
		})
		if err == nil {
			_, err = c.takesGroup(id, as)
		}
		return told{status: http.StatusNoContent}, err
	case http.MethodDelete:
		was, err := c.s.rt.Rights().SendsNoGroup(id)
		if err != nil && !errors.Is(err, rights.ErrNotKept) {
			return told{}, err
		}
		c.s.keepsOfPeople("", c.from.Name+" has removed the group "+was.Name)
		return told{status: http.StatusNoContent}, err
	}
	return told{}, errNotSo
}

// takesGroup takes over who is in a group. Whom the service has not sent is left out, and so is a group in a group.
func (c *sending) takesGroup(id string, as scim.Group) (rights.Group, error) {
	var members []string
	for _, one := range as.Members {
		if is, sent := c.s.People.SentAs(one); sent {
			members = append(members, c.s.whoIs(is.ID, time.Time{}))
		}
	}
	was, is, err := c.s.rt.Rights().SendsGroup(id, as.External, as.Name, members)
	if err != nil && !errors.Is(err, rights.ErrNotKept) {
		return is, err
	}
	c.s.serviceSaysGroup(c.from.Name, was, is)
	return is, err
}

func (s *Server) serviceSaysGroup(from string, was, is rights.Group) {
	in, out := notIn(is, was), notIn(was, is)
	var did []string
	switch {
	case was.ID == "" || was.Sent == "":
		did = append(did, "has sent the group "+is.Name)
	case was.Name != is.Name:
		did = append(did, "has renamed the group "+was.Name+" to "+is.Name)
	}
	if len(in) > 0 {
		did = append(did, "has put "+s.someOf(in)+" into the group "+is.Name)
	}
	if len(out) > 0 {
		did = append(did, "has taken "+s.someOf(out)+" out of the group "+is.Name)
	}
	if len(did) > 0 {
		s.keepsOfPeople("", from+" "+strings.Join(did, ", and "))
		s.rt.CameToProject()
	}
}

const namedOfScim = 10 // so many of a group stand in a record by their names

// someOf are the names of persons in a record: the first of them, and how many others there are.
func (s *Server) someOf(persons []string) string {
	var all []string
	for _, person := range persons[:min(len(persons), namedOfScim)] {
		one, _ := s.People.Get(cmp.Or(person, s.People.First()))
		all = append(all, calledThere(one))
	}
	if more := len(persons) - len(all); more > 0 {
		all = append(all, fmt.Sprintf("%d others", more))
	}
	return andSo(all)
}

// ─── what the page asks for ──────────────────────────────────────

// SendsNoMore is for a service that says nothing by itself any more.
func (s *Server) SendsNoMore() error {
	if s.rt == nil || s.rt.Rights() == nil {
		return nil
	}
	return s.rt.Rights().NoneSent()
}

// Turns is for the service that is connected from now on, "" for none: only its groups count.
func (s *Server) Turns(issuer string) error {
	if s.rt == nil || s.rt.Rights() == nil {
		return nil
	}
	defer s.rt.CameToProject()
	return s.rt.Rights().Turns(issuer)
}

// signInPushes makes the key with which the service sends its users. The page shows it this once.
func (s *Server) signInPushes(w http.ResponseWriter, r *http.Request) error {
	k, stands, err := s.asShown(w, r)
	if err != nil {
		return err
	}
	if k.Home() == "" {
		return signin.ErrHome
	}
	key, err := k.Pushes(stands)
	if err != nil {
		return err
	}
	now, _ := k.Now()
	hasDone(r.Context(), "has made a new key with which "+now.Name+" sends its users")
	writeJSON(w, http.StatusCreated, map[string]any{"address": k.Home() + scimAt, "key": key})
	return nil
}

func (s *Server) signInPushesNoMore(w http.ResponseWriter, r *http.Request) error {
	k, stands, err := s.asShown(w, r)
	if err != nil {
		return err
	}
	now, _ := k.Now()
	if err := k.PushesNoMore(stands); err != nil {
		return err
	}
	did := "has taken away the key with which " + now.Name + " sends its users"
	if now.Anybody && !now.Door() {
		did += ". Only those who are known here come in now"
	}
	hasDone(r.Context(), did)
	now, _ = k.Now()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "anybody": now.Anybody})
	return nil
}
