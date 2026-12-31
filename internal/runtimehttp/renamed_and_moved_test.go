package runtimehttp

import (
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// What a person writes to a team goes to the one who leads it now, also when the one who
// led it has another name and another team.
func TestWhoLeadsAfterARenameAndAMove(t *testing.T) {
	h := newHousehold(t)
	h.asked("boss", "crew", "tech-lead")
	h.asked("next", "crew", "backend-developer")
	h.asked("other", "others", "backend-developer")
	h.leads("crew", "boss", "at first")
	h.leads("others", "other", "at first")
	if err := h.rt.Rename(runtime.Doer{}, "boss", "chief"); err != nil {
		t.Fatal(err)
	}
	h.leads("crew", "chief", "renamed")
	if !h.rt.LeaveTeam("chief", "crew") {
		t.Fatal("it was not in its team")
	}
	if _, err := h.rt.JoinTeam("chief", "others", runtime.MembershipRole("scrum-master"), ""); err != nil {
		t.Fatal(err)
	}
	h.leads("crew", "next", "renamed and moved")
	h.leads("others", "chief", "renamed and moved")
}
