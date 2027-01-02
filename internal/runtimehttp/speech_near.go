package runtimehttp

import (
	"context"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/agenity-org/agenity/internal/runtime"
)

// A model that listens knows the words of a language and not the names of this person. So it gets
// them with the sound, and what was said just before when the person goes on. Both go to the
// service that listens and nowhere else, and into no log.

// A model that hears by it reads the last 224 tokens of it, and one is hardly shorter than three letters of a name.
const (
	mostNames  = 400 // letters
	mostBefore = 200
	longName   = 40
)

// namesToSay are the names that the person can say, the likeliest first: Agenity, the projects,
// the agents, their teams and what they answer for. None is of a project that they are not in.
func (s *Server) namesToSay(ctx context.Context) []string {
	names := []string{runtime.Itself}
	projects, _ := s.rt.Projects() // without them the others still help
	for _, p := range projects {
		if !s.seesRepository(ctx, p.Address) {
			continue
		}
		names = append(names, strings.TrimSuffix(path.Base(strings.TrimRight(p.Address, "/")), ".git"))
	}
	runs, waits := s.rt.Agents()
	agents := slices.DeleteFunc(append(runs, waits...), func(a *runtime.SessionInfo) bool { return !s.seesAgent(ctx, a.Name) })
	slices.SortFunc(agents, func(a, b *runtime.SessionInfo) int { return b.CreatedAt.Compare(a.CreatedAt) })
	for _, a := range agents {
		names = append(names, a.Name)
	}
	for _, a := range agents {
		names = append(names, a.Team)
	}
	called := map[string]string{}
	for _, one := range s.rt.RoleLibrary("") {
		called[one.ID] = one.Name
	}
	for _, a := range agents {
		for _, id := range a.Roles {
			if name := called[id]; name != "" {
				names = append(names, name)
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

// saidBefore are the last words of what the person said before this sound, when they went on after a
// pause. The page knows them, for it can send a sound a second time with more behind it, and it sends
// them in a header, so they are in no address. The daemon keeps no word.
func saidBefore(r *http.Request) string {
	said, err := url.QueryUnescape(strings.ReplaceAll(r.Header.Get("X-Said-Before"), "+", "%2B"))
	if err != nil {
		return ""
	}
	said = strings.Join(strings.Fields(said), " ")
	if all := []rune(said); len(all) > mostBefore {
		_, said, _ = strings.Cut(string(all[len(all)-mostBefore:]), " ")
	}
	return said
}
