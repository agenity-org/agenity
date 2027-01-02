package boardtest

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Milestone is one of the stand-in, in no server's form.
type Milestone struct {
	Title, Text string
	Closed      bool
}

// Above is what a GitLab adds to the place of a milestone for the number by which it is given: there they are counted for
// the whole server, and not for a project.
const Above = 500

// AddMilestone puts one into the repository, and returns its number.
func (h *Host) AddMilestone(m Milestone) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stones = append(h.stones, &m)
	return h.stoneNumber(len(h.stones))
}

// Milestones are those that the repository has.
func (h *Host) Milestones() (all []Milestone) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range h.stones {
		all = append(all, *m)
	}
	return all
}

func (h *Host) stoneNumber(place int) int {
	if h.Kind == "gitlab" {
		return place + Above
	}
	return place
}

func (h *Host) stone(place int) map[string]any {
	m := h.stones[place-1]
	to := map[string]any{"title": m.Title, "description": m.Text, "state": "open"}
	if m.Closed {
		to["state"] = "closed"
	}
	switch h.Kind {
	case "github":
		to["id"], to["number"], to["html_url"] = 70_000+place, place, fmt.Sprintf("%s/milestone/%d", h.Repo(), place)
	case "gitlab":
		to["id"], to["iid"], to["web_url"] = h.stoneNumber(place), place, fmt.Sprintf("%s/-/milestones/%d", h.Repo(), place)
		if !m.Closed {
			to["state"] = "active"
		}
	case "gitea": // it says neither a number nor an address
		to["id"] = place
	}
	return to
}

func (h *Host) stoneOf(i *Issue) any {
	if i.Milestone == 0 {
		return nil
	}
	return h.stone(i.Milestone)
}

// puts gives an issue the milestone that was sent. GitHub takes null for none, and the others 0. What an account may not
// change is left out in silence.
func (h *Host) puts(i *Issue, sent map[string]any, name string) {
	said, given := sent[name]
	if !given || h.Silent {
		return
	}
	number, is := said.(float64)
	if number == 0 && (is != (h.Kind == "github")) {
		i.Milestone = 0
		return
	}
	if place := int(number) - h.stoneNumber(0); place > 0 && place <= len(h.stones) {
		i.Milestone = place
	}
}

var ofMilestones = regexp.MustCompile(`^/milestones(?:/(\d+))?$`)

// answerMilestone answers what is about them, and says whether that was it. https://docs.github.com/en/rest/issues/milestones,
// https://docs.gitlab.com/api/milestones/, https://gitea.com/swagger.v1.json
func (h *Host) answerMilestone(a answer, r *http.Request, rest string, sent map[string]any) bool {
	rest, _, _ = strings.Cut(rest, "?")
	m := ofMilestones.FindStringSubmatch(rest)
	if m == nil {
		return false
	}
	number, _ := strconv.Atoi(m[1])
	place := number - h.stoneNumber(0)
	change := map[string]string{"github": http.MethodPatch, "gitlab": http.MethodPut, "gitea": http.MethodPatch}[h.Kind]
	switch {
	case number == 0 && r.Method == http.MethodGet:
		state, all := r.URL.Query().Get("state"), []any{}
		for i, m := range h.stones {
			if h.Kind == "gitlab" || state == "all" || m.Closed == (state == "closed") { // a GitLab gives all when no state is asked for
				all = append(all, h.stone(i+1))
			}
		}
		a.say(200, page(a.w, r, map[string]string{"github": "per_page", "gitlab": "per_page", "gitea": "limit"}[h.Kind], 100, all))
	case number == 0 && r.Method == http.MethodPost:
		title, _ := sent["title"].(string)
		if title == "" || h.Kind != "gitea" && slices.ContainsFunc(h.stones, func(m *Milestone) bool { return m.Title == title }) {
			a.no(map[string]int{"github": 422, "gitlab": 400, "gitea": 422}[h.Kind])
			return true
		}
		h.stones = append(h.stones, &Milestone{})
		h.changesStone(len(h.stones), sent)
		a.say(201, h.stone(len(h.stones)))
	case place < 1 || place > len(h.stones):
		a.no(404)
	case r.Method == http.MethodGet:
		a.say(200, h.stone(place))
	case r.Method == change:
		h.changesStone(place, sent)
		a.say(200, h.stone(place))
	default:
		a.no(404)
	}
	return true
}

func (h *Host) changesStone(place int, sent map[string]any) {
	m := h.stones[place-1]
	if s, is := sent["title"].(string); is {
		m.Title = s
	}
	if s, is := sent["description"].(string); is {
		m.Text = s
	}
	switch sent[map[string]string{"github": "state", "gitlab": "state_event", "gitea": "state"}[h.Kind]] {
	case "closed", "close":
		m.Closed = true
	case "open", "activate":
		m.Closed = false
	}
}
