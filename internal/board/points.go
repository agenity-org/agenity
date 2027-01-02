package board

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// How big a ticket is stands as a label at the issue ("points/3"). So the estimate is where the
// ticket is, whoever works with it sees it, and no other list can say something else.

// MostPoints is the biggest estimate. A ticket of more is several tickets.
const MostPoints = 100

const pointsLabel, pointsColor = "points/", "a371f7"

var saysPoints = regexp.MustCompile(`(?i)^points/([1-9]\d{0,2})$`)

func pointsOf(labels []Label) int {
	for _, l := range labels {
		if found := saysPoints.FindStringSubmatch(l.Name); found != nil {
			if n, _ := strconv.Atoi(found[1]); n <= MostPoints {
				return n
			}
		}
	}
	return 0
}

// Estimate writes at an issue how many points it has. 0 takes the estimate away.
func (b *Board) Estimate(ctx context.Context, number, points int) error {
	if points < 0 || points > MostPoints {
		return Refusal{Status: http.StatusBadRequest, Words: fmt.Sprintf("The points of a ticket are a number from 1 to %d, or 0 for none.", MostPoints)}
	}
	to := Label{Color: pointsColor}
	if points > 0 {
		to.Name = pointsLabel + strconv.Itoa(points)
	}
	return b.explain(ctx, b.marks(ctx, number, to, func(l Label) bool { return saysPoints.MatchString(l.Name) }), number, true)
}

// marks gives an issue one label out of a group, and takes the others of the group away. Without
// a name it takes all of them away.
func (b *Board) marks(ctx context.Context, number int, to Label, inGroup func(Label) bool) error {
	is, err := b.read(ctx, number)
	if err != nil {
		return err
	}
	there := to.Name == ""
	var old []Label
	for _, l := range is.Labels {
		switch {
		case to.Name != "" && strings.EqualFold(l.Name, to.Name):
			there = true
		case inGroup(l):
			old = append(old, l)
		}
	}
	if !there { // the new one first, so a refusal leaves what was there
		if err := b.git.Label(ctx, number, to); err != nil {
			return err
		}
	}
	for _, l := range old {
		err = errors.Join(err, b.git.Unlabel(ctx, number, l))
	}
	return err
}
