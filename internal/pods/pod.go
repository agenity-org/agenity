package pods

import (
	"cmp"
	"fmt"
	"maps"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

// The parts of a Pod that this program reads. It writes only the form below.
type (
	object = map[string]any

	pod struct {
		Metadata struct {
			Name              string            `json:"name"`
			UID               string            `json:"uid"`
			ResourceVersion   string            `json:"resourceVersion"`
			Labels            map[string]string `json:"labels"`
			Annotations       map[string]string `json:"annotations"`
			DeletionTimestamp *time.Time        `json:"deletionTimestamp"`
			Grace             int64             `json:"deletionGracePeriodSeconds"`
		} `json:"metadata"`
		Spec struct {
			Containers []struct {
				Resources struct {
					Limits map[string]string `json:"limits"`
				} `json:"resources"`
			} `json:"containers"`
		} `json:"spec"`
		Status struct {
			Phase      string `json:"phase"`
			Reason     string `json:"reason"`
			Message    string `json:"message"`
			PodIP      string `json:"podIP"`
			Conditions []struct {
				Type    string `json:"type"`
				Status  string `json:"status"`
				Reason  string `json:"reason"`
				Message string `json:"message"`
			} `json:"conditions"`
			ContainerStatuses []struct {
				Ready bool           `json:"ready"`
				State containerState `json:"state"`
			} `json:"containerStatuses"`
		} `json:"status"`
	}
	containerState struct {
		Waiting *struct {
			Reason  string `json:"reason"`
			Message string `json:"message"`
		} `json:"waiting"`
		Terminated *struct {
			ExitCode   int       `json:"exitCode"`
			Reason     string    `json:"reason"`
			Message    string    `json:"message"`
			FinishedAt time.Time `json:"finishedAt"`
		} `json:"terminated"`
	}
)

// What the Pods of this program are known by.
const (
	labelOwner = "agenity.org/pods-of" // whose Pods: the name of the installation
	labelOrder = "agenity.org/order"   //
	labelKind  = "agenity.org/runs"    // an agent or a program, for the network policies
	// labelAccount is the account whose sign-in the Pod works with. By it the Pods of one
	// account find each other.
	labelAccount = "agenity.org/account"
	labelPart    = "app.kubernetes.io/component"
	partValue    = "agent-pod"        // by it a cluster tells what an agent uses from what Agenity itself does
	noteName     = "agenity.org/name" // what people call it
	notePort     = "agenity.org/port" //
	prefix       = "agenity-"         // of the name of a Pod
	workspace    = "/workspace"       //
	homeFolder   = "/home/agent"      // of the image of agents
	claude       = homeFolder + "/.claude"
	claudeMost   = "512Mi" // its settings and conversations, besides the sign-in
	signIns      = "sign-in"

	// The kinds of labelKind.
	agent   = "agent"
	program = "program" // one of the other images of the settings
	job     = "job"     // see jobForm

	// overDisk is how much more a job can write than it may, in MB. Its own first process ends the step
	// that does it, and says so. The cluster, which ends all of the Pod, is the second one.
	overDisk = 1 << 10

	// silent is for how many seconds the cluster lets a Pod wait for a computer that does not answer.
	// By itself it lets it wait for 300, and a person waits for the agent as long.
	silent = 60
)

func kindOf(o places.Order) string {
	switch {
	case o.Job:
		return job
	case o.Image != "":
		return program
	}
	return agent
}

// form is the one form that a Pod of this program has. From an order come the image out of the
// list of the settings, the size, the arguments and the variables, and nothing else.
func (s *Settings) form(o places.Order) (object, error) {
	no := func(code, field, message string) (object, error) {
		return nil, &places.Refusal{Code: code, Field: field, Message: message}
	}
	if err := cmp.Or(o.Check(), places.OnKubernetes(o)); err != nil {
		return nil, err
	}
	image, kind := o.Image, kindOf(o)
	if image == "" {
		image = s.AgentImage
	} else if !slices.Contains(s.Images, image) {
		return no(places.NotAllowed, "image", fmt.Sprintf("The settings of this installation do not have the image %q.", o.Image))
	}
	switch {
	case s.CPUs > 0 && o.CPUs > s.CPUs:
		return no(places.BadOrder, "cpus", fmt.Sprintf("This installation gives a program at most %d processors.", s.CPUs))
	case s.MemoryMiB > 0 && o.MemoryMiB > s.MemoryMiB:
		return no(places.BadOrder, "memory_mib", fmt.Sprintf("This installation gives a program at most %d MB of memory.", s.MemoryMiB))
	case kind == job && mebibytes(s.disk()) > 0 && o.DiskMiB > mebibytes(s.disk()):
		return no(places.BadOrder, "disk_mib", fmt.Sprintf("This installation gives a program at most %s of disk space.", inWords(s.disk())))
	case o.SignIn != "" && (s.SignIns == "" && !s.Accounts || kind != agent):
		return no(places.NotAllowed, "sign_in", "This installation has no sign-in for this program.")
	case o.Port < 0 || o.Port > 65535 || o.Port > 0 && o.Port < 1024:
		return no(places.BadOrder, "port", "A program without the rights of root takes requests at a port from 1024 on.")
	case o.Ready != "" && (o.Port == 0 || !strings.HasPrefix(o.Ready, "/")):
		return no(places.BadOrder, "ready", "The path for ready begins with / and needs a port.")
	}

	milliCPU, memoryMiB := s.size(o, kind)
	disk := func(name, most string) object {
		return object{"name": name, "emptyDir": object{"sizeLimit": most}}
	}
	container := object{
		"name": "main", "image": image, "workingDir": workspace,
		"resources": object{
			"requests": object{"cpu": fmt.Sprintf("%dm", milliCPU), "memory": fmt.Sprintf("%dMi", memoryMiB)},
			"limits":   object{"cpu": strconv.Itoa(o.CPUs), "memory": fmt.Sprintf("%dMi", o.MemoryMiB), "ephemeral-storage": s.disk()},
		},
		"securityContext": object{
			"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true, "privileged": false,
			"capabilities": object{"drop": []string{"ALL"}},
		},
		"volumeMounts": []object{
			{"name": "workspace", "mountPath": workspace}, {"name": "home", "mountPath": homeFolder}, {"name": "tmp", "mountPath": "/tmp"},
		},
		"terminationMessagePolicy": "FallbackToLogsOnError", // see Pods.Log
	}
	volumes := []object{disk("workspace", s.disk()), disk("home", s.disk()), disk("tmp", s.disk())}
	if kind == agent {
		// A person signs in to Claude there, or to the maker of another program. That stays in memory, and on no disk of a node.
		container["volumeMounts"] = append(container["volumeMounts"].([]object), object{"name": "claude", "mountPath": claude})
		volumes = append(volumes, object{"name": "claude", "emptyDir": object{"medium": "Memory", "sizeLimit": claudeMost}})
	}
	if o.SignIn != "" {
		// The folder of one account, in which its program reads and renews the sign-in itself, as
		// it does beside Agenity. Of the others the Pod sees nothing. Its name is the same for all programs.
		claim, folder := s.SignIns, o.SignIn+"/.claude"
		if s.Accounts {
			claim, folder = s.claimOf(o.SignIn), ".claude" // the root of a disk has a folder of its own, lost+found
		}
		container["volumeMounts"] = append(container["volumeMounts"].([]object), object{"name": signIns, "mountPath": places.SignInAt, "subPath": folder})
		volumes = append(volumes, object{"name": signIns, "persistentVolumeClaim": object{"claimName": claim}})
	}
	if len(o.Arguments) > 0 {
		container["args"] = o.Arguments
	}
	if len(o.Settings) > 0 {
		var env []object
		for _, name := range slices.Sorted(maps.Keys(o.Settings)) {
			// $(X) would put another variable there.
			env = append(env, object{"name": name, "value": strings.ReplaceAll(o.Settings[name], "$(", "$$(")})
		}
		container["env"] = env
	}
	notes := object{noteName: o.Name}
	if o.Port > 0 {
		notes[notePort] = strconv.Itoa(o.Port)
		container["ports"] = []object{{"containerPort": o.Port}}
		probe := object{"periodSeconds": 3, "tcpSocket": object{"port": o.Port}}
		if o.Ready != "" {
			probe = object{"periodSeconds": 3, "httpGet": object{"port": o.Port, "path": o.Ready}}
		}
		container["readinessProbe"] = probe
	}
	spec := object{
		"restartPolicy":                 "Never", // an agent that ended says so, and the lead decides
		"automountServiceAccountToken":  false,
		"enableServiceLinks":            false, // they name other services of the namespace
		"terminationGracePeriodSeconds": 20,
		"securityContext": object{
			"runAsNonRoot": true, "runAsUser": 1000, "runAsGroup": 1000, "fsGroup": 1000,
			"seccompProfile": object{"type": "RuntimeDefault"},
		},
		"containers": []object{container},
		"volumes":    volumes,
	}
	labels := object{
		labelOwner: s.Owner, labelOrder: o.ID, labelKind: kind, labelPart: partValue,
		"app.kubernetes.io/name": "agenity-" + kind, "app.kubernetes.io/managed-by": "agenity",
	}
	with := s.Beside
	if o.SignIn != "" && s.Accounts {
		// The labels are on the Pod itself too. So the first one of an account may go anywhere: the
		// scheduler lets a Pod pass that nobody matches yet, when it matches itself.
		with = s.ofAccount(o.SignIn)
		labels[labelAccount] = o.SignIn
	}
	if o.SignIn != "" && len(with) > 0 {
		// The claim alone does not do that: elsewhere the Pod would wait for its volume for ever.
		spec["affinity"] = object{"podAffinity": object{"requiredDuringSchedulingIgnoredDuringExecution": []object{
			{"topologyKey": "kubernetes.io/hostname", "labelSelector": object{"matchLabels": with}},
		}}}
	}
	if o.SignIn == "" { // else no other computer can take it, and it goes on when that one is back
		away := func(taint string) object {
			return object{"key": "node.kubernetes.io/" + taint, "operator": "Exists", "effect": "NoExecute", "tolerationSeconds": silent}
		}
		spec["tolerations"] = []object{away("unreachable"), away("not-ready")}
	}
	if o.SignIn != "" {
		// Else the cluster opens every file of the volume for the group again at each start, also the
		// sign-in, while the other Pods work with it.
		spec["securityContext"].(object)["fsGroupChangePolicy"] = "OnRootMismatch"
	}
	if kind == job {
		jobForm(o, spec, container)
	}
	if o.Processor != "" {
		spec["nodeSelector"] = object{"kubernetes.io/arch": o.Processor}
	}
	if !o.Stays {
		spec["activeDeadlineSeconds"] = max(int(o.EndsAfter/time.Second), 1)
	}
	if len(s.PullSecrets) > 0 {
		var all []object
		for _, name := range s.PullSecrets {
			all = append(all, object{"name": name})
		}
		spec["imagePullSecrets"] = all
	}
	return object{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": object{
			"name":        prefix + o.ID,
			"labels":      labels,
			"annotations": notes,
		},
		"spec": spec,
	}, nil
}

// jobForm makes a job of the form: the same container as podman makes on a computer
// (places.Podman), with no name server and, by the network policy for its label, nobody to reach but
// the one port of Agenity where it calls.
func jobForm(o places.Order, spec, container object) {
	most := fmt.Sprintf("%dMi", o.DiskMiB+overDisk)
	container["command"], container["workingDir"] = []string{places.JobProgram}, places.JobFolder
	container["volumeMounts"] = []object{{"name": "home", "mountPath": places.JobFolder}, {"name": "tmp", "mountPath": "/tmp"}}
	for _, of := range []string{"requests", "limits"} { // it gets a computer that has the room
		container["resources"].(object)[of].(object)["ephemeral-storage"] = most
	}
	spec["volumes"] = []object{
		{"name": "home", "emptyDir": object{"sizeLimit": most}},
		{"name": "tmp", "emptyDir": object{"medium": "Memory", "sizeLimit": fmt.Sprintf("%dMi", places.JobTmp)}},
	}
	// It asks nobody for a name: a question for one is a way out too. Where Agenity is, it has as an
	// address. Kubernetes wants one server, and there is none at this one.
	spec["dnsPolicy"], spec["dnsConfig"] = "None", object{"nameservers": []string{"127.0.0.1"}}
	spec["terminationGracePeriodSeconds"] = 1 // it has nothing to save
}

func (s *Settings) disk() string { return cmp.Or(s.Disk, "10Gi") }

// why is what a container of the cluster waits for, in words for people.
var why = map[string]string{
	"ErrImagePull":               "The cluster cannot fetch the image.",
	"ImagePullBackOff":           "The cluster cannot fetch the image. It tries again.",
	"InvalidImageName":           "The name of the image in the settings is wrong.",
	"CreateContainerConfigError": "The cluster cannot start the container.",
	"CreateContainerError":       "The cluster cannot start the container.",
	"RunContainerError":          "The cluster cannot start the container.",
}

// tooMuch is what the kubelet says of a Pod over a limit of its own disk space.
var tooMuch = regexp.MustCompile(`(?i)exceed\w* (the|its|total)\b.*limit`)

const wentAway = "The computer of the cluster went away with it."

// status is what a Pod says about its program.
func (p *pod) status() places.Status {
	s := places.Status{ID: p.Metadata.Labels[labelOrder], Name: p.Metadata.Annotations[noteName], State: places.Waiting, Runs: 1}
	s.Job = p.Metadata.Labels[labelKind] == job
	var in containerState
	ready := false
	if len(p.Status.ContainerStatuses) > 0 {
		in, ready = p.Status.ContainerStatuses[0].State, p.Status.ContainerStatuses[0].Ready
	}
	if t := in.Terminated; t != nil {
		s.ExitCode = &t.ExitCode
	}
	moved := slices.Contains([]string{"Evicted", "NodeLost", "NodeShutdown", "Terminated", "Preempting", "NodeAffinity"}, p.Status.Reason)
	scheduled := false
	for _, c := range p.Status.Conditions {
		moved = moved || c.Type == "DisruptionTarget" && c.Status == "True"
		scheduled = scheduled || c.Type == "PodScheduled" && c.Status == "True"
	}
	if message := p.unplaced(); message != "" {
		s.Reason = noNode(message, false)
	}
	// The cluster ends a Pod that has written more than it may, and one whose computer has no room any
	// more. Only its words tell the two apart.
	if p.Status.Reason == "Evicted" && tooMuch.MatchString(p.Status.Message) {
		s.State, s.Disk, s.Reason = places.Failed, true, "It wrote more than it may."
		return s
	}
	switch {
	case p.Metadata.DeletionTimestamp != nil: // it ends because of that, whatever its code is
		s.State, s.ExitCode = places.Stopping, nil
	case p.Status.Phase == "Succeeded":
		s.State = places.Ended
	case p.Status.Phase == "Failed":
		switch {
		case moved:
			s.State, s.Reason = places.Gone, wentAway
		case p.Status.Reason == "DeadlineExceeded":
			s.State, s.Reason = places.Stopped, "Its time was up."
		case in.Terminated != nil && in.Terminated.Reason == "OOMKilled":
			s.State, s.Reason, s.Memory = places.Failed, "Its last step needed more memory than its container has"+p.memory()+".", true
		case in.Terminated != nil:
			s.State, s.Reason = places.Ended, lastLine(in.Terminated.Message)
		default:
			s.State, s.Reason = places.Failed, cmp.Or(p.Status.Message, p.Status.Reason)
		}
	case p.Status.Phase == "Running":
		if s.State = places.Starting; ready {
			s.State = places.Ready
			if port := p.Metadata.Annotations[notePort]; port != "" {
				s.Address = "http://" + net.JoinHostPort(p.Status.PodIP, port)
			}
		}
	case scheduled:
		s.State = places.Fetching
		if w := in.Waiting; w != nil && why[w.Reason] != "" {
			s.Reason = why[w.Reason]
			if w.Message != "" { // else only the events of the cluster would say more
				s.Reason += " It says: " + lastLine(w.Message)
			}
			if w.Reason == "InvalidImageName" || w.Reason == "CreateContainerConfigError" {
				s.State = places.Failed
			}
		}
	}
	return s
}

// unplaced is why the scheduler finds no computer for it, in its own words, "" when it does not say so.
func (p *pod) unplaced() string {
	for _, c := range p.Status.Conditions {
		if c.Type == "PodScheduled" && c.Status != "True" {
			return c.Message
		}
	}
	return ""
}

// memory is the most that its container gets, for people.
func (p *pod) memory() string {
	if c := p.Spec.Containers; len(c) > 0 && c[0].Resources.Limits["memory"] != "" {
		return " (" + inWords(c[0].Resources.Limits["memory"]) + ")"
	}
	return ""
}

// last is the end of what the program wrote, once it ended with an error.
func (p *pod) last() string {
	if len(p.Status.ContainerStatuses) > 0 {
		if t := p.Status.ContainerStatuses[0].State.Terminated; t != nil {
			return t.Message
		}
	}
	return ""
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	last := lines[len(lines)-1]
	return last[:min(len(last), 300)]
}
