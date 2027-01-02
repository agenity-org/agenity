package runtime

// A person hears that all is done when it is (docs/adr/0093, 8). No words are read for that. When whoever leads is about to tell them something
// while nothing of its project goes on any more, and not all of it is proven, it hears that first, once for each ticket. What it
// wrote waits until it has written what is right, and goes when it writes nothing more.

// NotDone are the tickets of a repository that are not proven, as board.Scribe.NotDone says them.
type NotDone func(repo string, only int) (numbers []int, words string, still bool)

// KeepDone says who knows that.
func (r *Runtime) KeepDone(is NotDone) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.notDone = is
}

// NotDoneYet is what the agent with this name hears before these words of it go to the person, "" when they go.
func (r *Runtime) NotDoneYet(agent, words string) string {
	r.mu.Lock()
	d := r.wantedLocked(agent)
	r.mu.Unlock()
	if d == nil {
		return ""
	}
	left, all := r.whatIsLeft(d, words)
	if left != "" {
		r.mu.Lock()
		d.left = all
		r.mu.Unlock()
	}
	return left
}

// whatIsLeft says which tickets d has not heard of yet, and the numbers of all that are left.
func (r *Runtime) whatIsLeft(d *desired, words string) (left string, all []int) {
	r.mu.Lock()
	ask, told, busy := r.notDone, d.left, r.worksBelowLocked(d)
	is, _ := r.standingLocked(d.spec.Name)
	r.mu.Unlock()
	if ask == nil || words == "" || busy || d.spec.itself || d.spec.seat != nil || isQuestion(words) {
		return "", nil
	}
	said := ""
	all, new := r.waitForLead(d, is, func(repo string) []int {
		numbers, words, still := ask(repo, 0)
		if !still {
			return nil
		}
		said = words
		return numbers
	}, told)
	if len(new) == 0 {
		return "", nil
	}
	return said, all
}

// keepsWordsLocked keeps the last words of d, and its turn goes on with what it has to hear first. The caller holds mu.
func (r *Runtime) keepsWordsLocked(d *desired, w wish, words, left string, all []int) {
	d.left, d.kept = all, words
	d.first = "This is Agenity, not the person. What you have just written has not gone to them yet: nothing goes on in this project any more, and " + left +
		". So not all of it is done. Go on with that, have it looked at with agenity.prove, or drop what nobody wants with agenity.write_ticket. " +
		"Then write to them again, all that they are to read. If your words were right as they were, write them once more."
	w.Owes = true
	r.wishLocked(d, w)
}
