package session

import "testing"

// Who reads the screen of an agent needs its height, also after a browser changed it.
func TestRows(t *testing.T) {
	s, err := New("rows", Spec{Command: []string{"/bin/sleep", "60"}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Rows() != 24 {
		t.Errorf("%d rows at first, want 24", s.Rows())
	}
	if err := s.Resize(50, 200); err != nil {
		t.Fatal(err)
	}
	if s.Rows() != 50 {
		t.Errorf("%d rows after a change to 50", s.Rows())
	}
}
