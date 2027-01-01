package ledger

import (
	"cmp"
	"slices"
	"time"
)

// Hand is somebody who worked on a ticket, with one model.
type Hand struct {
	By
	Built bool      `json:"built,omitempty"` // they, or a part of it: they do not prove it
	Since time.Time `json:"since"`
	Until time.Time `json:"until"`
	Uses  []Use     `json:"uses,omitempty"`   // none when nobody knows what they used
	All   int64     `json:"tokens,omitempty"` // of these, in and out, as the costs count them
	// Tries is how many commands it had run in boxes, and Seconds how long these worked for it.
	Tries   int   `json:"tries,omitempty"`
	Seconds int64 `json:"box_seconds,omitempty"`
}

// Use is what somebody has used for one activity. Calls, In and Cached are as in Data.
type Use struct {
	Activity string `json:"activity"`
	Tokens
}

// Hands are all who worked on a ticket, in the order in which they came. An agent that went on with
// another model is there once for each: what a model has used is a thing of its own.
func Hands(events []Event, ticket int) (all []Hand) {
	builders := Builders(events, ticket)
	list := once(events)
	slices.SortFunc(list, before)
	list = placed(list, ticket)
	at := func(b By, when time.Time) *Hand {
		if b.Agent == "" && !b.Person {
			return nil
		}
		for i := range all {
			h := &all[i]
			same := h.Person == b.Person && (h.ID != "" && h.ID == b.ID || h.Agent == b.Agent && (h.ID == "" || b.ID == ""))
			if !same || h.Model != "" && b.Model != "" && h.Model != b.Model {
				continue
			}
			h.ID, h.Model, h.Role, h.Until = cmp.Or(h.ID, b.ID), cmp.Or(h.Model, b.Model), cmp.Or(h.Role, b.Role), when
			if b.Agent != "" {
				h.Agent = b.Agent // as it is called now
			}
			return h
		}
		all = append(all, Hand{By: b, Since: when, Until: when, Built: b.Person && slices.ContainsFunc(builders, func(w By) bool { return w.Person }) || Built(builders, b)})
		return &all[len(all)-1]
	}
	for _, e := range list {
		switch e.Kind {
		case WorkStarted, WorkSubmitted, ReviewPassed, ReviewReturned, ProofFailed:
			at(e.By, e.At)
		case ProofPassed:
			if e.Data.How != Closed {
				at(e.By, e.At)
			}
		case WorkHandedOver:
			at(By{Agent: e.Data.To, ID: e.Data.ToID, Model: e.Data.ToModel}, e.At)
		case BoxUsed:
			if h := at(e.By, e.At); h != nil {
				h.Tries, h.Seconds = h.Tries+e.Data.Tries, h.Seconds+e.Data.Seconds
			}
		case TokensUsed:
			h := at(e.By, e.At)
			if h == nil {
				continue
			}
			i := slices.IndexFunc(h.Uses, func(u Use) bool { return u.Activity == e.Data.Activity })
			if i < 0 {
				i, h.Uses = len(h.Uses), append(h.Uses, Use{Activity: e.Data.Activity})
			}
			t, d := &h.Uses[i].Tokens, e.Data
			*t = Tokens{t.Calls + d.Calls, t.In + d.In, t.Cached + d.Cached, t.Out + d.Out}
			h.All += d.In + d.Out
		}
	}
	return all
}
