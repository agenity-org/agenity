package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Who has which role for what until when, for the page Users (docs/adr/0076). inWhich says what somebody needs for a call, and
// internal/rights asks it again in the step that changes something: nobody gives what they do not have themselves.

const (
	accessAt = "/api/v1/access"
	onlyWho  = "Only somebody who may change the users of this Agenity can do that."
)

func (s *Server) accessRoutes(mux router) {
	handle := func(route string, do func(w http.ResponseWriter, r *http.Request) error) {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			err := error(refused{http.StatusConflict, "Agenity asks nobody here who they are, so there are no users to tell apart."})
			if s.People != nil && s.rt != nil && s.rt.Rights() != nil {
				err = do(w, r)
			}
			if err != nil {
				refuse(w, s.plainly(r.Context(), err), "")
			}
		})
	}
	handle("GET "+accessAt, s.accessOf)
	handle("GET "+accessAt+"/of", s.comesOf)
	handle("DELETE "+accessAt+"/mail/{mail}", s.forgetsAddress)
	handle("POST /api/v1/people", s.newUser)
	handle("PATCH /api/v1/people/{id}", s.changesUser)
	handle("POST "+accessAt+"/roles", s.makesRole)
	handle("PATCH "+accessAt+"/roles/{id}", s.changesRole)
	handle("DELETE "+accessAt+"/roles/{id}", s.removesRole)
	handle("POST "+accessAt+"/grants", s.givesRole)
	handle("DELETE "+accessAt+"/grants/{id}", s.takesRole)
	handle("POST "+accessAt+"/groups", s.makesGroup)
	handle("PATCH "+accessAt+"/groups/{id}", s.changesGroup)
	handle("DELETE "+accessAt+"/groups/{id}", s.removesGroup)
}

// plainly is an error of the book with the status that the page knows it by.
func (s *Server) plainly(ctx context.Context, err error) error {
	err, status := s.lacking(ctx, err), 0
	for _, one := range []struct {
		is     error
		status int
	}{
		{rights.ErrNoRole, http.StatusNotFound}, {rights.ErrNoGrant, http.StatusNotFound}, {rights.ErrNoGroup, http.StatusNotFound},
		{rights.ErrAway, http.StatusNotFound}, {people.ErrNobody, http.StatusNotFound},
		{rights.ErrStillHas, http.StatusConflict}, {rights.ErrLast, http.StatusConflict}, {rights.ErrHas, http.StatusConflict},
		{rights.ErrBuiltIn, http.StatusConflict}, {rights.ErrFromSignIn, http.StatusConflict}, {people.ErrFirst, http.StatusConflict}, {rights.ErrSelf, http.StatusForbidden},
	} {
		if errors.Is(err, one.is) {
			status = one.status
		}
	}
	if status != 0 {
		return refused{status, err.Error()}
	}
	return err
}

// lacking says what somebody lacks who wants to give it. It names no project that they do not see.
func (s *Server) lacking(ctx context.Context, err error) error {
	lacks := (*rights.Lacks)(nil)
	if !errors.As(err, &lacks) {
		return err
	}
	says := lacks.Error() + " What you lack: " + saysCan(lacks.Can)
	if len(lacks.In) > 0 {
		says += ", in " + s.theseProjects(ctx, lacks.In)
	}
	return refused{http.StatusForbidden, says + "."}
}

// theseProjects are projects in a sentence, by name only those of which whoever asks may know, see knowsGrant.
func (s *Server) theseProjects(ctx context.Context, all []string) string {
	in, others := []string{}, 0
	for _, project := range all {
		if s.who(ctx) == "" || s.sees(ctx, project) {
			in = append(in, project)
		} else {
			others++
		}
	}
	if others > 0 {
		in = append(in, either(others == 1, "a project that you are not in", fmt.Sprintf("%d projects that you are not in", others)))
	}
	return andSo(in)
}

// readsBody reads what was sent. What is not in it says the check behind.
func readsBody(w http.ResponseWriter, r *http.Request, into any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(into); err != nil && !errors.Is(err, io.EOF) {
		return refused{http.StatusBadRequest, "This cannot be read: " + err.Error()}
	}
	return nil
}

func andSo(all []string) string {
	if len(all) < 2 {
		return strings.Join(all, "")
	}
	return strings.Join(all[:len(all)-1], ", ") + " and " + all[len(all)-1]
}

// does are the permissions in the words that somebody reads in an answer and in the records.
var does = map[string]string{
	rights.SeeProject.String():         "see the project",
	rights.ReadHistory.String():        "read what its agents say and do",
	rights.CommentProject.String():     "comment",
	rights.OrderWork.String():          "order work",
	rights.ChangeProject.String():      "change the project",
	rights.ChangePeople.String():       "say who is in the project",
	rights.UseMachine.String():         "name a folder of this computer",
	rights.ChangeInstallation.String(): "change what counts for all projects",
	rights.OpenProject.String():        "look into projects of others",
	rights.ChangeUsers.String():        "change users, groups and roles",
}

func saysCan(can rights.Can) string {
	var all []string
	for _, name := range can.Names() {
		all = append(all, cmp.Or(does[name], name))
	}
	return andSo(all)
}

// projectsHere are all that there are. What is in none is no project.
func (s *Server) projectsHere() []string {
	return slices.DeleteFunc(s.rt.AllProjects(), func(name string) bool { return name == "default" })
}

// changesUsers is asked in the step that changes something, see rights.If.
func (s *Server) changesUsers(ctx context.Context) rights.If {
	return func() error {
		if !s.rightHere(ctx).Has(rights.ChangeUsers) {
			return refused{http.StatusForbidden, onlyWho}
		}
		return nil
	}
}

// ─── what there is ───────────────────────────────────────────────

type seenRole struct {
	rights.Role
	By  string `json:"by,omitempty"` // the name of whoever has made it
	Has int    `json:"has"`          // how often it is given, as far as whoever asks may know it
}

type seenGrant struct {
	rights.Grant
	By     string `json:"by,omitempty"`
	NotFor string `json:"not_for,omitempty"` // the ID of whoever has given it to a group and is in that: they have nothing by it
}

func (s *Server) seenGrant(one rights.Grant) seenGrant {
	is := seenGrant{Grant: one}
	if one.By != rights.Nobody {
		is.By = s.nameOf(one.By)
	}
	if one.Kind == rights.ToPerson { // the page knows the first person by their ID too
		who, _ := s.People.Get(one.Who)
		is.Who = who.ID
	}
	if one.Kind == rights.ToGroup {
		group, _ := s.rt.Rights().GroupOf(one.Who)
		if slices.ContainsFunc(group.Members, func(m rights.Member) bool { return m.Person == one.By }) {
			giver, _ := s.People.Get(one.By)
			is.NotFor = giver.ID
		}
	}
	return is
}

// knowsGrant says whether whoever asks may know of a right: of their own, also by a group, of one in a project when they see the
// project, and of one for everything when they may change the users. The first person knows the names of all projects.
func (s *Server) knowsGrant(ctx context.Context, one rights.Grant) bool {
	switch {
	case slices.Contains(s.havingIt(one), s.who(ctx)):
		return true
	case one.Scope == rights.ForAll:
		return s.rightHere(ctx).Has(rights.ChangeUsers)
	}
	return s.who(ctx) == "" || s.sees(ctx, one.Project)
}

// grantOf is the one with this ID. One that they may not know of is none.
func (s *Server) grantOf(ctx context.Context, id string) (rights.Grant, bool) {
	one, there := s.rt.Rights().GrantOf(id, s.projectsHere())
	return one, there && s.knowsGrant(ctx, one)
}

// accessOf answers with all that is given here, as far as whoever asks may know it.
func (s *Server) accessOf(w http.ResponseWriter, r *http.Request) error {
	ctx, book := r.Context(), s.rt.Rights()
	changes, projects := s.rightHere(ctx).Has(rights.ChangeUsers), s.projectsHere()
	all, has := book.Grants(projects), map[string]int{}
	grants, elsewhere := []seenGrant{}, map[string]int{}
	for _, one := range all {
		known := s.knowsGrant(ctx, one)
		if known || changes {
			has[one.Role]++
		}
		if is := s.seenGrant(one); known {
			grants = append(grants, is)
		} else if changes {
			elsewhere[is.Who]++ // that there are more, and not in which project
		}
	}
	roles := []seenRole{}
	for _, one := range book.Roles() {
		is := seenRole{Role: one, Has: has[one.ID]}
		if !one.BuiltIn {
			is.By = s.nameOf(one.By)
		}
		roles = append(roles, is)
	}
	type mine struct {
		Name string     `json:"name"`
		Can  rights.Can `json:"can"`
	}
	in := []mine{}
	for _, name := range projects {
		if can := s.right(ctx, name); can.Has(rights.SeeProject) {
			in = append(in, mine{name, can})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"can": s.rightHere(ctx), "projects": in, "permissions": rights.Permissions(), "roles": roles, "groups": s.seenGroups(ctx, grants), "grants": grants, "elsewhere": elsewhere,
		"now": time.Now().UTC(),
	})
	return nil
}

// ─── roles ───────────────────────────────────────────────────────

func (s *Server) makesRole(w http.ResponseWriter, r *http.Request) error {
	var a struct {
		Name string
		Can  rights.Can
	}
	if err := readsBody(w, r, &a); err != nil {
		return err
	}
	is, err := s.rt.Rights().MakeRole(a.Name, a.Can, s.who(r.Context()), s.changesUsers(r.Context()))
	if err != nil {
		return err
	}
	hasDone(r.Context(), fmt.Sprintf("has made the role %s: %s", is.Name, saysCan(is.Can)))
	writeJSON(w, http.StatusCreated, is)
	return nil
}

func (s *Server) changesRole(w http.ResponseWriter, r *http.Request) error {
	var a struct {
		Name *string
		Can  *rights.Can
	}
	if err := readsBody(w, r, &a); err != nil {
		return err
	}
	ctx, book := r.Context(), s.rt.Rights()
	was, err := book.ChangeRole(r.PathValue("id"), a.Name, a.Can, s.who(ctx), s.projectsHere(), s.changesUsers(ctx))
	if err != nil && !errors.Is(err, rights.ErrNotKept) {
		return err
	}
	is, _ := book.RoleOf(was.ID)
	says := "has changed the role " + was.Name
	if is.Name != was.Name {
		says = fmt.Sprintf("has renamed the role %s to %s", was.Name, is.Name)
	}
	for _, one := range []struct {
		word string
		can  rights.Can
	}{{"it can also", is.Can &^ was.Can}, {"it can no longer", was.Can &^ is.Can}} {
		if one.can != 0 {
			says += fmt.Sprintf(", %s %s", one.word, saysCan(one.can))
		}
	}
	hasDone(ctx, says)
	s.rt.CameToProject()
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, is)
	return nil
}

func (s *Server) removesRole(w http.ResponseWriter, r *http.Request) error {
	var a struct{ Instead string } // the role that whoever has it gets
	if err := readsBody(w, r, &a); err != nil {
		return err
	}
	ctx, book := r.Context(), s.rt.Rights()
	was, err := book.EndRole(r.PathValue("id"), a.Instead, s.who(ctx), s.projectsHere(), s.changesUsers(ctx))
	if err != nil && !errors.Is(err, rights.ErrNotKept) {
		return err
	}
	says := "has removed the role " + was.Name
	if next, known := book.RoleOf(a.Instead); known {
		says += ", and whoever had it has the role " + next.Name + " now"
	}
	hasDone(ctx, says)
	s.rt.CameToProject()
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

// ─── who has which, for what, until when ─────────────────────────

// ofGiving is about what somebody gives, and about what it takes the place of. Everybody can make less of what they have themselves.
func ofGiving(c *aCall) []aim {
	var a struct{ Scope, Project, Instead string }
	c.body(&a)
	if a.Instead == "" {
		return []aim{ofScope(a.Scope, a.Project)}
	}
	was := ofGrant(c, a.Instead)
	if was[0].needs == rights.SeeProject {
		return was
	}
	return append(was, ofScope(a.Scope, a.Project))
}

func ofTaking(c *aCall) []aim { return ofGrant(c, c.PathValue("id")) }

func ofGrant(c *aCall, id string) []aim {
	one, there := c.s.grantOf(c.Context(), id)
	if !there || one.Kind == rights.ToPerson && one.Who == c.s.who(c.Context()) {
		return []aim{ownRows(rights.SeeProject)} // the route says that there is none, or they make less of their own
	}
	return []aim{ofScope(one.Scope, one.Project)}
}

func ofScope(scope, project string) aim {
	if scope == rights.ForProject {
		return ofProject(project, rights.ChangePeople)
	}
	return inAll(rights.ChangeUsers, onlyWho)
}

// saysGrant is a right in the words of the records: "the role Builder in the project shop until 3 February 2027, 12:00".
func (s *Server) saysGrant(one rights.Grant) string {
	role, until := s.roleAndEnd(one)
	return "the role " + role + " " + whereGiven(one) + until
}

func (s *Server) roleAndEnd(one rights.Grant) (role, until string) {
	is, _ := s.rt.Rights().RoleOf(one.Role)
	if !one.Until.IsZero() {
		until = " until " + one.Until.Local().Format("2 January 2006, 15:04")
	}
	return is.Name, until
}

func whereGiven(one rights.Grant) string {
	return either(one.Scope == rights.ForProject, "in the project "+one.Project, "for everything")
}

// whoHas is who has a right, by the name that the others know.
func (s *Server) whoHas(one rights.Grant) string {
	switch one.Kind {
	case rights.ToPerson:
		return s.nameOf(one.Who)
	case rights.ToGroup:
		group, _ := s.rt.Rights().GroupOf(one.Who)
		return "the group " + group.Name
	}
	return "somebody who has not signed in yet" // the address is in no record
}

// havingIt are the persons who have a right, as the book knows them.
func (s *Server) havingIt(one rights.Grant) (all []string) {
	switch one.Kind {
	case rights.ToPerson:
		return []string{one.Who}
	case rights.ToGroup:
		group, _ := s.rt.Rights().GroupOf(one.Who)
		for _, m := range group.Members {
			all = append(all, m.Person)
		}
	}
	return all
}

// givesRole gives a role to somebody for something until an end, or gives it in place of an earlier one.
func (s *Server) givesRole(w http.ResponseWriter, r *http.Request) error {
	var a struct {
		Kind, Who, Role, Scope, Project, Instead string
		Until                                    time.Time
	}
	if err := readsBody(w, r, &a); err != nil {
		return err
	}
	ctx, book, projects := r.Context(), s.rt.Rights(), s.projectsHere()
	is := rights.Grant{Kind: a.Kind, Who: a.Who, Role: a.Role, Scope: a.Scope, Project: a.Project, By: s.who(ctx), Until: a.Until}
	switch had, known := s.grantOf(ctx, a.Instead); {
	case a.Instead != "" && !known:
		return rights.ErrNoGrant
	case a.Instead != "": // who has it stays
		is.Kind, is.Who = had.Kind, had.Who
	case a.Kind == rights.ToPerson:
		one, there := s.People.Get(a.Who)
		if a.Who == "" || !there {
			return rights.ErrAway
		}
		is.Who = s.whoIs(one.ID, time.Time{})
	case a.Kind == rights.ToMail:
		who := rights.Who{Mail: rights.Address(a.Who)}
		if err := s.address(&who); err != nil {
			return err
		}
		if is.Who = who.Mail; who.Mail == "" {
			is.Kind, is.Who = rights.ToPerson, who.Person
		}
	}
	if is.Scope == rights.ForAll {
		if err := s.writtenDown(projects); err != nil {
			return err
		}
	}
	saw := s.seenBefore(is, projects)
	was, is, err := book.Gives(is, a.Instead, projects)
	if err != nil && !errors.Is(err, rights.ErrNotKept) {
		return err
	}
	s.hasGiven(ctx, was, is, saw)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s.seenGrant(is))
	return nil
}

func (s *Server) takesRole(w http.ResponseWriter, r *http.Request) error {
	ctx, book := r.Context(), s.rt.Rights()
	one, known := s.grantOf(ctx, r.PathValue("id"))
	if !known {
		return rights.ErrNoGrant
	}
	projects := s.projectsHere()
	saw := s.seenBefore(one, projects)
	was, err := book.TakesBack(one.ID, s.who(ctx), projects)
	if err != nil && !errors.Is(err, rights.ErrNotKept) {
		return err
	}
	s.hasGiven(ctx, was, rights.Grant{}, saw)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

// ─── what comes of it ────────────────────────────────────────────

// hadBefore is who has a right before it changes, and which projects they see then.
type hadBefore struct {
	who    string // in words
	people []string
	sees   map[[2]string]bool // a person and a project
}

func (s *Server) seenBefore(one rights.Grant, projects []string) hadBefore {
	is := hadBefore{s.whoHas(one), s.havingIt(one), map[[2]string]bool{}}
	for _, person := range is.people {
		for _, project := range projects {
			is.sees[[2]string{person, project}] = s.rt.Rights().In(project, person).Has(rights.SeeProject)
		}
	}
	return is
}

// hasGiven is for after a right was given, changed or taken: it goes into the records, whoever has it hears what they may from now
// on, and work that waited for them goes on. was or is can be none. Whoever reads the records of one project reads there of no other one.
func (s *Server) hasGiven(ctx context.Context, was, is rights.Grant, then hadBefore) {
	same := was.ID != "" && is.ID != "" && was.Scope == is.Scope && was.Project == is.Project
	type deed struct{ project, says string }
	var deeds []deed
	if was.ID != "" && !same {
		deeds = append(deeds, deed{was.Project, fmt.Sprintf("has taken %s from %s", s.saysGrant(was), then.who)})
	}
	if is.ID != "" {
		says := fmt.Sprintf("has given %s %s", then.who, s.saysGrant(is))
		if same {
			now, until := s.roleAndEnd(is)
			before, ended := s.roleAndEnd(was)
			says = fmt.Sprintf("has changed the role of %s %s: %s, before it was %s", then.who, whereGiven(is), now+until, before+ended)
		}
		deeds = append(deeds, deed{is.Project, says})
	}
	var projects []string
	for i, one := range deeds {
		if one.project != "" {
			projects = append(projects, one.project)
			s.record(ctx, runtime.Event{Kind: "project_people", Body: one.says, Meta: map[string]any{"team": one.project}})
		}
		if i == len(deeds)-1 { // the line of this call, see writesDown
			hasDone(ctx, one.says)
			isAbout(ctx, runtime.Place{Team: one.project})
			break
		}
		s.rt.Keeps(s.nameOf(s.me(ctx)), history.Act{Kind: history.OfPeople, Who: history.ByPerson(s.who(ctx)), Team: one.project, Does: one.says})
	}
	s.rt.CameToProject()
	by := s.nameOf(s.me(ctx))
	for _, person := range then.people {
		if person == s.who(ctx) {
			continue
		}
		for _, project := range projects {
			switch saw := then.sees[[2]string{person, project}]; {
			case s.rt.Rights().In(project, person).Has(rights.SeeProject):
				s.saysRight(person, project, by, !saw)
			case saw:
				s.notes(person, "You are not in the project "+project+" any more.")
			}
		}
		if is.Scope == rights.ForAll {
			role, _ := s.rt.Rights().RoleOf(is.Role)
			s.notes(person, fmt.Sprintf("%s has given you %s. You can %s.", by, s.saysGrant(is), saysCan(role.Can)))
		} else if was.Scope == rights.ForAll {
			s.notes(person, fmt.Sprintf("%s has taken %s from you.", by, s.saysGrant(was)))
		}
	}
}

// HasLess hears of somebody who was given less than before, in whatever way. What they have open has ended already: this tells
// the agents that wait for an answer of them.
func (s *Server) HasLess(person string) {
	if s.rt != nil {
		s.tellsWaiting(s.rt.OrdersLess(person))
	}
}
