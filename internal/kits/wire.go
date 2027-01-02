package kits

// Wire is a kit as one program of Agenity tells it to another one of the same version: the connector of one that is part of the image, or
// all that somebody has said of a language.
type Wire struct {
	Built string `json:"built,omitempty"`
	Own   *Own   `json:"own,omitempty"`
}

// Wire is a set for another program.
func (s Set) Wire() (all []Wire) {
	for _, id := range Built.IDs() {
		one, _ := Built.Of(id)
		if s.For(one.Part) == one || one.Starts != nil && one.Starts == s.Starts {
			all = append(all, Wire{Built: id})
		}
	}
	for _, one := range s.Kits {
		if one.Own != nil {
			all = append(all, Wire{Own: one.Own})
		}
	}
	return all
}

// OfWire is the set that another program has told. What a service of somebody else reads is read there alone.
func OfWire(all []Wire) Set {
	var these []*Kit
	for _, one := range all {
		if its, is := Built.Of(one.Built); is {
			these = append(these, its)
		} else if one.Own != nil {
			these = append(these, one.Own.Kit(nil))
		}
	}
	return Of(these...)
}
