package pods

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/places"
)

// What a Pod keeps for itself and what it gets at most are two things. An agent that waits for its
// model needs little, and one that builds needs a lot for a while. The cluster puts a Pod where what
// it keeps is free, so many agents fit, and each may use more as long as its computer has it.

// size is what the cluster keeps for the program of an order, and never more than its most.
func (s *Settings) size(o places.Order, kind string) (milliCPU, memoryMiB int) {
	milliCPU, memoryMiB = o.CPUs*250, o.MemoryMiB
	if kind == agent { // the models of another program are in its memory all the time, and a job works all the time
		if s.AskMilliCPU > 0 {
			milliCPU = s.AskMilliCPU
		}
		if s.AskMemoryMiB > 0 {
			memoryMiB = s.AskMemoryMiB
		}
	}
	return min(milliCPU, o.CPUs*1000), min(memoryMiB, o.MemoryMiB)
}

// keeps says the size for whoever started the program.
func (s *Settings) keeps(o places.Order) string {
	cpu, memory := s.size(o, kindOf(o))
	return fmt.Sprintf("The cluster keeps %s of memory and %s for it. It can use up to %s and %s.",
		inWords(fmt.Sprintf("%dMi", memory)), processors(fmt.Sprintf("%dm", cpu)), inWords(fmt.Sprintf("%dMi", o.MemoryMiB)), processors(strconv.Itoa(o.CPUs)))
}

// most is what one job can have. How many processes a Pod may start is a setting of each computer of
// the cluster (podPidsLimit), which no Pod can ask for and nobody can read.
func (s *Settings) most() places.Facts {
	return places.Facts{Cores: s.CPUs, MemoryMiB: s.MemoryMiB, DiskMiB: mebibytes(s.disk()), Each: true, NotLimited: []string{"pids"}}
}

// mebibytes reads an amount of bytes as Kubernetes writes it, 0 when it is none or less than one.
func mebibytes(amount string) int {
	at := strings.IndexFunc(amount, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
	if at < 0 {
		at = len(amount)
	}
	n, err := strconv.ParseFloat(amount[:at], 64)
	unit, is := map[string]float64{"": 1, "k": 1e3, "M": 1e6, "G": 1e9, "T": 1e12, "Ki": 1 << 10, "Mi": 1 << 20, "Gi": 1 << 30, "Ti": 1 << 40}[amount[at:]]
	if err != nil || !is || n*unit > 1<<60 {
		return 0
	}
	return int(n * unit / (1 << 20))
}

// Millis reads an amount of processors as Kubernetes writes it: 500m, 0.5 or 2.
func Millis(amount string) (int, error) {
	number, thousandths := strings.CutSuffix(amount, "m")
	n, err := strconv.ParseFloat(number, 64)
	if !thousandths {
		n *= 1000
	}
	if err != nil || n < 1 || n > 1e6 || n != float64(int(n)) {
		return 0, fmt.Errorf("%q is no amount of processors. Write for example 500m or 2", amount)
	}
	return int(n), nil
}

func processors(amount string) string {
	n, err := Millis(amount)
	switch {
	case err != nil:
		return amount + " processors"
	case n == 1000:
		return "1 processor"
	}
	return strconv.FormatFloat(float64(n)/1000, 'f', -1, 64) + " processors"
}

// inWords writes an amount of bytes for people: 4 GB for 4Gi and for 4096Mi.
func inWords(amount string) string {
	for _, u := range []struct{ of, is, next string }{{"Mi", " MB", " GB"}, {"Gi", " GB", " TB"}, {"Ti", " TB", ""}} {
		number, is := strings.CutSuffix(amount, u.of)
		if !is {
			continue
		}
		if n, err := strconv.Atoi(number); err == nil && n >= 1024 && n%512 == 0 && u.next != "" {
			return strconv.FormatFloat(float64(n)/1024, 'f', -1, 64) + u.next
		}
		return number + u.is
	}
	return amount
}

// The API server says it so: exceeded quota: compute, requested: limits.memory=4Gi, used:
// limits.memory=44Gi, limited: limits.memory=44Gi. It names only what is too much.
var overQuota = regexp.MustCompile(`exceeded quota: (\S+), requested: (\S+), used: (\S+), limited: (\S+)`)

// full is a refusal of the cluster because the share of this installation is used up, nil for
// another reason. What is full and who can change that stands in it.
func full(message string) *places.Refusal {
	m := overQuota.FindStringSubmatch(message)
	if m == nil {
		return nil
	}
	amounts := func(list string) (names []string, of map[string]string) {
		of = map[string]string{}
		for one := range strings.SplitSeq(list, ",") {
			name, amount, _ := strings.Cut(one, "=")
			names, of[name] = append(names, name), amount
		}
		return names, of
	}
	again := "" // a disk stays when its agents end
	names, needs := amounts(m[2])
	_, used := amounts(m[3])
	_, most := amounts(m[4])
	var what []string
	for _, name := range names {
		words := inWords
		is := name
		switch resource := name[strings.LastIndexAny(name, "./")+1:]; {
		case resource == "pods":
			is = "Pods"
		case resource == "persistentvolumeclaims":
			is = "disks"
		case resource == "cpu":
			is, words = "processors", processors
		case resource == "memory":
			is = "memory"
		case strings.HasSuffix(resource, "storage"):
			is = "disk space"
		}
		if is != "disks" && name != "requests.storage" && !strings.HasSuffix(name, "/requests.storage") {
			again = " There is room again when an agent ends."
		}
		what = append(what, fmt.Sprintf("%s (%s): %s of %s are taken, and this needs %s", is, name, words(used[name]), words(most[name]), words(needs[name])))
	}
	slices.Sort(what)
	return &places.Refusal{Code: places.NoRoom, Later: true, Message: fmt.Sprintf("The share of the cluster that this installation has is full. %s.%s Whoever runs the cluster can raise the quota %q.",
		strings.Join(what, "; "), again, m[1])}
}

// noNode says why no computer of the cluster takes a Pod now. It waits there until one does. silent is
// that the computer with the disk of its account is known not to answer.
func noNode(message string, silent bool) string {
	var lacks []string
	for _, l := range [][2]string{{"Insufficient memory", "memory"}, {"Insufficient cpu", "processors"}, {"Insufficient ephemeral-storage", "disk space"}, {"Too many pods", "places for Pods"}} {
		if strings.Contains(message, l[0]) {
			lacks = append(lacks, l[1])
		}
	}
	of := "enough " + strings.Join(lacks, " and ") + " free"
	if len(lacks) == 0 {
		of = "room for it"
	}
	beside := strings.Contains(message, "didn't match pod affinity rules") // see form
	disk := strings.Contains(message, "had volume node affinity conflict") || strings.Contains(message, "didn't match PersistentVolume's node affinity")
	// Computers that take no Pods of Agenity have a taint too, and the scheduler of 1.37 names none.
	taint := strings.Contains(message, "had untolerated taint") && !strings.Contains(message, "were unschedulable")
	named := strings.Contains(message, "node.kubernetes.io/unreachable") || strings.Contains(message, "node.kubernetes.io/not-ready")
	switch {
	case (silent || named && len(lacks) == 0) && (beside || disk):
		// Two computers must not write one sign-in, and only somebody who sees that one knows that it is off.
		return "All agents of one Claude account share one computer of the cluster, and that one does not answer. It begins as soon as that computer is back. If it is off for good, whoever runs the cluster can take it out of the cluster (kubectl delete node). An agent on OpenCode or on another account can run on another computer meanwhile."
	case taint && len(lacks) == 0 && (beside || disk):
		where := "The disk with the sign-in of its Claude account is in one part of the cluster, and no computer there takes it now"
		if beside {
			where = "All agents of one Claude account share one computer of the cluster, and that one takes nobody now"
		}
		return where + ": it does not answer, or it is kept for something else. Whoever runs the cluster can see which (kubectl get nodes). An agent on OpenCode or on another account can run on another computer meanwhile."
	case beside:
		return fmt.Sprintf("All agents of one Claude account share one computer of the cluster, and that one does not have %s now. It begins as soon as another one of them ends. One on OpenCode or on another account can run on another computer.", of)
	case disk:
		return fmt.Sprintf("The disk with the sign-in of its Claude account is in one part of the cluster, and no computer there has %s now. It begins as soon as one has. Whoever runs the cluster can add one there.", of)
	case len(lacks) == 0:
		return message
	}
	return fmt.Sprintf("No computer of the cluster has enough %s free now. It begins as soon as one has. Whoever runs the cluster can add one.", strings.Join(lacks, " and "))
}
