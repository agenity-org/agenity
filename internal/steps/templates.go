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

// Templates are the first ones, for a project. {NAME} in Does, Place and Hosts is the setting of that name.
func Templates(repo string) []Template {
	text := func(name string) Program {
		is, _ := programs.ReadFile("templates/" + name + ".sh")
		return Program{Text: string(is)}
	}
	_, path, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(repo, "https://"), "http://"), "/")
	path = strings.TrimSuffix(path, ".git")
	image := strings.ToLower(path)
	version := Value{Name: "APP_VERSION", About: "The version", Kind: Version}
	commit := Value{Name: "APP_COMMIT", About: "The newest commit of the main branch whose checks are green", Kind: Commit}
	registry := []Setting{{Name: "REGISTRY", About: "The registry", Text: "ghcr.io"}, {Name: "IMAGE", About: "The name of the image there", Text: image},
		{Name: "REGISTRY_USER", About: "The account of the password"}, {Name: "IMAGE_FILE", About: "The file with the image that the command makes", Text: "dist/image.tar"}}
	cluster := []Setting{{Name: "CLUSTER", About: "Its address, with the port, as it stands in the kubeconfig without https://"}, {Name: "NAMESPACE", About: "The namespace"}, {Name: "RELEASE", About: "The name of the release in Helm"}}
	kubeconfig := []Key{{Name: "KUBECONFIG", About: "The kubeconfig of an account for this namespace alone", File: true}}
	first := []Template{}
	for _, offers := range offered {
		first = append(first, offers(path)...)
	}
	return append(first, []Template{
		{Title: "Push an image into a registry", Key: "An account that can only push this image. ghcr.io takes a token (classic) with nothing but “write:packages”, and no other kind.",
			Step: Step{Name: "push-image", Does: "Pushes the image of the project as {REGISTRY}/{IMAGE}.", Program: text("push-image"),
				Values: []Value{version, commit}, Settings: registry, Keys: []Key{{Name: "REGISTRY_PASSWORD", About: "Pushes this image"}}, Tools: []string{"crane"}, Hosts: []string{"{REGISTRY}"},
				Work: &Work{Make: "image", Files: []string{"dist/image.tar"}}, Place: "{REGISTRY}/{IMAGE}", Minutes: 15, Back: "Nothing runs it yet. Whoever has pulled it keeps it, so push the next version."}},
		{Title: "Lay a version onto a Kubernetes cluster", Key: "A service account with a role in this one namespace, and a kubeconfig with its token: `kubectl create token <name> --duration=720h`. In the cluster of Agenity itself a mounted token that the cluster renews is better, see the record 0059.",
			Step: Step{Name: "lay-version", Does: "Lays a version of {RELEASE} into the namespace {NAMESPACE} of the cluster {CLUSTER}.", Program: text("lay-version"),
				Values:   []Value{version, commit},
				Settings: append(cluster[:3:3], Setting{Name: "CHART", About: "The folder of the chart in the project", Text: "chart"}, Setting{Name: "VERSION_VALUE", About: "The value of the chart that is the version", Text: "image.tag"}),
				Keys:     kubeconfig, Tools: []string{"helm"}, Hosts: []string{"{CLUSTER}"}, Work: &Work{Files: []string{"chart"}}, Place: "{RELEASE} in {NAMESPACE} on {CLUSTER}", Minutes: 10}},
		{Title: "Go back to the version before on a Kubernetes cluster", Key: "The same as for laying a version there.",
			Step: Step{Name: "back-to-version-before", Does: "Brings back the version of {RELEASE} that was in the namespace {NAMESPACE} of {CLUSTER} before the last one.", Program: text("back-to-version-before"),
				Settings: cluster[:3:3], Keys: kubeconfig, Tools: []string{"helm"}, Hosts: []string{"{CLUSTER}"}, Place: "{RELEASE} in {NAMESPACE} on {CLUSTER}", Minutes: 10, Undoes: "lay-version"}},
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
