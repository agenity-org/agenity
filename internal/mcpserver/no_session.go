package mcpserver

import "github.com/agenity-org/agenity/internal/runtime"

// noSession is the error for a name without a session: the reason when it is an agent that
// is stopped or waits, so that nobody takes it for one that is gone.
func (s *Server) noSession(name string) *rpcErr {
	if why := s.rt.WhyNot(name); why != nil {
		return &rpcErr{Code: -32000, Message: why.Error()}
	}
	return &rpcErr{Code: -32000, Message: "no such session: " + name}
}

// withSomebodyElse says whether this is Agenity itself while it speaks with another person than the one whose
// sign-in token opens these tools, the first one. Its screen then shows the words of that other person.
func (s *Server) withSomebodyElse(name string) bool {
	if name != runtime.Itself {
		return false
	}
	_, ok := s.rt.ItselfScreen("")
	return !ok
}
