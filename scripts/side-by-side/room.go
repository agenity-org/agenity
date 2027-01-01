package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// On a computer that others use too, this run gets only its share of the processors, and that changes
// from minute to minute. With as many processes as on an empty one, each gets so little that a test
// waits a minute in vain for what takes a second. It would not go faster either: the processors are the
// limit. So then fewer run at the same time.

const (
	each  = 2 // so many processes for each processor that this run gets, when these are the limit; -n is as many on an empty computer
	least = 4 // there is room for these always
)

// room says how many processes may run now.
type room struct {
	n      int
	most   atomic.Int64
	fewest int64 // of most, for who reads the times
	last   use
}

// use is what the kernel has counted for this run until now: what it got of the processors, and how
// long something of it waited for one.
type use struct {
	at          time.Time
	got, waited time.Duration
}

// newRoom begins with one process for each processor, until it is known what this run gets of them.
func newRoom(n int) *room {
	r := &room{n: n, fewest: int64(n)}
	r.most.Store(int64(n))
	var ok bool
	if r.last, ok = used(); ok {
		r.most.Store(int64(min(n, max(least, runtime.NumCPU()))))
	}
	return r
}

// look reads again what the kernel says. Without an answer, as on a Mac, there is room for all.
func (r *room) look() {
	now, ok := used()
	if ok && !r.last.at.IsZero() {
		most := int64(roomFor(r.n, now.at.Sub(r.last.at), now.got-r.last.got, now.waited-r.last.waited))
		r.most.Store(most)
		r.fewest = min(r.fewest, most)
	}
	r.last = now
}

// keepLooking does so until the run is over.
func (r *room) keepLooking(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
			r.look()
		}
	}
}

// inRooms does each of so many things once, as many at the same time as there is room for.
func inRooms(ctx context.Context, r *room, many int, do func(i int)) {
	var next atomic.Int64
	var all sync.WaitGroup
	for n := range int64(r.n) {
		all.Go(func() {
			for ctx.Err() == nil && next.Load() < int64(many) {
				if n >= r.most.Load() {
					time.Sleep(100 * time.Millisecond)
				} else if i := int(next.Add(1)) - 1; i < many {
					do(i)
				}
			}
		})
	}
	all.Wait()
}

// roomFor is the number for a time in which this run got so much of the processors. When nothing waited for one most of
// the time, they are not the limit.
func roomFor(n int, of, got, waited time.Duration) int {
	if of <= 0 || waited < of/2 {
		return n
	}
	return min(n, max(least, int(each*got.Seconds()/of.Seconds()+0.5)))
}

var (
	usage  = regexp.MustCompile(`(?m)^usage_usec (\d+)$`)
	waited = regexp.MustCompile(`(?m)^some .*total=(\d+)$`)
)

// used reads it for the group of processes that this one belongs to (cgroup v2).
func used() (use, bool) {
	if runtime.GOOS != "linux" {
		return use{}, false
	}
	of, err := os.ReadFile("/proc/self/cgroup")
	_, path, found := strings.Cut(string(of), "0::")
	if err != nil || !found {
		return use{}, false
	}
	group := filepath.Join("/sys/fs/cgroup", strings.TrimSpace(path))
	got, ok := counted(filepath.Join(group, "cpu.stat"), usage)
	wait, ok2 := counted(filepath.Join(group, "cpu.pressure"), waited)
	return use{time.Now(), got, wait}, ok && ok2
}

// counted is the number of microseconds in a file of the kernel.
func counted(file string, is *regexp.Regexp) (time.Duration, bool) {
	text, err := os.ReadFile(file)
	m := is.FindSubmatch(bytes.TrimSpace(text))
	if err != nil || m == nil {
		return 0, false
	}
	n, err := strconv.ParseInt(string(m[1]), 10, 64)
	return time.Duration(n) * time.Microsecond, err == nil
}
