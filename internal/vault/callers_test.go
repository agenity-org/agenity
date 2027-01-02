package vault

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// callers are all who take the value of an account out of the store, or out of the files that an installation brings, and for
// where. Whoever names nothing does not compile. Whoever is new stands here first, and says with that: this is the address
// to which the very next call goes, or a program that runs here gets it. The tests that go through them are
// internal/runtime/where_keys_go_test.go, internal/runtimehttp/connectors_again_test.go, and for the keeper, the steps and
// the programs at a place those beside them.
const callers = `
cmd/far_places.go placeOf: rt.KeyOf(connectors.At(p.Address))
cmd/run.go GetValue: a.v.GetValue(to)
cmd/run.go IsOneOf: a.v.IsOneOf
cmd/steps.go get: v.GetValue(connectors.InHand())
internal/connectors/account.go accountFor: it.keyOf(to)
internal/connectors/adapter.go has: w.s.accountFor(w.to)
internal/connectors/adapter.go hasFor: w.s.accountFor(w.to.and(address))
internal/connectors/adapter.go way: s.accountFor(w.to)
internal/connectors/services.go called: s.accountFor(At(at))
internal/connectors/services.go hasAccount: s.accountFor(InHand())
internal/connectors/stores.go secretOf: it.keyOf(to)
internal/connectors/stores.go secretOf: s.accountFor(to)
internal/connectors/there.go wantsSignIn: s.accountFor(InHand())
internal/runtime/choices.go accountsOf: KeyOfInstallation(connectors.InHand())
internal/runtime/itself_instead.go bringsSpeaker: KeyOfInstallation(s.to())
internal/runtime/model_gate.go gateKey: r.keyFor(s.to())
internal/runtime/model_source.go KeyOf: KeyOfInstallation(to)
internal/runtime/model_source.go firstModel: r.keyFor(at.to())
internal/runtime/model_source.go keyFor: KeyOfInstallation(to)
internal/runtime/model_source.go keyFor: r.newestOf(to)
internal/runtime/model_source.go keyOf: KeyOfInstallation(to)
internal/runtime/model_source.go keyOf: r.vaultNow().GetValue(to)
internal/runtime/model_source.go modelKeys: r.keyFor(s.to())
internal/runtime/model_source.go newestOf: KeyOfInstallation(to)
internal/runtime/model_source.go newestOf: r.keyOf(to)
internal/runtime/model_source.go oneForAll: r.keyOf(to)
internal/runtime/model_source.go withoutOtherKeys: r.vaultNow().IsOneOf
internal/runtime/plans.go askNow: r.keyOf(connectors.At(a.of.Plan.Ask))
internal/runtime/plans.go planAccounts: KeyOfInstallation(connectors.At(p.Plan.Ask))
internal/runtime/rented.go key: g.r.KeyOf(connectors.Here.ToPlace(o.At, o.On, o.From))
internal/runtime/runtime.go agentAuthEnv: r.keyFor(connectors.InHand())
internal/runtime/runtime.go materializeGenericOAuthSecrets: r.vaultNow().GetValue(connectors.InHand())
internal/runtime/voice.go voiceKey: r.KeyOf(to)
internal/runtime/voice.go who: r.vaultNow().GetValue(connectors.At(c.Own.Address))
internal/runtime/whose_project.go houseRuns: KeyOfInstallation(s.to())
internal/runtimehttp/connectors.go accountsOf: runtime.KeyOfInstallation(to)
internal/runtimehttp/connectors.go accountsOf: s.Vault.GetValue(to)
internal/runtimehttp/sources.go AccountsOfPerson: keys.GetValue(to)
internal/runtimehttp/server.go collectVCSTokenEnv: s.Vault.EnvWithout
internal/signedin/signedin.go Open: o.Vault.GetValue(connectors.At(c.Label))
internal/signin/goes_on.go asks: k.o.Vault.GetValue(connectors.At(at))
internal/signin/signin.go newClient: k.o.Vault.GetValue(connectors.At(at))
internal/sources/keeper.go renew: k.o.Vault.GetValue(connectors.At(k.o.Kinds[c.Kind].At()))
internal/vault/vault.go GetValue: v.decrypt
internal/vault/vault.go Has: v.decrypt
internal/vault/vault.go IsOneOf: v.decrypt
internal/vault/vault.go checkKey: v.decrypt
internal/vault/vault.go env: v.decrypt
`

// takes are the names of what gives a value away. Where it is true, the last argument says for where.
var takes = map[string]bool{"GetValue": true, "KeyOf": true, "KeyOfInstallation": true, "keyOf": true, "keyFor": true, "newestOf": true, "accountFor": true, "hasFor": true,
	"EnvFor": false, "EnvWithout": false, "IsOneOf": false, "decrypt": false}

func TestWhoTakesAnAccountOutOfTheStore(t *testing.T) {
	var found []string
	for _, root := range []string{"cmd", "internal", "connectors"} {
		err := filepath.WalkDir(filepath.Join("..", "..", root), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			files := token.NewFileSet()
			f, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			words := func(n ast.Node) string {
				var b bytes.Buffer
				if err := printer.Fprint(&b, files, n); err != nil {
					t.Error(err)
				}
				return b.String()
			}
			reads := f.Name.Name == "vault" || slices.ContainsFunc(f.Imports, func(i *ast.ImportSpec) bool {
				return strings.HasSuffix(i.Path.Value, `/internal/connectors"`) || strings.HasSuffix(i.Path.Value, `/internal/vault"`)
			}) || f.Name.Name == "connectors" || f.Name.Name == "runtime"
			if !reads { // the names stand for something else there
				return nil
			}
			name := filepath.ToSlash(strings.TrimPrefix(path, filepath.Join("..", "..")+string(filepath.Separator)))
			for _, d := range f.Decls {
				in := "a variable"
				if f, is := d.(*ast.FuncDecl); is {
					in = f.Name.Name
				}
				ast.Inspect(d, func(n ast.Node) bool {
					call, is := n.(*ast.CallExpr)
					if !is {
						return true
					}
					last := ""
					switch f := call.Fun.(type) {
					case *ast.SelectorExpr:
						last = f.Sel.Name
					case *ast.Ident:
						last = f.Name
					}
					where, is := takes[last]
					if !is {
						return true
					}
					line := name + " " + in + ": " + words(call.Fun)
					if where && len(call.Args) > 0 {
						line += "(" + words(call.Args[len(call.Args)-1]) + ")"
					}
					found = append(found, line)
					return true
				})
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(found)
	want := strings.Split(strings.TrimSpace(callers), "\n")
	for _, one := range slices.Compact(found) {
		if i := slices.Index(want, one); i >= 0 {
			want = slices.Delete(want, i, i+1)
		} else {
			t.Errorf("new, and not in the list: %s", one)
		}
	}
	for _, one := range want {
		t.Errorf("in the list, and not there any more: %s", one)
	}
}
