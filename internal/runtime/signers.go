package runtime

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/agenity-org/agenity/internal/register"
)

// signer is a program that signs in to the subscriptions of its maker itself. Only that program
// reads and renews a sign-in: Agenity has a folder for it, and asks the program. The rest about
// an account is the same for all of them, see claude_accounts.go.
type signer struct {
	kind    string // what the registers call such an account
	program string // the one that signs in, as in the register
	maker   string // whose subscription it is, for a person
	prefix  string // of the ID of an account
	folder  string // the program's own, in a home
	file    string // the one with the sign-in in it
	login   []string
	logout  []string
	there   string // the same and more in a container of its own, see signers_there.go
	// reads is who is signed in, in what its program said there.
	reads func(said string) (is signInState, understood bool)
}

var (
	claudeSigns = &signer{claudeAccountKind, register.ClaudeCode, "Claude", "claude-", ".claude", signInFileName,
		[]string{"auth", "login"}, []string{"auth", "logout"}, claudeThere, answerIn}
	// With a code, because the browser of the person is seldom on the machine of Agenity.
	codexSigns = &signer{"chatgpt", register.Codex, "ChatGPT", "chatgpt-", ".codex", "auth.json",
		[]string{"login", "--device-auth"}, []string{"logout"}, codexThere, codexSaysWho}
	signers = []*signer{claudeSigns, codexSigns}
)

// signerOf is the one of an account. Those of Claude from before 0.18 have any ID.
func signerOf(account string) *signer {
	if strings.HasPrefix(account+"-", codexSigns.prefix) { // also firstAccountOf
		return codexSigns
	}
	return claudeSigns
}

// signerOfKind is nil for an account that the vault keeps.
func signerOfKind(kind string) *signer {
	for _, s := range signers {
		if s.kind == kind {
			return s
		}
	}
	return nil
}

// signerFor is that of a program of the register, nil when it does not sign in like this.
func signerFor(slug string) *signer {
	for _, s := range signers {
		if register.Adapter(slug) == s.program {
			return s
		}
	}
	return nil
}

// name is that of its program, for a person.
func (s *signer) name() string {
	p, _ := register.Current().Program(s.program)
	return cmp.Or(p.Name, s.program)
}

// makersBut are those of the signers in a sentence, without that of one.
func makersBut(but *signer, and string) string {
	var all []string
	for _, s := range signers {
		if s != but {
			all = append(all, s.maker)
		}
	}
	return strings.Join(all, and)
}

// SignsIn says whether a program signs in to such an account, so that the vault takes no key
// for it.
func SignsIn(kind string) bool { return signerOfKind(kind) != nil }

// linkSignIn puts a link to the sign-in of the account into the folder of Codex, which looks
// for it nowhere else. Codex writes a renewed one through it.
func (in claudeFolders) linkSignIn() error {
	at := filepath.Join(in.home, in.of.folder, in.of.file)
	if err := os.Remove(at); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Symlink(filepath.Join(in.seen, in.of.file), at)
}

// takeSignIn puts what Codex wrote at a sign-in to its account, without opening it: Codex
// removes the link first, and leaves a file in its place.
func (in claudeFolders) takeSignIn() error {
	at := filepath.Join(in.home, in.of.folder, in.of.file)
	is, err := os.Lstat(at)
	if err == nil && !is.Mode().IsRegular() {
		err = errors.New("the sign-in is no file")
	}
	if err == nil {
		err = os.Rename(at, filepath.Join(in.signIn, in.of.file))
	}
	if err != nil {
		return err
	}
	return in.linkSignIn()
}
