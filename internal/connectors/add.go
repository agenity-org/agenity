package connectors

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/agenity-org/agenity/internal/register"
)

// How a person brings a connector of their own. First its folder is read and tried, and only a yes to that very folder
// puts it on the shelf: what a person sees before the yes is what the folder does after it.

// Read makes a folder a connector that can be tried. accounts are what the person has typed for it, by Ask.ID and as the
// file names them. They are kept nowhere.
func (s *Shelf) Read(files Files, values, accounts map[string]string) (it Item, err error) {
	if err := files.Check(); err != nil {
		return it, err
	}
	b, ok := files[FileName]
	if !ok {
		return it, fmt.Errorf("there is no file %s in it", FileName)
	}
	if it, err = itemOf(files, b); err != nil {
		return it, fmt.Errorf("%s: %w", FileName, err)
	}
	if err := it.standsAlone(); err != nil {
		return it, fmt.Errorf("%s: %w", FileName, err)
	}
	if err := it.ofPerson(); err != nil {
		return it, fmt.Errorf("%s: %w", FileName, err)
	}
	if it.Adapter != "" && len(files[it.Adapter]) == 0 {
		return it, fmt.Errorf("adapter: there is no file %s in it", it.Adapter)
	}
	if values == nil {
		values = map[string]string{}
	}
	if err := it.fits(values); err != nil {
		return it, err
	}
	before, there := s.Get(it.ID)
	if there && before.Origin != Own {
		return it, fmt.Errorf("there is a connector %s already, and it does not come from a person. Give yours another id", it.ID)
	}
	if err := s.apart(it, before); err != nil {
		return it, fmt.Errorf("%s: %w", FileName, err)
	}
	if there {
		it.Off = before.Off
		for id, v := range before.Values {
			if values[id] == "" {
				values[id] = v
			}
		}
	}
	it.Origin, it.Values, it.trial = Own, values, map[string]string{}
	it.scope()
	for id, v := range accounts {
		it.trial[it.ID+"."+id] = v
	}
	_, _, err = it.tells()
	return it, err
}

// apart says what is wrong when a connector would take the place of something that is here, or could be taken for it. What
// its version before gives is its own. A service that is switched off is here too: somebody can switch it on again.
func (s *Shelf) apart(it, before Item) error {
	ids, names := register.Current().IDs(), map[string]string{}
	for _, g := range before.Gives {
		delete(ids, g.ID)
	}
	for _, o := range s.All() {
		if o.ID == it.ID {
			continue
		}
		if err := it.sharesVariable(&o.Connector); err != nil {
			return err
		}
		ids[o.ID], names[plain(o.Name)] = true, o.Name
		for _, g := range o.Gives {
			if ids[g.ID] = true; o.Origin != Own { // people can call two of theirs the same
				names[plain(g.Name)] = g.Name
			}
		}
	}
	is := []head{{ID: it.ID, Name: it.Name}}
	for _, g := range it.Gives {
		is = append(is, g.head)
	}
	for _, one := range is {
		if ids[one.ID] {
			return fmt.Errorf("the id %s is that of something else here. Give yours another one", one.ID)
		}
		if of := names[plain(one.Name)]; of != "" {
			return fmt.Errorf("the name %q is that of something else here, %q. Give yours another one", one.Name, of)
		}
	}
	return nil
}

// plain is what stays of a name when nobody looks closely: its letters and digits, all small.
func plain(name string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, name)
}

// Sum is that of its folder. A yes names it.
func (it Item) Sum() string { return it.sum }

// Yes puts a connector that a person has read and tried on the shelf, in the place of an earlier one of the same id.
func (s *Shelf) Yes(it Item, from, by string) error {
	if it.Origin != Own || it.trial == nil {
		return errors.New("only what was read and tried can be added")
	}
	s.mu.Lock()
	defer s.tell()
	defer s.mu.Unlock()
	if s.dir == "" {
		return errors.New("this Agenity has no folder for what is connected")
	}
	folder := filepath.Join(s.dir, "folders", it.ID)
	fresh, old := folder+".new", folder+".old"
	if err := errors.Join(os.RemoveAll(fresh), os.RemoveAll(old)); err != nil {
		return err
	}
	if err := it.files.Write(fresh, it.Adapter); err != nil {
		return errors.Join(err, os.RemoveAll(fresh))
	}
	k := it.Kept
	k.From, k.By, k.At, k.Sum = from, by, now(), it.sum
	had := os.Rename(folder, old) == nil
	err := os.Rename(fresh, folder)
	if err == nil {
		err = s.keep(it.ID, &k)
	}
	if err != nil {
		if had {
			err = errors.Join(err, os.RemoveAll(folder), os.Rename(old, folder))
		}
		return err
	}
	delete(s.trouble, it.ID)
	return os.RemoveAll(old)
}

// Remove takes a connector of a person off the shelf. Its accounts are in the store of accounts, and whoever calls this
// takes them out there.
func (s *Shelf) Remove(id string) error {
	it, ok := s.Get(id)
	if !ok || it.Origin != Own {
		return fmt.Errorf("there is no connector %s that a person has added. Others can be switched off", id)
	}
	s.mu.Lock()
	defer s.tell()
	defer s.mu.Unlock()
	if err := s.keep(id, nil); err != nil {
		return err
	}
	delete(s.trouble, id)
	return os.RemoveAll(filepath.Join(s.dir, "folders", id))
}

// Calls are the hosts that a connector and its adapter talk with, as far as they are known now: those of its file, and those where
// people sign in for it. {field} is one that a person has still to type.
func (it Item) Calls() []string {
	all := append(it.inFile(), it.signsIn...)
	slices.Sort(all)
	return slices.Compact(all)
}

func (it Item) inFile() (all []string) {
	for _, to := range it.addresses() {
		host := to.origin(it.Values)
		if host == "" {
			host = inBraces.FindString(to.address)
		}
		if host != "" && !slices.Contains(all, host) {
			all = append(all, host)
		}
	}
	for _, g := range it.Gives {
		if g.Way != nil {
			all = append(all, g.Way.host(g.Address, it.Values))
		}
	}
	slices.Sort(all)
	return slices.Compact(all)
}
