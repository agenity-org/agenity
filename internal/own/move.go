package own

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// before is about.json of something that was kept in the clear, until 31 December 2026 (docs/adr/0031).
type before struct {
	ID     string    `json:"id"`
	Person string    `json:"person"`
	Text   string    `json:"text"`
	From   string    `json:"from"`
	Team   string    `json:"team"`
	Ticket int       `json:"ticket"`
	Repo   string    `json:"repo"`
	At     time.Time `json:"at"`
	Kept   time.Time `json:"kept"`
	Files  []File    `json:"files"`
}

// TakeIn moves in what a version before has kept in the clear in this folder. Each thing is read back
// before its old folder goes. What cannot be moved stays where it is, for the next start. address makes
// the address of a project out of that of a repository, and whoIs says who a person of then is now, see Settles.
func (o *Own) TakeIn(folder string, address func(string) string, whoIs func(id string, at time.Time) string) (moved int, err error) {
	all, no := os.ReadDir(folder)
	if errors.Is(no, fs.ErrNotExist) {
		return 0, nil
	}
	err = no
	for _, e := range all {
		if !e.IsDir() || strings.HasSuffix(e.Name(), ".part") {
			continue
		}
		at := filepath.Join(folder, e.Name())
		if no := o.takesIn(at, e.Name(), address, whoIs); no != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", e.Name(), no))
			continue
		}
		if no := os.RemoveAll(at); no != nil {
			err = errors.Join(err, no)
			continue
		}
		moved++
	}
	_ = os.Remove(folder) // when nothing is left in it
	return moved, err
}

func (o *Own) takesIn(at, name string, address func(string) string, whoIs func(id string, at time.Time) string) error {
	text, err := os.ReadFile(filepath.Join(at, "about.json"))
	if err != nil {
		return err
	}
	var is before
	if err := json.Unmarshal(text, &is); err != nil {
		return err
	}
	if is.ID != name {
		return errors.New("it is called otherwise than its folder")
	}
	is.Person = whoIs(is.Person, is.Kept)
	files := make([][]byte, len(is.Files))
	for i, f := range is.Files {
		if !filepath.IsLocal(filepath.FromSlash(f.Name)) {
			return errors.New("a file leads out of the folder")
		}
		if files[i], err = os.ReadFile(filepath.Join(at, "files", filepath.FromSlash(f.Name))); err != nil {
			return err
		}
	}
	if err := o.keeps(is.Person, Thing{ID: is.ID, Text: is.Text, Project: address(is.Repo), Team: is.Team, Ticket: is.Ticket, Message: is.ID, From: is.From, At: is.At, Noted: is.Kept, Here: time.Now().UTC(), Files: is.Files}, files); err != nil {
		return err
	}
	// From the disk, and not from what is open.
	v, err := openVault(filepath.Join(o.dir, folderOf(is.Person)), is.Person, o.places())
	if err != nil {
		return err
	}
	if v == nil || v.things[is.ID].Text != is.Text || len(v.things[is.ID].Files) != len(files) {
		return errors.New("it was not there when it was read back")
	}
	for i := range files {
		if back, err := v.read(v.things[is.ID].number + "." + strconv.Itoa(i)); err != nil || !bytes.Equal(back, files[i]) {
			return errors.Join(err, errors.New("a file was not the same when it was read back"))
		}
	}
	return nil
}

// Along writes all that a person has into one file that opens without Agenity: a page of text to read,
// the same for a program, and the files.
func (o *Own) Along(person string, to io.Writer) error {
	all, err := o.All(person)
	if err != nil {
		return err
	}
	z := zip.NewWriter(to)
	put := func(name string, content []byte, at time.Time) {
		if err != nil {
			return
		}
		var w io.Writer
		if w, err = z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: at}); err == nil {
			_, err = w.Write(content)
		}
	}
	var text strings.Builder
	text.WriteString("# What Agenity knows about me\n\n## What I have said\n\n")
	for _, t := range all {
		if t.Kind == Said {
			where := "everywhere"
			if t.Project != "" {
				where = "in " + t.Project
			}
			fmt.Fprintf(&text, "- “%s” (%s, %s)\n", strings.Join(strings.Fields(t.Text), " "), said(t), where)
		}
	}
	text.WriteString("\n## What I have kept\n\n")
	for _, t := range all {
		if t.Kind != Kept || t.Only == Nobody { // a draft is nothing that they have kept
			continue
		}
		fmt.Fprintf(&text, "- %s (%s, %s)\n", strings.Join(strings.Fields(t.Text), " "), t.From, said(t))
		for n := range t.Files {
			name, content, no := o.File(person, t.ID, n)
			if no != nil {
				return no
			}
			inside := path.Join("files", path.Base(t.ID), path.Clean("/"+filepath.ToSlash(name)))
			fmt.Fprintf(&text, "  - %s\n", inside)
			put(inside, content, t.Noted)
		}
	}
	put("mine.md", []byte(text.String()), time.Now())
	list, no := json.MarshalIndent(all, "", "  ")
	put("mine.json", append(list, '\n'), time.Now())
	return errors.Join(err, no, z.Close())
}
