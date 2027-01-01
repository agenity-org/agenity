package runtime

import (
	"cmp"
	"slices"
)

// OnAnswer says who keeps what an agent tells the person. It gets the message before the
// agent hears that it was sent, and says whether it is kept: what is not stays in memory
// until the daemon ends. It is not called for what the program itself says, which is about
// the moment.
func (r *Runtime) OnAnswer(keep func(HumanInboxEntry) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keepAnswer = keep
}

// OnTold says whom to wake when the person was told something: whoever shows it. team is the one
// of the agent, "" for all.
func (r *Runtime) OnTold(wake func(team string)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.told = wake
}

// NameNow is the name that the agent with this ID has at this moment, or the one that has its place. It is "" when it is gone.
func (r *Runtime) NameNow(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.nowLocked(Caller{ID: r.inPlaceOfLocked(id)})
}

// mostInPlace is of how many that stood in its place before it an agent knows the IDs.
const mostInPlace = 100

// inPlaceOfLocked is the lasting ID of the agent that has the place of this one now: its own as long as it is there, and "" when
// nobody has it. The caller holds mu.
func (r *Runtime) inPlaceOfLocked(id string) string {
	for range len(r.desired) + 1 {
		d := r.desired[id]
		if d == nil && id != "" {
			for _, o := range r.desired {
				if slices.Contains(o.inPlaceOf, id) {
					d = o
					break
				}
			}
		}
		if d == nil {
			return ""
		}
		if id = d.id; d.led == "" { // for the person there is one lead all the time
			break
		}
		id = d.led
	}
	return id
}

// takesPlaceLocked notes in the row of n that it has the place of d from now on. The caller saves it in the same step that puts n
// there, and calls goOnFor then. So an Agenity that ends in between knows it at its next start.
func (n *desired) takesPlaceLocked(d *desired) {
	n.inPlaceOf = append([]string{d.id}, d.inPlaceOf...)
	n.inPlaceOf = n.inPlaceOf[:min(len(n.inPlaceOf), mostInPlace)]
}

// goOnFor lets what these agents have asked, and what people have asked them, go on with those who have their places. The list
// has it from the rows, so it can come twice.
func (r *Runtime) goOnFor(all ...*desired) {
	r.mu.Lock()
	now := placesLocked(all)
	r.mu.Unlock()
	if len(now) == 0 {
		return
	}
	r.forYou.GoesOn(now)
	r.withs.mu.Lock()
	for _, stay := range r.withs.at {
		stay.with = cmp.Or(now[stay.with], stay.with)
	}
	r.withs.mu.Unlock()
}

// placesLocked is who has the place of whom, by their lasting IDs.
func placesLocked(all []*desired) map[string]string {
	now := map[string]string{}
	for _, d := range all {
		for _, id := range d.inPlaceOf {
			now[id] = d.id
		}
	}
	return now
}
