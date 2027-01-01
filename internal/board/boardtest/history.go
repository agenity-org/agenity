package boardtest

import (
	"net/http"
	"slices"
	"time"
)

// A stand-in with a Clock remembers when each thing happened, as the server does that it stands
// for. GitHub and Gitea also tell which label an issue got when. Without a Clock all issues are
// from the same days.

// happening is one change of an issue.
type happening struct {
	id, issue   int
	what, label string // as GitHub calls it: labeled, unlabeled, closed, reopened
	why         string
	at          time.Time
}

// Edit changes an issue as a person does it on the page of the server.
func (h *Host) Edit(number int, change func(*Issue)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	defer h.remember(h.snapshot())
	change(h.issues[number-1])
}

// Forget takes away what the server knows of the past.
func (h *Host) Forget() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.happened = nil
}

// Hides keeps back from the histories what happens from now on, until it is told false: they come after the list.
func (h *Host) Hides(yes bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.hides = 0; yes {
		h.hides = len(h.happened) + 1
	}
}

func (h *Host) told() []happening {
	if h.hides == 0 {
		return h.happened
	}
	return h.happened[:h.hides-1]
}

// Lose takes an issue away.
func (h *Host) Lose(number int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.issues[number-1].lost = true
}

func (h *Host) snapshot() (was []Issue) {
	for _, i := range h.issues {
		copied := *i
		copied.Labels = slices.Clone(i.Labels)
		was = append(was, copied)
	}
	return was
}

// remember writes down what is different now.
func (h *Host) remember(was []Issue) {
	if h.Clock == nil {
		return
	}
	at := h.Clock()
	for n, i := range h.issues {
		old := Issue{}
		if n < len(was) {
			old = was[n]
		} else {
			i.Created, i.Updated = at, at
		}
		did := func(what, label string) {
			h.happened = append(h.happened, happening{len(h.happened) + 1, i.Number, what, label, i.Reason, at})
		}
		for len(i.said) < len(i.Comments) {
			i.said = append(i.said, at)
		}
		before := len(h.happened)
		for _, l := range i.Labels {
			if !slices.Contains(old.Labels, l) {
				did("labeled", l)
			}
		}
		for _, l := range old.Labels {
			if !slices.Contains(i.Labels, l) {
				did("unlabeled", l)
			}
		}
		if i.Closed != old.Closed {
			i.Ended = time.Time{}
			if i.Closed {
				i.Ended = at
				did("closed", "")
			} else {
				did("reopened", "")
			}
		}
		if len(h.happened) > before || len(i.Comments) != len(old.Comments) || i.Title != old.Title || i.Text != old.Text || i.Milestone != old.Milestone {
			i.Updated = at
		}
	}
}

// when is a time as the servers write it, or the usual one.
func when(t time.Time, usual string) string {
	if t.IsZero() {
		return usual
	}
	return t.UTC().Format(time.RFC3339)
}

func (i *Issue) created() string { return when(i.Created, "2026-12-01T10:00:00Z") }
func (i *Issue) updated() string { return when(i.Updated, "2026-12-02T10:00:00Z") }

// since says whether a request wants to hear of what was changed at this time.
func since(r *http.Request, name, changed string) bool {
	from, err := time.Parse(time.RFC3339, r.URL.Query().Get(name))
	at, _ := time.Parse(time.RFC3339, changed)
	return err != nil || !at.Before(from)
}

// eventsOfAll is as GitHub gives them, the newest first. https://docs.github.com/en/rest/issues/events
func (h *Host) eventsOfAll() []any {
	all := []any{}
	for _, e := range slices.Backward(h.told()) {
		to := h.event(e)
		to["issue"] = h.hub(h.issues[e.issue-1])
		all = append(all, to)
	}
	return all
}

// eventsOf is what happened to one issue as GitHub gives it: the oldest first, and without the issue.
// https://docs.github.com/en/rest/issues/events#list-issue-events
func (h *Host) eventsOf(i *Issue) []any {
	all := []any{}
	for _, e := range h.told() {
		if e.issue == i.Number {
			all = append(all, h.event(e))
		}
	}
	return all
}

func (h *Host) event(e happening) map[string]any {
	to := map[string]any{"id": e.id, "event": e.what, "created_at": e.at.UTC().Format(time.RFC3339), "actor": person(h.Kind, "grace")}
	if e.label != "" {
		to["label"] = map[string]any{"name": e.label, "color": "00aabb"}
	}
	return to
}

// timeline is that of an issue as Gitea gives it, the oldest first, the comments among it.
// https://gitea.com/swagger.v1.json (TimelineComment)
func (h *Host) timeline(r *http.Request, i *Issue) []any {
	all := []any{}
	for _, e := range h.told() {
		if at := e.at.UTC().Format(time.RFC3339); e.issue == i.Number && since(r, "since", at) {
			to := map[string]any{"id": e.id, "type": map[string]string{"labeled": "label", "unlabeled": "label", "closed": "close", "reopened": "reopen"}[e.what], "body": "", "created_at": at, "label": nil}
			if e.label != "" {
				to["label"] = map[string]any{"id": h.label(e.label), "name": e.label, "color": "00aabb"}
			}
			if e.what == "labeled" {
				to["body"] = "1"
			}
			all = append(all, to)
		}
	}
	for n, text := range i.Comments {
		all = append(all, map[string]any{"id": 9000 + n, "type": "comment", "body": text, "created_at": i.updated()})
	}
	return all
}
