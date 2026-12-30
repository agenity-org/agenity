package runtimehttp

import (
	"encoding/binary"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/runtime"
)

// A model that listens knows the words of a language and not the names of this person. So it gets
// them with the sound, and what was said just before when the person goes on. Both go to the
// service that listens and nowhere else, and into no log.

// Whisper reads the last 224 tokens of it, and one is hardly shorter than three letters of a name.
const (
	mostNames  = 400 // letters
	mostBefore = 200
	longName   = 40
)

const (
	goesOn = 3 * time.Second   // the longest pause after which somebody still speaks of the same
	keeps  = 130 * time.Second // what was said: the page sends a sound after two minutes at the latest
)

// namesToSay are the names that the person can say, the likeliest first: Agenity, the projects,
// the agents, their teams and what they answer for. None is of a project of somebody else.
func (s *Server) namesToSay() []string {
	names := []string{runtime.Itself}
	projects, _ := s.rt.Projects() // without them the others still help
	for _, p := range projects {
		names = append(names, strings.TrimSuffix(path.Base(strings.TrimRight(p.Address, "/")), ".git"))
	}
	runs, waits := s.rt.Agents()
	agents := append(runs, waits...)
	slices.SortFunc(agents, func(a, b *runtime.SessionInfo) int { return b.CreatedAt.Compare(a.CreatedAt) })
	for _, a := range agents {
		names = append(names, a.Name)
	}
	for _, a := range agents {
		names = append(names, a.Team)
	}
	for _, a := range agents {
		for _, id := range a.Roles {
			if s.roles == nil {
				continue
			}
			if role, _ := s.roles.Get(id); role != nil {
				names = append(names, role.Name)
			}
		}
	}
	return names
}

// near puts together what a model gets with a sound. What stands last counts most.
func near(names []string, before string) string {
	var take []string
	have, room := map[string]bool{}, mostNames
	for _, name := range names {
		name = strings.Join(strings.Fields(name), " ")
		small, long := strings.ToLower(name), len([]rune(name))+2
		if have[small] || long > longName || !strings.ContainsFunc(name, unicode.IsLetter) {
			continue
		}
		if room -= long; room < 0 {
			break
		}
		have[small], take = true, append(take, name)
	}
	slices.Reverse(take)
	all := strings.Join(take, ", ") + "."
	if before != "" {
		all += " " + before
	}
	return strings.ToValidUTF8(all, "")
}

// lasts is how long a WAV lasts, 0 for another sound.
func lasts(sound []byte) time.Duration {
	const head = 44 // as the page writes it
	if len(sound) < head || string(sound[:4]) != "RIFF" {
		return 0
	}
	second := time.Duration(binary.LittleEndian.Uint32(sound[28:]))
	if second == 0 {
		return 0
	}
	return time.Duration(len(sound)-head) * time.Second / second
}

// saidBefore are the last words of the person, for a short time and only in memory. An Agenity has
// one person, who speaks at one place at a time.
type saidBefore struct {
	mu    sync.Mutex
	words string
	at    time.Time
	over  *time.Timer
}

// just returns them when a sound that began then goes on with them.
func (b *saidBefore) just(begun time.Time) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if begun.Sub(b.at) > goesOn {
		return ""
	}
	return b.words
}

func (b *saidBefore) keep(said string) {
	if said == "" {
		return
	}
	if all := []rune(said); len(all) > mostBefore {
		_, said, _ = strings.Cut(string(all[len(all)-mostBefore:]), " ")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.over != nil {
		b.over.Stop()
	}
	b.words, b.at = said, time.Now()
	b.over = time.AfterFunc(keeps, b.forget)
}

func (b *saidBefore) forget() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if time.Since(b.at) >= keeps {
		b.words = ""
	}
}
