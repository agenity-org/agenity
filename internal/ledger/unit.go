package ledger

import "slices"

// While nobody has sized a ticket each one counts for as many points as the others. Nobody has said those points, so a
// person reads the numbers in tickets then: each of them divided by what one ticket counts.

// PerTicket is what one ticket counts while nobody has sized any, and 1 as soon as somebody has: the unit is the point.
func (l Lines) PerTicket() int {
	if l.Tickets > 0 && l.Guessed == l.Scope {
		return max(1, l.Scope/l.Tickets)
	}
	return 1
}

// In is the same with the numbers divided.
func (m Moved) In(per int) Moved {
	if per <= 1 {
		return m
	}
	m.Done, m.Came, m.Out, m.Sized = m.Done/per, m.Came/per, m.Out/per, m.Sized/per
	m.Left = m.Came - m.Out + m.Sized - m.Done
	kinds := m.Kinds
	m.Kinds = nil
	for _, kind := range kinds {
		kind.Points /= per
		m.Kinds = append(m.Kinds, kind)
	}
	return m
}

// In is the same with the numbers divided.
func (v Velocity) In(per int) Velocity {
	if per <= 1 {
		return v
	}
	last := v.Last
	v.Last, v.Mean, v.Needs = make([]int, len(last)), v.Mean/float64(per), v.Needs/float64(per)
	for i, n := range last {
		v.Last[i] = n / per
	}
	return v
}

// In is the same with the numbers divided.
func (r *Running) In(per int) *Running {
	if r == nil || per <= 1 {
		return r
	}
	is := *r
	is.Proven, is.Of, is.Even, is.Steps = r.Proven/per, r.Of/per, r.Even/per, slices.Clone(r.Steps)
	for i := range is.Steps {
		is.Steps[i].Left /= per
	}
	return &is
}

// In is the same with the numbers divided.
func (e End) In(per int) End {
	if e.Pace != nil {
		e.Pace = &Pace{Hours: e.Pace.Hours, Moved: e.Pace.In(per)}
	}
	return e
}

// Add is what happened in two projects.
func (m Moved) Add(o Moved) Moved {
	sum := Moved{Done: m.Done + o.Done, Came: m.Came + o.Came, Out: m.Out + o.Out, Sized: m.Sized + o.Sized, Left: m.Left + o.Left, Tickets: m.Tickets + o.Tickets, Dropped: m.Dropped + o.Dropped}
	for _, name := range Signs {
		kind := Came{Kind: name}
		for _, one := range [][]Came{m.Kinds, o.Kinds} {
			for _, k := range one {
				if k.Kind == name {
					kind.Points, kind.Tickets = kind.Points+k.Points, kind.Tickets+k.Tickets
				}
			}
		}
		if kind.Tickets > 0 {
			sum.Kinds = append(sum.Kinds, kind)
		}
	}
	mostFirst(sum.Kinds)
	return sum
}
