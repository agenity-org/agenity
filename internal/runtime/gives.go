package runtime

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
)

// What the person gives to an agent with an answer (docs/adr/0065). It is written in the agent's own place and with the agent's
// rights, so nothing lands where the agent itself could not write.

// GivenFile is one file of the person.
type GivenFile struct {
	Name string
	Data []byte
}

const (
	mostGiven = 10 << 20 // bytes of one file
	giveTime  = 60 * time.Second
	givenIn   = ".agenity/files/" // from where the agent works. Git keeps nothing of it, see notToCommit
)

// Gives lays files beside the work of an agent, and returns where each of them lies there. When one cannot be written there is an
// error for the person, and those before it stay: nobody reads them without the answer that names them.
func (r *Runtime) Gives(ctx context.Context, name string, files []GivenFile) (lie []string, err error) {
	called := make([]foryou.File, len(files))
	for i, f := range files {
		switch called[i].Name = f.Name; {
		case len(f.Data) == 0:
			return nil, fmt.Errorf("%s is empty.", cutTo(f.Name, 80))
		case len(f.Data) > mostGiven:
			return nil, fmt.Errorf("%s is too big: a file can have 10 MB.", cutTo(f.Name, 80))
		}
	}
	_, info := r.Get(name)
	if info == nil {
		return nil, errNotTaken
	}
	for i, safe := range foryou.Names(called) {
		answer, err := r.lookFor(ctx, info, "put", path.Base(safe)+"\n"+string(files[i].Data), giveTime)
		if err != nil {
			if errors.Is(err, ErrNoPlace) {
				err = errNotTaken
			}
			return nil, err
		}
		at := strings.TrimSpace(string(answer["put"].bytes))
		if at == "" {
			return nil, errOddAnswer
		}
		lie = append(lie, givenIn+at)
	}
	return lie, nil
}

var errNotTaken = errors.New("The agent does not run now, so it cannot take a file. Start it, or answer in words.")

func cutTo(text string, most int) string {
	if letters := []rune(text); len(letters) > most {
		return string(letters[:most]) + "…"
	}
	return text
}
