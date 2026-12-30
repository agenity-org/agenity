package speech

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestHowLoudASoundIs(t *testing.T) {
	sound := func(seconds, loud float64) []byte {
		var b []byte
		for i := range int(seconds * 16000) {
			b = binary.LittleEndian.AppendUint16(b, uint16(int16(32767*loud*math.Sqrt2*math.Sin(float64(i)*0.3))))
		}
		return b
	}
	head := Silence[:44]
	for _, c := range []struct {
		what               string
		wav                []byte
		seconds, all, most float64
	}{
		{"a quiet voice", append(head[:44:44], sound(2, 0.01)...), 2, -40, -40},
		{"half of it is a pause", append(append(head[:44:44], sound(1, 0.1)...), make([]byte, 32000)...), 2, -23, -20},
		{"silence", Silence, 1, -99, -99},
		{"no sound at all", nil, 0, -99, -99},
		{"cut off", Silence[:45], 0, -99, -99},
	} {
		seconds, all, most := Loudness(c.wav)
		if math.Abs(seconds-c.seconds) > 0.01 || math.Abs(all-c.all) > 0.5 || math.Abs(most-c.most) > 0.5 {
			t.Errorf("%s: %.2f s, %.1f dB, at most %.1f dB", c.what, seconds, all, most)
		}
	}
}
