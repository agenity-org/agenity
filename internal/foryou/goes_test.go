package foryou

import "testing"

// The examples that the page shows under "Chat or Inbox?" are this table: web/src/words/inbox.js has the same words in the
// same order. Whoever changes one changes the other.
func TestWhereSomethingStands(t *testing.T) {
	for _, one := range []struct {
		what string
		is   Happens
		at   Place
		as   Kind
	}{
		{"You write, and the answer comes while you are still there", Happens{Kind: Answer, Owed: true, Here: true}, InChat, Answer},
		{"You write and leave, and the answer comes 15 minutes later", Happens{Kind: Answer, Owed: true}, InInbox, Answer},
		{"An agent asks back while you talk with it", Happens{Kind: Question, Asks: true, Here: true}, InChat, Question},
		{"An agent needs a decision, and you are not there", Happens{Kind: Question, Asks: true}, InInbox, Question},
		{"Something reaches people, costs money or deletes files", Happens{Kind: Approval, Here: true}, InInbox, Approval},
		{"Only a person can do it: a phone, a call, a file", Happens{Kind: Task, Here: true}, InInbox, Task},
		{"A page that you ordered is ready", Happens{Kind: Look, File: true, Owed: true}, InInbox, Look},
		{"An epic is done, or a date moves", Happens{Kind: News}, InInbox, News},
		{"A ticket is done, or a check is red and is being repaired", Happens{Kind: Finished}, OnBoard, Finished},
		{"A file on the way to a result", Happens{File: true}, InLibrary, ""},
		{"Agents talk with each other", Happens{Among: true, Asks: true}, InTeam, ""},

		// what a model leaves out
		{"an answer without a kind", Happens{Owed: true}, InInbox, Answer},
		{"an answer without a kind that asks back", Happens{Owed: true, Asks: true}, InInbox, Answer},
		{"a question without a kind", Happens{Asks: true}, InInbox, Question},
		{"words without a kind that nobody waits for", Happens{}, OnBoard, ""},
		{"whether a ticket works, also while they talk", Happens{Kind: Question, Asks: true, Here: true, Looks: true}, InInbox, Question},
		{"a problem that they solve themselves", Happens{Kind: Problem, Here: true}, OnBoard, Problem},
		{"a decision that they can take back", Happens{Kind: Decision}, OnBoard, Decision},
		{"what you have ordered is finished, and you are not there", Happens{Kind: Finished, Owed: true}, InInbox, Answer},
		{"a step of the work, also while they talk", Happens{Kind: Progress, Owed: true, Here: true}, OnBoard, Progress},
	} {
		if at, as := Goes(one.is); at != one.at || as != one.as {
			t.Errorf("%s: %s as %q, want %s as %q", one.what, at, as, one.at, one.as)
		}
	}
}
