package runtime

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

// NameNow is the name that the agent with this ID has at this moment, "" when it is gone.
func (r *Runtime) NameNow(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for d := r.desired[id]; d != nil && d.led != ""; d = r.desired[id] { // for the person there is one lead all the time
		id = d.led
	}
	return r.nowLocked(Caller{ID: id})
}
