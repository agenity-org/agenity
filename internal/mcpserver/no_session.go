package mcpserver

// noSession is the error for a name without a session: the reason when it is an agent that
// is stopped or waits, so that nobody takes it for one that is gone.
func (s *Server) noSession(name string) *rpcErr {
	if why := s.rt.WhyNot(name); why != nil {
		return &rpcErr{Code: -32000, Message: why.Error()}
	}
	return &rpcErr{Code: -32000, Message: "no such session: " + name}
}
