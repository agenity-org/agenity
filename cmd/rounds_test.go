package cmd

import (
	"slices"
	"testing"
)

func TestPortsHere(t *testing.T) {
	got := portsHere("127.0.0.1:9090", ":8080", "", "[::]:8443", "http://localhost:3000", "http://127.0.0.1:3000/ada", "https://git.example.org", "http://172.17.0.2:3000", "nonsense")
	if !slices.Equal(got, []int{9090, 8080, 8443, 3000}) {
		t.Errorf("%v", got)
	}
}
