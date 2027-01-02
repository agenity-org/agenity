package cmd

import (
	"fmt"
	"net"
	"os"
	"path/filepath"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtimehttp"
	"github.com/agenity-org/agenity/internal/signedin"
	"github.com/agenity-org/agenity/internal/signin"
	"github.com/agenity-org/agenity/internal/vault"
)

// openSignIn keeps the sign-in service that the first person connects (docs/adr/0084). Where a gate says who comes in there is none,
// and where nobody is asked who they are neither. close ends what it does by itself.
func openSignIn(rs *runtimehttp.Server, known *people.People, keys *vault.Vault, stateDir, home string) (close func()) {
	if rs.Company != nil || rs.AuthToken == "" || known == nil || keys == nil {
		if err := rs.Turns(""); err != nil { // a service that was connected before says nothing here any more
			fmt.Fprintf(os.Stderr, "warning: %v\n", err)
		}
		return func() {}
	}
	rs.TokenAt = filepath.Join(stateDir, "auth.printed")
	k, err := signin.Open(signin.Options{Dir: stateDir, Home: home, People: known, Vault: keys, Heard: rs.HeardOf, Notes: rs.DidSignIn, Quiet: rs.SendsNoMore, Turns: rs.Turns})
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: nobody comes in by the connected sign-in service: %v. The sign-in token in %s works.\n", err, rs.TokenAt)
		return func() {}
	}
	rs.SignIn = k
	return k.Close
}

// openThere keeps what comes of the sign-ins at services that people connect (docs/adr/0090). close ends what it does by itself.
func openThere(rs *runtimehttp.Server, keys *vault.Vault, home string) (close func()) {
	if keys == nil {
		return func() {}
	}
	k, err := signedin.Open(signedin.Options{Vault: keys, Home: home, Open: rs.Company == nil, Item: connectors.Here.Get, Stores: rs.StoresThere, Removes: rs.RemovesThere})
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: nobody can sign in at a service: %v\n", err)
		return func() {}
	}
	connectors.Here.Guests(k)
	rs.There = k
	return k.Close
}

// homeOf is the address at which people open this Agenity, "" when it does not know it. Who starts it says so, or it can be opened on
// this machine only.
func homeOf(publicURL, listen string) string {
	if publicURL != "" {
		return publicURL
	}
	host, port, err := net.SplitHostPort(listen)
	if ip := net.ParseIP(host); err != nil || host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return ""
	}
	return "http://localhost:" + port // some services take no other name of a machine without https
}
