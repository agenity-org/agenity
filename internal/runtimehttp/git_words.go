package runtimehttp

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/runtime"
)

// gitHostName is what a person calls a git server.
func gitHostName(kind runtime.GitProviderKind) string {
	switch kind {
	case runtime.GitProviderGitHub:
		return "GitHub"
	case runtime.GitProviderGitLab:
		return "GitLab"
	case runtime.GitProviderBitbucket:
		return "Bitbucket"
	case runtime.GitProviderGitea:
		return "Gitea"
	}
	return "The git server"
}

// gitHostWords says for a person what went wrong with a git server. The server's own
// words go to the log. The status is never 401: at that the page asks a person to sign
// in to Agenity again.
func gitHostWords(kind runtime.GitProviderKind, address string, err error) (status int, sentence string) {
	fmt.Fprintf(os.Stderr, "runtimehttp: git server %s: %v\n", runtime.WithoutUser(address), err)
	name := gitHostName(kind)
	var refused *discovery.HTTPError
	var certificate *tls.CertificateVerificationError
	switch {
	case errors.Is(err, discovery.ErrUnknownProvider):
		return http.StatusBadRequest, "This is not the address of a git server. It begins with https://, for example https://git.example.com."
	case errors.Is(err, discovery.ErrOtherServer):
		return http.StatusUnprocessableEntity, "This address leads on to another server. Enter the address of that one."
	case errors.As(err, &certificate):
		return http.StatusUnprocessableEntity, "The certificate of this server is not one that this computer trusts, so nothing was sent to it."
	case errors.As(err, &refused):
		switch {
		case refused.Status == http.StatusUnauthorized:
			return http.StatusUnprocessableEntity, name + " does not accept this token. Make a new one there and paste it here."
		case refused.Status == http.StatusForbidden || refused.Status == http.StatusTooManyRequests:
			return http.StatusUnprocessableEntity, name + " does not let this token read your account and your repositories. Make one that may, and paste it here."
		case refused.Status >= 500:
			return http.StatusBadGateway, name + " has a problem at the moment. Try again in a few minutes."
		}
		return http.StatusUnprocessableEntity, notThere(name)
	case errors.Is(err, discovery.ErrNoAnswer):
		return http.StatusUnprocessableEntity, notThere(name)
	}
	return http.StatusUnprocessableEntity, "This address does not answer. Check it and try again."
}

func notThere(name string) string {
	return "There is no " + name + " at this address. Enter the address of its start page, for example https://git.example.com."
}
