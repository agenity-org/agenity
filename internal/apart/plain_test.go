package apart

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// sh runs lines of a shell in dir, with nothing of what this computer says about git.
func sh(t *testing.T, dir, lines string) string {
	t.Helper()
	cmd := exec.Command("sh", "-c", lines)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_EDITOR=true", "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.test",
		"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.test", "GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=protocol.file.allow", "GIT_CONFIG_VALUE_0=always",
		"GIT_CONFIG_KEY_1=init.defaultBranch", "GIT_CONFIG_VALUE_1=main")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return string(out)
}

// origin makes a repository with two commits, a branch and a tag, and a bare one of it beside it: first and far.git in dir.
func origin(t *testing.T, dir string) {
	t.Helper()
	sh(t, dir, `git init -q first && cd first && mkdir deep && echo one >a.txt && echo deep >deep/b.txt && git add . && git commit -qm one && echo two >a.txt && git commit -qam two &&
		git tag -a v1 -m v1 && git branch other HEAD~1 && cd .. && git clone -q --bare first far.git && git -C far.git config uploadpack.allowFilter true && git -C far.git config uploadpack.allowAnySHA1InWant true`)
}

// Whatever git makes in a folder of its own is on the list. When this is red after git became a newer one, look at what the new name does
// before it goes on the list: git must take neither settings nor a program nor another folder from it.
func TestGitMakesNothingThatIsNotOnTheList(t *testing.T) {
	clash := `git checkout -qb side HEAD~1; echo z >a.txt; git commit -qam z; echo q >>deep/b.txt; `
	shows := map[string]string{
		"stashes": "logs/refs/stash", "a merge": "MERGE_AUTOSTASH", "a merge that is done": "rr-cache/*/postimage", "a merge as one commit": "SQUASH_MSG", "a rebase": "rebase-merge/autostash",
		"a rebase of the older kind": "rebase-apply/patch", "a rebase with its merges": "rebase-merge/refs-to-delete", "patches from a mail": "rebase-apply/patch", "picked commits": "sequencer/todo",
		"a commit taken back": "REVERT_HEAD", "a search for a bad commit": "BISECT_RUN", "the same with other words": "BISECT_HEAD", "further work trees": "worktrees/in/BISECT_LOG",
		"much in a further work tree": "worktrees/side/rebase-merge/done", "modules": "modules/mod/ule/worktrees/w/gitdir", "modules in a further tree": "worktrees/side/modules/mod/ule/HEAD",
		"some of the files": "config.worktree", "all in one pack": "objects/pack/*.mtimes", "kept up by itself": "refs/prefetch", "notes and words": "ADD_EDIT.patch", "an index in parts": "sharedindex.*",
		"several servers": "refs/remotes/up/HEAD", "what was lost": "lost-found/*/*", "a log of each name": "logs/ORIG_HEAD",
		"branches in tables": "reftable/tables.list", "the same in a further tree": "worktrees/side/reftable/tables.list", "an index of packs in parts": "objects/pack/multi-pack-index.d/multi-pack-index-chain",
	}
	version, minor := sh(t, t.TempDir(), "git version"), 0
	if _, err := fmt.Sscanf(version, "git version 2.%d", &minor); err != nil {
		t.Fatalf("%q: %v", version, err)
	}
	newer := map[string]int{"branches in tables": 45, "the same in a further tree": 45, "an index of packs in parts": 47, "all in one pack": 37} // since git 2.45, and so on
	for name, does := range map[string]string{
		"a clone":                     ``,
		"branches in tables":          `cd .. && git init -q --ref-format=reftable new && cd new && echo a >a && git add a && git commit -qm a && for n in 1 2 3 4; do git branch b$n; done; git tag -a v1 -m v1; cd .. && rm -rf w && mv new w`,
		"the same in a further tree":  `cd .. && git init -q --ref-format=reftable new && rm -rf w && mv new w && cd w && git commit -q --allow-empty -m a && git worktree add -q -b side .trees/side && cd .trees/side && git commit -q --allow-empty -m b; git bisect start`,
		"an index of packs in parts":  `git repack -qd; git multi-pack-index write --incremental; echo x >x; git add x; git commit -qm x; git repack -qd; git multi-pack-index write --incremental --bitmap || git multi-pack-index write --incremental`,
		"stashes":                     `echo x >a.txt; git stash -q; echo y >n; git stash -qu; git stash pop`,
		"a merge":                     clash + `git config rerere.enabled true; git merge --autostash main`,
		"a merge that is done":        clash + `git config rerere.enabled true; git merge --autostash main; echo r >a.txt; git add a.txt; git commit -qm merged`,
		"a merge as one commit":       clash + `git stash -q; git merge --squash main`,
		"a rebase":                    clash + `git rebase --autostash main`,
		"a rebase of the older kind":  clash + `git stash -q; git rebase --apply main`,
		"a rebase with its merges":    clash + `git stash -q; git rebase --rebase-merges -i --exec false main~1`,
		"patches from a mail":         clash + `git stash -q; git format-patch -q -1 main --stdout >../p.patch; git am -3 ../p.patch`,
		"picked commits":              clash + `git stash -q; git cherry-pick main main~1`,
		"a commit taken back":         clash + `git stash -q; git revert --no-edit main~1`,
		"a search for a bad commit":   `for n in 1 2 3 4 5 6; do git commit -q --allow-empty -m $n; done; git bisect start; git bisect bad; git bisect good HEAD~6; git bisect skip; git bisect run false`,
		"the same with other words":   `git bisect start --term-old=x --term-new=y --first-parent --no-checkout HEAD HEAD~1`,
		"further work trees":          `git worktree add -q -b side ../side; git worktree lock ../side; git worktree add -q .trees/in; cd .trees/in; echo s >a.txt; git stash; git fetch -q; git bisect start; git bisect bad; git bisect good HEAD~1`,
		"much in a further work tree": `git worktree add -q -b side .trees/side HEAD~1; cd .trees/side; git update-ref refs/worktree/x HEAD; git config extensions.worktreeConfig true; git config --worktree a.b c; git sparse-checkout init --cone; git sparse-checkout set deep; git update-index --split-index; echo z >a.txt; git commit -qam z; git rebase main`,
		"modules":                     `git submodule -q add "$OLDPWD/far.git" mod/ule; git submodule -q add --name a.b "$OLDPWD/far.git" z; git commit -qm m; git -C mod/ule worktree add -q ../../w; git submodule -q deinit -f z`,
		"modules in a further tree":   `git submodule -q add "$OLDPWD/far.git" mod/ule; git commit -qm m; git worktree add -q -b side .trees/side; cd .trees/side; git submodule -q update --init`,
		"some of the files":           `git sparse-checkout set --cone deep; git sparse-checkout set --no-cone /deep/; git sparse-checkout set --sparse-index --cone deep`,
		"all in one pack":             `git gc -q; git repack -qadb; git multi-pack-index write --bitmap; git commit-graph write --reachable --split; git commit-graph write --reachable --changed-paths; git update-server-info; echo l >l; git add l; git rm -q --cached l; git gc -q --cruft --prune=never`,
		"kept up by itself":           `git maintenance run --task=incremental-repack --task=loose-objects --task=pack-refs --task=commit-graph --task=prefetch`,
		"notes and words":             `git notes add -m n; git notes --ref=x add -m m; git notes merge x; git branch --edit-description main; git tag -a v2 -m v2; git tag -a v3; git add -e; git replace --graft HEAD`,
		"an index in parts":           `git update-index --split-index; git update-index --untracked-cache; echo i >i; git add i`,
		"several servers":             `git fetch -q origin main:x; git push -q origin HEAD:refs/heads/pushed; git pull -q; git remote add up "$OLDPWD/first"; git fetch -q --all --tags; git remote set-head up -a`,
		"what was lost":               `echo lost | git hash-object -w --stdin; git commit -q --allow-empty -m l; git reset -q --hard HEAD~1; git reflog expire --expire=now --all; git fsck --lost-found`,
		"a log of each name":          `git config core.logAllRefUpdates always; git commit -q --allow-empty -m l; git reset -q --hard HEAD~1; git update-ref refs/other/x HEAD; git fetch -q origin main:y; git reflog expire --expire=now --all`,
		"hooks of its own":            `printf '#!/bin/sh\n' >.git/hooks/pre-commit; chmod +x .git/hooks/pre-commit`,
		"Git LFS":                     `mkdir -p .git/lfs/objects/ab/cd .git/lfs/tmp .git/lfs/cache/locks/refs/heads/main; : >.git/lfs/objects/ab/cd/abcd$(printf %060d 0); : >.git/lfs/lockcache.db; : >.git/lfs/cache/locks/refs/heads/main/verifiable`,
		"a git that was ended":        `: >.git/index.lock; : >.git/objects/pack/tmp_pack_aBc1; : >.git/HEAD.lock; : >.git/refs/heads/main.lock`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if since := newer[name]; minor < since {
				t.Skipf("git 2.%d makes that, and this is %s", since, version)
			}
			dir := t.TempDir()
			origin(t, dir)
			for _, how := range []string{"", "--depth=1", "--filter=blob:none --sparse"} {
				if how != "" && name != "a clone" {
					continue
				}
				_ = os.RemoveAll(filepath.Join(dir, "w"))
				sh(t, dir, `git clone -q `+how+` "file://$PWD/far.git" w && git -C w tag -l >/dev/null && if [ -z "`+how+`" ]; then git -C w branch -q other2 HEAD~1; fi`)
				cmd := "cd w && { " + strings.TrimSuffix(strings.TrimSpace(does+"; :"), ";") + "; } >/dev/null 2>&1 || :"
				if does == "" {
					cmd = ":"
				}
				sh(t, dir, cmd)
				if has := shows[name]; has != "" && len(must(filepath.Glob(filepath.Join(dir, "w", ".git", has)))(t)) == 0 {
					t.Errorf("git has made no %s, so this shows nothing", has)
				}
				all, err := CloneFolder(filepath.Join(dir, "w", ".git"), dir)
				if err != nil {
					t.Errorf("%s: %v", how, err)
				}
				if want := map[string]int{"further work trees": 3, "much in a further work tree": 2, "modules": 4, "modules in a further tree": 4, "the same in a further tree": 2}[name]; len(all) != max(want, 1) {
					t.Errorf("it has %d folders of git's: %v", len(all), all)
				}
				if name == "a git that was ended" {
					continue // there git can do nothing
				}
				if out := sh(t, filepath.Join(dir, "w"), "git status --short >/dev/null 2>&1 && git rev-parse HEAD"); len(strings.TrimSpace(out)) != 40 {
					t.Errorf("git says %q", out)
				}
			}
		})
	}
	dir := t.TempDir()
	origin(t, dir)
	sh(t, dir, `git clone -q --mirror "file://$PWD/far.git" m.git && git -C m.git fetch -q --prune && git -C m.git gc -q && git clone -q --bare --depth=1 "file://$PWD/far.git" s.git && git init -q --bare e.git`)
	for _, name := range []string{"far.git", "m.git", "s.git", "e.git"} {
		if err := GitFolder(filepath.Join(dir, name), dir); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// What git knows, or could know one day, and what none of its own commands has made in such a folder: in none of the three kinds does
// Agenity run a git there.
func TestAFolderOfGitWithAnythingElseIsNotPlain(t *testing.T) {
	dir := t.TempDir()
	origin(t, dir)
	sh(t, dir, `git clone -q far.git w && git -C w worktree add -q ../tree && cp -r far.git other.git`)
	everywhere := map[string]string{
		"its settings elsewhere":          `printf '../other.git\n' >commondir`,
		"its settings in itself":          `printf '.\n' >commondir`,
		"a folder of git's in it":         `cp -r "$FAR" .git`,
		"a file that names another":       `printf 'gitdir: ../other.git\n' >.git`,
		"a link to another":               `ln -s ../other.git .git`,
		"addresses in the old way":        `mkdir remotes && printf 'URL: ext::x\n' >remotes/origin`,
		"addresses in the oldest way":     `mkdir -p branches && echo x >branches/origin`,
		"objects over http":               `mkdir -p objects/info && echo x >objects/info/http-alternates`,
		"objects in a folder of its own":  `mkdir objects/theirs`,
		"a name that git may know":        `: >STASH_HEAD`,
		"a list of tables elsewhere":      `mkdir -p reftable && echo ../../other.git/reftable/0x01-0x01-01.ref >reftable/tables.list`,
		"a folder that nobody knows":      `mkdir whatever`,
		"a name with another case":        `: >CommonDir`,
		"a name with a space at the end":  `: >'HEAD '`,
		"a name with a line in it":        "printf x >'HEAD\nx'",
		"a hook in a folder":              `mkdir -p hooks/more`,
		"a hook that is a link":           `ln -s ../config hooks/pre-commit`,
		"hooks elsewhere":                 `rm -rf hooks; ln -s "$FAR" hooks`,
		"settings that are a link":        `mv config ../settings; ln -s ../settings config`,
		"settings that are a folder":      `rm config; mkdir config`,
		"settings that nobody can read":   `printf '[core\n' >config`,
		"settings that are closed":        `chmod 0 config`,
		"settings that are a pipe":        `rm config; mkfifo config`,
		"a head that is a link":           `mv HEAD ORIG_HEAD; ln -s refs/heads/main HEAD`,
		"no head":                         `rm HEAD`,
		"a head that says nothing":        `echo nothing >HEAD`,
		"no objects":                      `mv objects ../objects`,
		"objects that are a link":         `mv objects ../objects; ln -s ../objects objects`,
		"a list of objects that is one":   `mkdir -p objects/info; ln -s "$FAR/config" objects/info/alternates`,
		"branches that are a link":        `mv refs ../refs; ln -s ../refs refs`,
		"a branch that is a link":         `ln -s ../../config refs/heads/x`,
		"a branch with a dot":             `: >refs/heads/.x`,
		"a folder of git's in the logs":   `mkdir -p logs && cp -r "$FAR" logs/x`,
		"one in the logs of branches":     `mkdir -p logs/refs && cp -r "$FAR" logs/refs/x`,
		"one among the branches":          `cp -r "$FAR" refs/heads/x`,
		"a log that is none":              `mkdir -p logs && cp config logs/HEAD`,
		"a branch that is none":           `cp config refs/heads/x`,
		"branches that are a file":        `rm -rf refs; : >refs`,
		"a folder that cannot be listed":  `chmod 0311 refs`,
		"all of it cannot be listed":      `chmod 0311 .`,
		"all of it is closed":             `chmod 0 .`,
		"it is a link":                    `at=$PWD; mv "$at" "$at.x"; ln -s "$at.x" "$at"`,
		"it is a file":                    `at=$PWD; mv "$at" "$at.x"; printf 'gitdir: %s\n' "$at.x" >"$at"`,
		"it is not there":                 `mv "$PWD" "$PWD.x"`,
		"a module that is not one":        `mkdir -p modules && : >modules/x`,
		"a further tree that is not one":  `mkdir -p worktrees && : >worktrees/x`,
		"a further tree of another":       `mkdir -p worktrees/x && cp HEAD worktrees/x/ && printf '/x/.git\n' >worktrees/x/gitdir && printf '../../../other.git\n' >worktrees/x/commondir`,
		"a further tree without its home": `mkdir -p worktrees/x && cp HEAD worktrees/x/ && printf '/x/.git\n' >worktrees/x/gitdir`,
		"a module with a further name":    `mkdir -p modules && cp -r "$FAR" modules/x && printf '../../../other.git\n' >modules/x/commondir`,
	}
	kinds := map[string]struct {
		from  string
		asks  func(dir, in string) error
		known []string // what belongs there in this kind
	}{
		"a copy":                 {"far.git", GitFolder, nil},
		"a repository served":    {"far.git", ServedFolder, nil},
		"the work of somebody":   {"w/.git", func(dir, in string) error { _, err := CloneFolder(dir, in); return err }, nil},
		"with a further tree":    {"w/.git", func(dir, in string) error { _, err := CloneFolder(dir, in); return err }, []string{}},
		"with a module in there": {"w/.git", func(dir, in string) error { _, err := CloneFolder(dir, in); return err }, []string{}},
	}
	// In a copy and in a repository that is served there is no work, and so nothing of it.
	only := map[string]string{"a file that nobody knows": `: >whatever`, "settings with another name": `cp config config.more`, "settings of a work tree": `cp config config.worktree`, "a module": `mkdir -p modules && cp -r "$FAR" modules/x`, "an index": `: >index`, "a merge": `cp HEAD MERGE_HEAD`}
	for kind, is := range kinds {
		lays := map[string]string{}
		for name, one := range everywhere {
			lays[name] = one
		}
		if is.from == "far.git" {
			for name, one := range only {
				lays[name] = one
			}
		}
		lays[""] = ":"
		for name, lay := range lays {
			t.Run(kind+"/"+name, func(t *testing.T) {
				t.Parallel()
				in := t.TempDir()
				t.Cleanup(func() { sh(t, in, `chmod -R u+rwX . 2>/dev/null; :`) })
				sh(t, in, `cp -r "`+dir+`/other.git" . && cp -r "`+dir+`/`+is.from+`" one`)
				at, within := filepath.Join(in, "one"), "one"
				switch kind {
				case "with a further tree":
					if strings.Contains(lay, "config") || strings.Contains(lay, "objects") || strings.Contains(lay, "hooks") || strings.Contains(lay, "branches/") || strings.Contains(lay, "worktrees") || strings.Contains(lay, "refs") || name == "its settings elsewhere" || name == "it is not there" {
						return // a further tree has none of these, and its home is measured with the others
					}
					within = "one/worktrees/tree"
				case "with a module in there":
					if name == "it is not there" {
						return
					}
					sh(t, in, `mkdir -p one/modules/mod && cp -r other.git one/modules/mod/ule`)
					within = "one/modules/mod/ule"
				}
				sh(t, filepath.Join(in, within), `export FAR="`+dir+`/other.git"; `+lay)
				err := is.asks(at, in)
				if name == "" && err != nil {
					t.Errorf("as it was made: %v", err)
				} else if name != "" && !errors.As(err, &NotPlain{}) {
					t.Errorf("it is taken for a plain one: %v", err)
				}
			})
		}
	}
	if syscall.Getuid() == 0 {
		t.Log("nothing is closed for root")
	}
}

// Only what git writes into a file called .git is taken for one, byte for byte.
func TestAFileThatNamesAFolderOfGit(t *testing.T) {
	dir := must(filepath.EvalSymlinks(t.TempDir()))(t)
	origin(t, dir)
	sh(t, dir, `git clone -q far.git w && cd w && git worktree add -q tree && git submodule -q add "$OLDPWD/far.git" mod/ule`)
	all := must(CloneFolder(filepath.Join(dir, "w", ".git"), dir))(t)
	names := func(at string) bool {
		t.Helper()
		for _, f := range all {
			if is, err := f.IsNamedIn(at); err != nil {
				t.Error(err)
			} else if is {
				return true
			}
		}
		return false
	}
	if !names(filepath.Join(dir, "w", "tree")) || !names(filepath.Join(dir, "w", "mod", "ule")) {
		t.Error("what git has written is not taken for it")
	}
	at, tree := filepath.Join(dir, "w", "tree"), filepath.Join(dir, "w", ".git", "worktrees", "tree")
	for _, text := range []string{"", tree + "\n", "gitdir: " + tree, "gitdir: " + tree + " \n", "gitdir:  " + tree + "\n", "gitdir: " + tree + "\n\n", "gitdir: " + tree + "\r\n", "gitdir: " + tree + "/\n",
		"gitdir: " + tree + "\x00more\n", "gitdir: " + tree + "\t\n", "gitdir:" + tree + "\n", "gitdir: ../.git/worktrees/./tree\n", "gitdir: ../../other.git\n", "gitdir: " + dir + "/far.git\n"} {
		if err := os.WriteFile(filepath.Join(at, ".git"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if names(at) {
			t.Errorf("%q is taken for what git writes", text)
		}
	}
}

func must[T any](v T, err error) func(t *testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// Of the further folders from which a clone takes objects one stays that lies where it may and has all that it has itself. What leads on from there,
// with a list of its own or with a link, would lead anywhere.
func TestAFurtherFolderOfObjectsLeadsNowhereElse(t *testing.T) {
	for name, one := range map[string]struct {
		lay   string
		stays bool
	}{
		"as git makes it":          {`:`, true},
		"it has a list of its own": {`mkdir -p in/first/.git/objects/info && printf '%s\n' "$PWD/far.git/objects" >in/first/.git/objects/info/alternates`, false},
		"it has a link":            {`ln -s "$PWD/far.git/objects/pack" in/first/.git/objects/zz`, false},
		"all of it is a link":      {`rm -rf in/first/.git/objects && ln -s "$PWD/far.git/objects" in/first/.git/objects`, false},
		"it lies elsewhere":        {`printf '%s\n' "$PWD/far.git/objects" >in/w/.git/objects/info/alternates`, false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			origin(t, dir)
			sh(t, dir, `mkdir in && mv first in/ && git clone -q --shared in/first in/w && `+one.lay)
			if _, err := CloneFolder(filepath.Join(dir, "in", "w", ".git"), filepath.Join(dir, "in")); err != nil {
				t.Fatal(err)
			}
			_, err := os.Stat(filepath.Join(dir, "in", "w", ".git", "objects", "info", "alternates"))
			if (err == nil) != one.stays {
				t.Errorf("the line stays: %v", err)
			}
			if one.stays {
				sh(t, dir, `git -C in/w fsck && git -C in/w log --stat`)
			}
		})
	}
}

// What people, their editors and agents lay beside the files of git's gets another name, and the work in there can be taken along. What git looks
// for by itself is never among it.
func TestAPlainFileBesideThoseOfGitGetsAnotherName(t *testing.T) {
	laid := []string{"MSG", "commit-msg.txt", ".COMMIT_EDITMSG.swp", "config.bak", "a name with spaces (2).txt", "HEAD~", "x"}
	for _, top := range []string{".git", ".git/worktrees/side", ".git/modules/mod"} {
		t.Run(top, func(t *testing.T) {
			dir := t.TempDir()
			origin(t, dir)
			sh(t, dir, `git clone -q far.git w && cd w && git worktree add -q -b side ../side && git submodule -q add "$OLDPWD/far.git" mod && git commit -qm mod && mkdir -p .git/hooks/_ && : >.git/hooks/_/husky.sh && : >.git/hooks/.pre-commit.swp`)
			at := filepath.Join(dir, "w", filepath.FromSlash(top))
			for round := 1; round <= 2; round++ {
				for _, name := range laid {
					if err := os.WriteFile(filepath.Join(at, name), []byte(name+strings.Repeat("!", round)), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				for range 2 { // the second time it is as git and Agenity have made it
					if _, err := CloneFolder(filepath.Join(dir, "w", ".git"), dir); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, name := range laid {
				if _, err := os.Lstat(filepath.Join(at, name)); err == nil {
					t.Errorf("%q is where it was", name)
				}
				for end, want := range map[string]string{".before": name + "!", ".before.2": name + "!!"} {
					if b, err := os.ReadFile(filepath.Join(at, name+end)); err != nil || string(b) != want {
						t.Errorf("%q holds %q, %v", name+end, b, err)
					}
				}
			}
			if out := sh(t, filepath.Join(dir, "w"), `git status --short && git log --oneline && git -C ../side status --short && git -C mod rev-parse HEAD`); out == "" {
				t.Error("git says nothing")
			}
		})
	}
	for _, name := range []string{"commondir", "CommonDir", "gitdir", ".Git", "head", "Config", "config.Worktree", "REFS", "Packed-Refs", "index.LOCK", "remotes", "worktrees", "modules", "Shallow", "NEW_HEAD", "BISECT_MORE", "HEAD ", "HEAD.", "MSG\n", "\u200cHEAD"} {
		t.Run("not "+name, func(t *testing.T) {
			dir := t.TempDir()
			origin(t, dir)
			sh(t, dir, `git clone -q far.git w`)
			at := filepath.Join(dir, "w", ".git", name)
			if err := os.WriteFile(at, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := CloneFolder(filepath.Dir(at), dir); !errors.As(err, &NotPlain{}) {
				t.Errorf("it is taken for a plain one: %v", err)
			} else if b, err := os.ReadFile(at); err != nil || string(b) != "x" {
				t.Errorf("it was touched: %q, %v", b, err)
			}
		})
	}
}
