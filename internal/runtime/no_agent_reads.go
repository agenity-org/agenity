package runtime

// besideLocked is an agent that runs beside Agenity, comes back there by itself or is still being ended, "" when there is
// none. Agenity itself and a seat run there too, and have no tool that reads anything.
func (r *Runtime) besideLocked() string {
	for _, d := range r.desired {
		if d.spec.Where == "" && !d.spec.itself && !d.stopped {
			return d.spec.Name
		}
	}
	for _, info := range r.info {
		if info.Where == "" && !info.Exited && !unseen(info) {
			return info.Name
		}
	}
	return ""
}

// AgentsAreContained says that every agent has a container of its own. One beside Agenity is the same user, and can read
// what Agenity can.
func (r *Runtime) AgentsAreContained() bool {
	if !r.sharedHome() {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.besideLocked() == "" && len(r.far.runs) > 0
}
