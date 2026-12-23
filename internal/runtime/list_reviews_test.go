package runtime

import (
	"sync"
	"testing"
)

// Two reviewers on one axis both count, and a second look of one replaces only
// their own.
func TestListReviewsKeepsEveryReviewer(t *testing.T) {
	r := &Runtime{byName: map[string]string{"w": "id"}, axisReviews: map[string]map[string]*AxisReview{}}
	r.cond = sync.NewCond(&r.mu)
	if got := r.ListReviews("w"); got == nil || len(got) != 0 {
		t.Errorf("no reviews: %v, want an empty list", got)
	}
	for _, v := range []struct {
		reviewer string
		score    float64
	}{{"security", 3}, {"style", 9}, {"security", 2}} {
		if err := r.SetReviewAxis(v.reviewer, "w", "D", v.score, ""); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]float64{}
	for _, rev := range r.ListReviews("w") {
		got[rev.Reviewer] = rev.Score
	}
	if len(got) != 2 || got["security"] != 2 || got["style"] != 9 {
		t.Errorf("reviews %v, want security 2 and style 9", got)
	}
}
