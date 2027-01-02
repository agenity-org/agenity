// Package quota asks the maker of a plan how full its limits are.
//
// A plan is a subscription with limits that fill up and are fresh again after some hours or at
// the end of a week. Each maker says it in a form of its own; here they become one (an
// anti-corruption layer, docs/adr/0017). The register names the form and the address, so a
// maker that speaks one of these forms needs no code.
//
// The key of the plan goes to that address and nowhere else: a redirect is not followed, and
// no error of this package has the key or the answer in it.
package quota

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Limit is one limit of a plan.
type Limit struct {
	Window time.Duration // how long it counts, such as five hours or a week
	Used   float64       // per cent
	Reset  time.Time     // then it is fresh again, zero when the maker does not say it
}

// The forms in which makers answer, by what stands in them.
const (
	Percents = "percents" // one list of limits, each with its share in per cent. It is asked with the key alone
	Counts   = "counts"   // how much of how much, with a part for the week. It is asked with a bearer token
)

// Forms are all of them.
var Forms = map[string]func([]byte) ([]Limit, error){Percents: percents, Counts: counts}

// before are the names that the forms had until docs/adr/0088. Files of installations and of connectors have them.
var before = map[string]string{"glm": Percents, "kimi": Counts}

// FormOf is the name of a form, also by the one that it had before, and "" when nobody knows it.
func FormOf(name string) string {
	name = cmp.Or(before[name], name)
	if Forms[name] == nil {
		return ""
	}
	return name
}

// OfCodex reads what the program Codex says about its ChatGPT subscription. It is
// asked itself, and not at an address.
func OfCodex(answer []byte) ([]Limit, error) {
	type one struct {
		UsedPercent        float64
		WindowDurationMins int64
		ResetsAt           int64 // in seconds
	}
	var a struct {
		RateLimits struct{ Primary, Secondary *one }
	}
	if err := json.Unmarshal(answer, &a); err != nil {
		return nil, errors.New("Codex says how full it is in a form that nobody here knows")
	}
	var all []Limit
	for _, l := range []*one{a.RateLimits.Primary, a.RateLimits.Secondary} {
		if l == nil || l.WindowDurationMins <= 0 {
			continue
		}
		limit := Limit{Window: time.Duration(l.WindowDurationMins) * time.Minute, Used: min(max(l.UsedPercent, 0), 100)}
		if l.ResetsAt > 0 {
			limit.Reset = time.Unix(l.ResetsAt, 0)
		}
		all = append(all, limit)
	}
	return all, nil
}

// ErrRefused says that the maker does not accept the key.
var ErrRefused = errors.New("the maker of the plan does not accept its key")

// patience is for the whole question.
const patience = 15 * time.Second

// Ask reads the limits of the plan that key belongs to. way leads to its maker, nil for the usual one.
func Ask(ctx context.Context, way http.RoundTripper, form, address, key string) ([]Limit, error) {
	named := form
	if form = FormOf(named); form == "" {
		return nil, fmt.Errorf("nobody knows the form %q of an answer about limits", named)
	}
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("the address of the limits is none")
	}
	q.Header.Set("Accept", "application/json")
	if q.Header.Set("Authorization", "Bearer "+key); form == Percents {
		q.Header.Set("Authorization", key)
	}
	client := &http.Client{
		Transport:     way,
		Timeout:       patience,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(q)
	if err != nil {
		var in *url.Error
		if errors.As(err, &in) {
			err = in.Err // without the address
		}
		return nil, fmt.Errorf("the maker of the plan does not answer: %w", err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, ErrRefused
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("the maker of the plan answers %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if err != nil {
		return nil, errors.New("the answer of the maker of the plan broke off")
	}
	all, err := Forms[form](body)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, errors.New("the maker of the plan names no limit that is known here")
	}
	return all, nil
}

var errForm = errors.New("the maker of the plan answers in another form than before")

func share(used, of float64) float64 { return min(max(100*used/of, 0), 100) }

// percents reads {"data":{"limits":[{"type":"TOKENS_LIMIT","unit":3,"number":5,"percentage":42,
// "nextResetTime":1767600000000}]}}. The time is in milliseconds. A TIME_LIMIT counts the calls
// of its tools in a month, and says nothing about the models.
func percents(body []byte) (all []Limit, err error) {
	var a struct {
		Data struct {
			Limits []struct {
				Type       string   `json:"type"`
				Unit       int      `json:"unit"`
				Number     int      `json:"number"`
				Percentage *float64 `json:"percentage"`
				Next       int64    `json:"nextResetTime"`
			} `json:"limits"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &a) != nil {
		return nil, errForm
	}
	units := map[int]time.Duration{1: 24 * time.Hour, 3: time.Hour, 5: time.Minute, 6: 7 * 24 * time.Hour}
	for _, l := range a.Data.Limits {
		window := units[l.Unit] * time.Duration(l.Number)
		if l.Type != "TOKENS_LIMIT" && l.Type != "CREDIT_LIMIT" || window <= 0 || l.Percentage == nil {
			continue
		}
		one := Limit{Window: window, Used: share(*l.Percentage, 100)}
		if l.Next > 0 {
			one.Reset = time.UnixMilli(l.Next)
		}
		all = append(all, one)
	}
	return all, nil
}

// count is a number that some makers write as text.
type count struct {
	n  float64
	is bool
}

func (c *count) UnmarshalJSON(b []byte) error {
	n, err := strconv.ParseFloat(strings.Trim(string(b), `"`), 64)
	c.n, c.is = n, err == nil
	return nil // null or a word: it is not known
}

// counts reads {"usage":{"limit":"2048","used":"214","resetTime":"2026-01-09T15:23:13Z"},"limits":
// [{"window":{"duration":300,"timeUnit":"TIME_UNIT_MINUTE"},"detail":{...}}]}, also inside of
// "usages". The first part is the week. An untouched limit has neither used nor remaining.
func counts(body []byte) (all []Limit, err error) {
	type detail struct {
		Limit, Used, Remaining count
		ResetTime              time.Time
	}
	type part struct {
		Usage  *detail // outside
		Detail *detail // in usages
		Limits []struct {
			Window struct {
				Duration int
				TimeUnit string
			}
			Detail *detail
		}
	}
	var a struct {
		part
		Usages json.RawMessage
	}
	if json.Unmarshal(body, &a) != nil {
		return nil, errForm
	}
	parts := []part{a.part}
	var more []struct {
		part
		Scope string
	}
	if json.Unmarshal(a.Usages, &more) == nil { // newer answers have shares there, see below
		for _, one := range more {
			if one.Scope == "" || one.Scope == "FEATURE_CODING" {
				parts = append(parts, one.part)
			}
		}
	}
	add := func(window time.Duration, d *detail) {
		if d == nil || window <= 0 || !d.Limit.is || d.Limit.n <= 0 {
			return
		}
		used := d.Used.n
		if !d.Used.is && d.Remaining.is {
			used = d.Limit.n - d.Remaining.n
		}
		all = append(all, Limit{window, share(used, d.Limit.n), d.ResetTime})
	}
	units := map[string]time.Duration{"TIME_UNIT_MINUTE": time.Minute, "TIME_UNIT_HOUR": time.Hour, "TIME_UNIT_DAY": 24 * time.Hour}
	for _, p := range parts {
		add(7*24*time.Hour, p.Usage)
		add(7*24*time.Hour, p.Detail)
		for _, l := range p.Limits {
			add(units[l.Window.TimeUnit]*time.Duration(l.Window.Duration), l.Detail)
		}
	}
	if len(all) > 0 {
		return all, nil
	}
	var shares map[string]struct {
		Used  *float64  `json:"used_ratio"`
		Reset time.Time `json:"reset_time"`
	}
	if json.Unmarshal(a.Usages, &shares) != nil {
		return nil, nil
	}
	for name, window := range map[string]time.Duration{"limit_5h": 5 * time.Hour, "limit_week": 7 * 24 * time.Hour, "limit_month_total": 30 * 24 * time.Hour} {
		if s := shares[name]; s.Used != nil {
			all = append(all, Limit{window, share(*s.Used, 1), s.Reset})
		}
	}
	return all, nil
}
