package ledger

import "slices"

// Passed says of each ticket that is in work or waits for its proof which steps between the two it has behind it: Checked or
// Failing, Read, Merged, RolledOut, in the order in which they happened. What was before it came back the last time does not
// count any more. The log is gone through once, however many tickets there are.
func Passed(events []Event, tickets []Ticket) map[int][]string {
	its, all := map[int][]Event{}, []int{}
	for i := range tickets {
		if begunIn(tickets[i].Place()) {
			its[tickets[i].Number] = []Event{}
			all = append(all, tickets[i].Number)
		}
	}
	if len(all) == 0 {
		return nil
	}
	for i := range events {
		e := &events[i]
		of := []int{e.Ticket}
		switch e.Kind {
		case ProofsBegan:
			of = all
		case DeployDone:
			of = e.Data.Tickets
		}
		for _, n := range of {
			if log, there := its[n]; there {
				its[n] = append(log, *e)
			}
		}
	}
	passed := make(map[int][]string, len(all))
	for n, log := range its {
		var steps []string
		for _, m := range Marks(log, n) {
			switch m.Step {
			case Returned:
				steps = nil
				continue
			case Checked, Failing: // the last word of the checks counts
				steps = slices.DeleteFunc(steps, func(s string) bool { return s == Checked || s == Failing })
			case Read, Merged, RolledOut:
				if slices.Contains(steps, m.Step) {
					continue
				}
			default:
				continue
			}
			steps = append(steps, m.Step)
		}
		if steps != nil {
			passed[n] = steps
		}
	}
	return passed
}
