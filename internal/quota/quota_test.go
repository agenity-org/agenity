package quota

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	five = 5 * time.Hour
	week = 7 * 24 * time.Hour
)

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

// The answers as the makers' own programs read them.
func TestWhatTheMakersAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		form, body string
		want       []Limit
	}{
		"percents": {Percents, `{"code":200,"success":true,"data":{"level":"pro","limits":[
			{"type":"TIME_LIMIT","unit":5,"number":1,"usage":1000,"currentValue":10,"percentage":1,"nextResetTime":1769000000000},
			{"type":"TOKENS_LIMIT","unit":3,"number":5,"percentage":42,"nextResetTime":1767600000000},
			{"type":"TOKENS_LIMIT","unit":6,"number":1,"percentage":7},
			{"type":"SOMETHING_NEW","percentage":99}]}}`,
			[]Limit{{five, 42, time.UnixMilli(1767600000000)}, {week, 7, time.Time{}}}},
		"percents without a plan": {Percents, `{"code":200,"data":{}}`, nil},
		"counts": {Counts, `{"usage":{"limit":"2000","used":"200","remaining":"1800","resetTime":"2026-01-09T15:23:13.716839300Z"},
			"limits":[{"window":{"duration":300,"timeUnit":"TIME_UNIT_MINUTE"},"detail":{"limit":"200","remaining":"50","resetTime":"2026-01-06T13:33:02Z"}}]}`,
			[]Limit{{five, 75, at("2026-01-06T13:33:02Z")}, {week, 10, at("2026-01-09T15:23:13.7168393Z")}}},
		"counts, untouched, in parts": {Counts, `{"usages":[{"scope":"FEATURE_CODING","limits":[{"window":{"duration":5,"timeUnit":"TIME_UNIT_HOUR"},"detail":{"limit":200}}]},
			{"scope":"FEATURE_CHAT","detail":{"limit":10,"used":10}}]}`, []Limit{{five, 0, time.Time{}}}},
		"counts, as shares": {Counts, `{"usages":{"limit_5h":{"used_ratio":0.5,"reset_time":"2026-01-06T13:33:02Z"},"limit_month_code":{"used_ratio":1}}}`,
			[]Limit{{five, 50, at("2026-01-06T13:33:02Z")}}},
	} {
		got, err := Forms[c.form]([]byte(c.body))
		slices.SortFunc(got, func(a, b Limit) int { return int(a.Window - b.Window) })
		if err != nil || !slices.EqualFunc(got, c.want, func(a, b Limit) bool { return a.Window == b.Window && a.Used == b.Used && a.Reset.Equal(b.Reset) }) {
			t.Errorf("%s: %v %v, want %v", name, got, err, c.want)
		}
	}
	for form, read := range Forms {
		if _, err := read([]byte("<html>")); err == nil {
			t.Errorf("%s reads a page as an answer", form)
		}
	}
}

// The key goes to the maker, and nowhere else.
func TestTheKeyStaysWithTheMaker(t *testing.T) {
	const key = "the-key-of-the-plan"
	elsewhere := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere = true }))
	defer other.Close()
	answer := func(w http.ResponseWriter, _ *http.Request) {}
	var sent string
	maker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = r.Header.Get("Authorization")
		answer(w, r)
	}))
	defer maker.Close()

	answer = func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"limits":[{"type":"TOKENS_LIMIT","unit":3,"number":5,"percentage":95}]}}`))
	}
	if all, err := Ask(t.Context(), nil, Percents, maker.URL, key); err != nil || len(all) != 1 || all[0].Used != 95 || sent != key {
		t.Errorf("%v %v, sent the right key: %v", all, err, sent == key)
	}
	for name, does := range map[string]http.HandlerFunc{
		"it sends on":        func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, http.StatusFound) },
		"it refuses":         func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no: "+key, http.StatusUnauthorized) },
		"it is broken":       func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "oh: "+key, http.StatusBadGateway) },
		"it says no numbers": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) },
	} {
		answer = does
		all, err := Ask(t.Context(), nil, Counts, maker.URL, key)
		if err == nil || strings.Contains(err.Error(), key) || len(all) > 0 || sent != "Bearer "+key {
			t.Errorf("%s: %v %v", name, all, err)
		}
		if name == "it refuses" != errors.Is(err, ErrRefused) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if elsewhere {
		t.Error("the key went on to another address")
	}
	// The files of installations name the two forms as before.
	for was, is := range map[string]string{"glm": Percents, "kimi": Counts, Percents: Percents, Counts: Counts, "no such form": ""} {
		if FormOf(was) != is {
			t.Errorf("the form %q is %q, want %q", was, FormOf(was), is)
		}
	}
	if _, err := Ask(t.Context(), nil, "no such form", maker.URL, key); err == nil {
		t.Error("a form that nobody knows")
	}
	maker.Close()
	if _, err := Ask(t.Context(), nil, Percents, maker.URL+"/a/path", key); err == nil || strings.Contains(err.Error(), "/a/path") {
		t.Errorf("nobody there: %v", err)
	}
}
