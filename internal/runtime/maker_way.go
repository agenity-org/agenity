package runtime

import (
	"net/http"

	"github.com/agenity-org/agenity/internal/register"
)

// The program of an agent in a container of its own signs in itself and talks with its maker directly. Where the network of
// the container is closed, it asks Agenity for the connection, over the line that it has (docs/adr/0092).

// ToMaker answers `CONNECT host:443` of an agent: it gets a host of the maker on which it runs now. A program that signs in
// itself runs on the one to which it does, whatever name somebody gives its model. shows says whether the call still has the
// credential of this agent, and is asked again while the connection is open.
func (r *Runtime) ToMaker(w http.ResponseWriter, req *http.Request, by Caller, shows func() bool) {
	r.Makers.Serve(w, req, by.ID, by.Name, func() (maker string, hosts []string) {
		if !shows() {
			return "", nil
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		d := r.desired[by.ID]
		if d == nil {
			return "", nil
		}
		if s := signerFor(d.spec.AgentSlug); s != nil {
			return s.hosts()
		}
		return hostsOf(sourceNow(d))
	})
}

// signToMaker is the same for a window in which somebody signs in for an account: it gets the hosts of the maker to whose
// account they sign in, as long as it is there.
func (r *Runtime) signToMaker(w http.ResponseWriter, req *http.Request, sign *signRun) {
	r.Makers.Serve(w, req, sign.id, "", func() (maker string, hosts []string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.far.signs[sign.id] != sign {
			return "", nil
		}
		return signerOf(sign.account).hosts()
	})
}

// readyToMaker is the same for a container into which an agent is to move, as long as it waits for that: Agenity asks there who
// is signed in, and the program can need its maker to say it.
func (r *Runtime) readyToMaker(w http.ResponseWriter, req *http.Request, run *farRun) {
	r.Makers.Serve(w, req, run.ID, r.farAgent(run), func() (maker string, hosts []string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.far.ready[run.ID] != run || run.SignIn == "" {
			return "", nil
		}
		return signerOf(run.SignIn).hosts()
	})
}

// hosts are those of the maker to which a program signs in.
func (s *signer) hosts() (maker string, hosts []string) { return hostsOf(sourceOn("", s.program, "")) }

// hostsOf are the hosts of a maker of the register with which its program talks.
func hostsOf(maker string) (string, []string) {
	p, _ := register.Current().Provider(maker)
	return p.ID, p.Hosts
}
