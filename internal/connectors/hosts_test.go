package connectors

import "testing"

// Two addresses count as the same only when a call goes to the same host. Some letters become plain ones when a name is made
// small, and the name of their host is another one.
func TestAHostHasPlainLetters(t *testing.T) {
	const given = "https://voice.dale.example/v1"
	for _, same := range []string{"https://voice.dale.example", "HTTPS://Voice.Dale.Example:443/v2"} {
		if OriginOf(same) != OriginOf(given) || HostOf(same) != HostOf(given) || address(same) != nil {
			t.Errorf("%+q is another address", same)
		}
	}
	for _, other := range []string{"https://vo\u0130ce.dale.example/v1", "https://vo%C4%B0ce.dale.example/v1", "https://\uFF56oice.dale.example/v1", "https://voice\u3002dale.example/v1"} {
		if OriginOf(other) != "" || HostOf(other) == HostOf(given) || address(other) == nil {
			t.Errorf("%+q counts as %q and %q, and a person may type it: %v", other, OriginOf(other), HostOf(other), address(other) == nil)
		}
	}
	if kelvin := "https://ma\u212Aer.example"; OriginOf(kelvin) != "" || HostOf(kelvin) == "maker.example" || address(kelvin) == nil {
		t.Errorf("%+q counts as %q and %q", kelvin, OriginOf(kelvin), HostOf(kelvin))
	}
	for typed, good := range map[string]bool{"Voice.Dale.Example": true, "vo\u0130ce.dale.example": false, "ma\u212Aer.example:8443": false} {
		if host, err := asHost(typed); (err == nil) != good {
			t.Errorf("%+q: %q %v", typed, host, err)
		}
	}
}
