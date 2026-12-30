package board

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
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
		return Refusal{http.StatusBadRequest, fmt.Sprintf("The points of a ticket are a number from 1 to %d, or 0 for none.", MostPoints)}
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
		if err := b.label(ctx, number, to); err != nil {
			return err
		}
	}
	for _, l := range old {
		err = errors.Join(err, b.unlabel(ctx, number, l))
	}
	return err
}

func (g github) label(ctx context.Context, number int, l Label) error {
	wrote(g.api, number)
	return g.ask(ctx, http.MethodPost, fmt.Sprintf("/issues/%d/labels", number), map[string]any{"labels": []string{l.Name}}, nil)
}

func (g github) unlabel(ctx context.Context, number int, l Label) error {
	return unlessGone(g.ask(ctx, http.MethodDelete, fmt.Sprintf("/issues/%d/labels/%s", number, url.PathEscape(l.Name)), nil, nil))
}

func (g gitea) label(ctx context.Context, number int, l Label) error {
	id, err := g.labelOf(ctx, Column{Label: l.Name, color: l.Color})
	if err != nil {
		return err
	}
	return g.ask(ctx, http.MethodPost, fmt.Sprintf("/issues/%d/labels", number), map[string]any{"labels": []int64{id}}, nil)
}

func (g gitea) unlabel(ctx context.Context, number int, l Label) error {
	return unlessGone(g.ask(ctx, http.MethodDelete, fmt.Sprintf("/issues/%d/labels/%d", number, l.id), nil, nil))
}

func (g gitlab) label(ctx context.Context, number int, l Label) error {
	is, err := g.put(ctx, number, map[string]any{"add_labels": l.Name})
	if err == nil && !slices.ContainsFunc(is.Labels, func(has Label) bool { return strings.EqualFold(has.Name, l.Name) }) {
		err = g.mayNot()
	}
	return err
}

func (g gitlab) unlabel(ctx context.Context, number int, l Label) error {
	_, err := g.put(ctx, number, map[string]any{"remove_labels": l.Name})
	return err
}
