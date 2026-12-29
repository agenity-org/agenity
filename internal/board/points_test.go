package board

import (
	"context"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
)

func TestTheLabelOfAnEstimate(t *testing.T) {
	for label, want := range map[string]int{"points/3": 3, "Points/13": 13, "points/100": 100, "points/101": 0, "points/0": 0, "points/03": 0, "points/": 0, "points/x": 0, "story points/3": 0, "points/3 more": 0} {
		if got := pointsOf([]Label{{Name: "bug"}, {Name: label}}); got != want {
			t.Errorf("%q is %d points, want %d", label, got, want)
		}
	}
}

// What nobody wanted any more is closed, and it was never done.
func TestADroppedIssueIsNotDone(t *testing.T) {
	h := boardtest.New(t, "github")
	for _, reason := range []string{"", "not_planned", "duplicate"} {
		h.Add(boardtest.Issue{Title: "x", Closed: true, Reason: reason, Labels: []string{"points/8"}})
	}
	all, _, err := open(t, h, h.Token).List(context.Background(), "closed")
	if err != nil || len(all) != 3 {
		t.Fatal(all, err)
	}
	for _, i := range all {
		if i.Dropped != (i.Number > 1) || i.Points != 8 || i.Ended == nil {
			t.Errorf("#%d: %+v", i.Number, i)
		}
	}
}
