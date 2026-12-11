// SPDX-FileCopyrightText: 2026 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

package opus

import (
	"math"
	"testing"
)

func TestPacketBitrateLimits(t *testing.T) {
	for _, rate := range []int{6000, 16000, 24000, 64000, 510000} {
		for _, channels := range []int{1, 2} {
			for _, vbr := range []bool{true, false} {
				enc, err := NewEncoder(WithChannels(channels), WithBitrate(rate), WithVBR(vbr))
				if err != nil {
					t.Fatal(err)
				}
				dec, err := NewDecoderWithOutput(48000, channels)
				if err != nil {
					t.Fatal(err)
				}
				for _, units := range []int{1, 2, 4, 8, 16, 24} {
					pcm := make([]int16, 120*units*channels)
					for i := range pcm {
						pcm[i] = int16(16000 * math.Sin(float64(i)*0.067))
					}
					buf := make([]byte, 4096)
					n, err := enc.EncodePacket(pcm, buf)
					if err != nil {
						t.Fatalf("%d bps %d channels %d units: %v", rate, channels, units, err)
					}
					if _, err = dec.DecodeToInt16(buf[:n], pcm); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
}
