package rules

import (
	"cmp"
	"context"
	"errors"

	"github.com/agenity-org/agenity/internal/builtin"
)

// Who does a job for which there is one tool at a time, such as the map of the code (docs/adr/0096). The key is the job, and the value a
// connector, builtin.Nobody or builtin.Gone. What is chosen for a project goes before what is chosen for all of them.

// InJobs is the area of these choices.
const InJobs = "job"

// DoneBy is who was chosen for a job in a project, "" when nobody has chosen.
func (b *Book) DoneBy(job, project string) string {
	return cmp.Or(b.own(InJobs, project)[job].Value, b.own(InJobs, "")[job].Value)
}

// Chosen are all choices for a job, by project. That of "" is for all that have none of their own.
func (b *Book) Chosen(job string) map[string]string {
	all := map[string]string{}
	if b == nil {
		return all
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for at, one := range b.all {
		if at.area == InJobs && at.key == job {
			all[at.project] = one.Value
		}
	}
	return all
}

// LetDo chooses who does a job in a project, or with "" in every one. With an empty connector the choice ends.
func (b *Book) LetDo(ctx context.Context, by, project, job, connector string) error {
	if b == nil {
		return errNoBook
	}
	b.turn.Lock()
	defer b.turn.Unlock()
	if connector == "" {
		return b.write(ctx, InJobs, project, nil, []string{job})
	}
	return b.write(ctx, InJobs, project, map[string]Rule{job: {Value: connector, By: by, At: b.now()}}, nil)
}

// jobsWithout notes that a connector is gone from the jobs that it did. The caller holds turn.
func (b *Book) jobsWithout(ctx context.Context, connector string) (no error) {
	b.mu.RLock()
	was := map[place]Rule{}
	for at, one := range b.all {
		if at.area == InJobs && one.Value == connector {
			was[at] = one
		}
	}
	b.mu.RUnlock()
	for at, one := range was {
		one.Value = builtin.Gone
		no = errors.Join(no, b.write(ctx, InJobs, at.project, map[string]Rule{at.key: one}, nil))
	}
	return no
}
