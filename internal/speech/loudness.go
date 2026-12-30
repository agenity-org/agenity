package speech

import (
	"encoding/binary"
	"math"
)

const wavHeader, rate, piece = 44, 16000, 1024 // as the page makes it: one channel of 16 bits

// Loudness says how long a sound of the page is and how loud, in dB below the loudest that there
// is: all of it, and its loudest 64 ms. It is for the log, so that a voice that was too quiet to be
// understood can be told from a model that did not understand it. No word can be found in it.
func Loudness(wav []byte) (seconds, all, most float64) {
	if len(wav) < wavHeader+2 {
		return 0, below(0), below(0)
	}
	samples := wav[wavHeader:]
	n := len(samples) / 2
	var sum, part, loudest float64
	for i := range n {
		v := float64(int16(binary.LittleEndian.Uint16(samples[2*i:]))) / 32768
		sum += v * v
		part += v * v
		if (i+1)%piece == 0 || i == n-1 {
			loudest = max(loudest, part/float64(i%piece+1))
			part = 0
		}
	}
	return float64(n) / rate, below(sum / float64(n)), below(loudest)
}

func below(power float64) float64 { return max(-99, 10*math.Log10(power)) }
