package cmd

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/keychain"
	"github.com/agenity-org/agenity/internal/rules"
)

// keyFlags name the safe for secrets at the start, for an installation that writes everything down. It goes before what people choose on
// the page (docs/adr/0102). Each tool of the image that can do it has its two flags here.
type keyFlags struct {
	by    string
	tools map[string]*struct{ address, token string } // by connector
}

func (k *keyFlags) on(f *pflag.FlagSet) {
	ids := keychain.Built.IDs()
	f.StringVar(&k.by, "keychain-backend", "", "Where this Agenity keeps its secrets, for an installation that says it here and not on the page Connectors: "+strings.Join(append([]string{"empty for the page to choose"}, ids...), ", or ")+".")
	k.tools = map[string]*struct{ address, token string }{}
	for _, id := range ids {
		its := &struct{ address, token string }{}
		k.tools[id] = its
		f.StringVar(&its.address, id+"-addr", "", "The address of the safe for --keychain-backend="+id+".")
		f.StringVar(&its.token, id+"-token-file", "", "The file with the token that opens the safe for --keychain-backend="+id+".")
	}
}

// opens is the one that was named, without a Store when none was.
func (k *keyFlags) opens() (is keychain.Place, err error) {
	tool, here := keychain.Built.Of(k.by)
	if !here {
		if k.by != "" {
			fmt.Fprintf(os.Stderr, "warn: --keychain-backend: no tool %q is part of Agenity, so the page Connectors says where its secrets lie\n", k.by)
		}
		return is, nil
	}
	its := k.tools[k.by]
	if its.address == "" || its.token == "" {
		return is, fmt.Errorf("--keychain-backend=%s: it needs --%s-addr and --%s-token-file", k.by, k.by, k.by)
	}
	token, err := os.ReadFile(its.token)
	if err != nil {
		return is, fmt.Errorf("--%s-token-file: %w", k.by, err)
	}
	if token = bytes.TrimSpace(token); len(token) == 0 {
		return is, fmt.Errorf("--%s-token-file: %s is empty", k.by, its.token)
	}
	return keychain.Place{ID: k.by, Name: k.by, Store: tool.Opens(its.address, string(token), &http.Client{Timeout: 10 * time.Second})}, nil
}

// keepsSecrets is where the secrets of this Agenity lie: in the safe that the start names, and else in the one that somebody has chosen.
func keepsSecrets(atStart keychain.Place, book func() *rules.Book) keychain.All {
	return func() keychain.Elsewhere {
		if atStart.Store == nil {
			return connectors.Here.Keeps(book().DoneBy(connectors.Keys, ""))
		}
		now := connectors.Here.Keeps("")
		now.Chosen = atStart
		now.Others = slices.DeleteFunc(now.Others, func(p keychain.Place) bool { return p.ID == atStart.ID })
		return now
	}
}
