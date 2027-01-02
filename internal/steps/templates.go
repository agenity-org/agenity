package steps

import (
	"embed"
	"strings"
)

//go:embed templates/*.sh
var programs embed.FS

// Template is a step that only lacks what a person has to fill in.
type Template struct {
	Title string `json:"title"`
	Step  Step   `json:"step"`
	// Key says how one makes a key that can do only this.
	Key string `json:"key"`
}

var offered []func(repository string) []Template

// Offer adds templates that belong to a provider. They lie in its folder in connectors/, and come first. It is called before
// the program begins. repository is owner/name.
func Offer(templates func(repository string) []Template) { offered = append(offered, templates) }

// PathOf is owner/name of a project by the address of its repository.
func PathOf(repo string) string {
	_, path, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(repo, "https://"), "http://"), "/")
	return strings.TrimSuffix(path, ".git")
}

// Templates are the first ones, for a project, with those that come with the programs of connectors. {NAME} in Does, Place and Hosts is the
// setting of that name.
func Templates(repo string, brought ...Template) []Template {
	text := func(name string) Program {
		is, _ := programs.ReadFile("templates/" + name + ".sh")
		return Program{Text: string(is)}
	}
	first := []Template{}
	for _, offers := range offered {
		first = append(first, offers(PathOf(repo))...)
	}
	return append(append(first, brought...), []Template{
		{Title: "Run a command on a server", Key: "A new pair for this alone: `ssh-keygen -t ed25519`. On the server write the public one into ~/.ssh/authorized_keys of an account that may do little, with `restrict` in front of it: then it opens no other way.",
			Step: Step{Name: "run-on-server", Does: "Runs one of these commands on {SERVER} and shows what it says.", Program: text("run-on-server"),
				Values: []Value{{Name: "REMOTE_COMMAND", About: "The command", Kind: List, Of: []string{"uptime", "df -h"}}},
				Settings: []Setting{{Name: "SERVER", About: "The name of the server"}, {Name: "SERVER_PORT", About: "Its port for ssh", Text: "22"}, {Name: "SERVER_USER", About: "The account there"},
					{Name: "SERVER_KEY", About: "The key by which the server is known: a line of `ssh-keyscan <server>` without the name in front, compared with what stands on the server itself"}},
				Keys: []Key{{Name: "SSH_KEY", About: "The private key of that account", File: true}}, Hosts: []string{"{SERVER}:{SERVER_PORT}"}, Place: "{SERVER}", Minutes: 5}},
	}...)
}

// filled puts the settings where {NAME} stands for one.
func (s Step) filled() Step {
	var all []string
	for _, t := range s.Settings {
		all = append(all, "{"+t.Name+"}", t.Text)
	}
	in := strings.NewReplacer(all...)
	s.Does, s.Place, s.Back = in.Replace(s.Does), in.Replace(s.Place), in.Replace(s.Back)
	hosts := make([]string, 0, len(s.Hosts))
	for _, host := range s.Hosts {
		hosts = append(hosts, strings.ToLower(strings.TrimSuffix(in.Replace(host), ":443")))
	}
	if s.Hosts = hosts; len(hosts) == 0 {
		s.Hosts = nil
	}
	return s
}
