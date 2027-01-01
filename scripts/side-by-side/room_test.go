package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestFewerRunWhereOthersUseTheProcessors(t *testing.T) {
	const s = time.Second
	for _, is := range []struct {
		what            string
		n               int
		of, got, waited time.Duration
		want            int
	}{
		{"all of a computer with 16, and all of it in use", 32, 5 * s, 75 * s, 4 * s, 30},
		{"one of GitHub with 4", 8, 5 * s, 20 * s, 5 * s, 8},
		{"the tests only wait", 32, 5 * s, 3 * s, 1 * s, 32},
		{"three processors for this run", 32, 5 * s, 15 * s, 5 * s, 6},
		{"next to nothing for it", 32, 5 * s, 1 * s, 5 * s, least},
		{"never more than were asked for", 2, 5 * s, 1 * s, 5 * s, 2},
		{"no time has gone by", 32, 0, 0, 0, 32},
	} {
		if got := roomFor(is.n, is.of, is.got, is.waited); got != is.want {
			t.Errorf("%s: %d processes, want %d", is.what, got, is.want)
		}
	}
	if _, known := used(); known {
		if first := newRoom(1000).most.Load(); first != int64(max(least, runtime.NumCPU())) {
			t.Errorf("it begins with %d processes", first)
		}
	}
}

func TestWhatTheKernelHasCounted(t *testing.T) {
	file := filepath.Join(t.TempDir(), "cpu.pressure")
	if err := os.WriteFile(file, []byte("some avg10=21.87 avg60=4.25 avg300=0.89 total=3367688\nfull avg10=13.09 avg60=2.54 avg300=0.53 total=1998417\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok := counted(file, waited); !ok || got != 3367688*time.Microsecond {
		t.Errorf("waited %s, %v", got, ok)
	}
	if _, ok := counted(file, usage); ok {
		t.Error("it holds no use of the processors")
	}
	if _, ok := counted(file+".away", waited); ok {
		t.Error("there is no such file")
	}
}

// Whoever waits for room goes on when there is some, everything runs once, and never more at a time than there is room for.
func TestAllOfThemRunAlsoWithLittleRoom(t *testing.T) {
	r := &room{n: 16}
	r.most.Store(2)
	var now, most atomic.Int64
	ran := make([]atomic.Int64, 200)
	inRooms(context.Background(), r, len(ran), func(i int) {
		most.Store(max(most.Load(), now.Add(1)))
		time.Sleep(time.Millisecond)
		now.Add(-1)
		ran[i].Add(1)
		if i == 100 {
			if most.Load() > 2 {
				t.Errorf("%d at a time with room for 2", most.Load())
			}
			r.most.Store(16)
		}
	})
	for i := range ran {
		if n := ran[i].Load(); n != 1 {
			t.Fatalf("the %dth ran %d times", i, n)
		}
	}
}
