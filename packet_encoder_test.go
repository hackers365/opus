// SPDX-FileCopyrightText: 2026 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

package opus

import (
	"bytes"
	"fmt"
	"math"
	"testing"
	"time"
)

func TestEncodePacketProfiles(t *testing.T) {
	for _, vbr := range []bool{false, true} {
		for _, rate := range []int{8000, 12000, 16000, 24000, 48000} {
			for _, ch := range []int{1, 2} {
				t.Run(fmt.Sprintf("%dHz-%dch-vbr%v", rate, ch, vbr), func(t *testing.T) {
					enc, err := NewEncoder(WithSampleRate(rate), WithChannels(ch), WithVBR(vbr))
					if err != nil {
						t.Fatal(err)
					}
					dec, err := NewDecoderWithOutput(rate, ch)
					if err != nil {
						t.Fatal(err)
					}
					packet := make([]byte, 4096)
					for _, units := range []int{1, 2, 4, 8, 16, 24, 2, 1} {
						n := rate / 400 * units
						pcm := make([]int16, n*ch)
						for i := range pcm {
							pcm[i] = int16(12000 * math.Sin(float64(i)*0.1))
						}
						size, err := enc.EncodePacket(pcm, packet)
						if err != nil {
							t.Fatal(err)
						}
						duration, err := PacketDuration(packet[:size])
						if err != nil || duration != time.Duration(units)*2500*time.Microsecond {
							t.Fatalf("duration %v, err %v", duration, err)
						}
						count, err := dec.DecodeToInt16(packet[:size], pcm)
						if err != nil || count != n {
							t.Fatalf("decode %d samples, err %v", count, err)
						}
						if enc.celtEncoder.FinalRange() != dec.rangeFinal {
							t.Fatalf("%v entropy range: encoder %x, decoder %x", duration, enc.celtEncoder.FinalRange(), dec.rangeFinal)
						}
					}
				})
			}
		}
	}
}

func TestRepacketizerFraming(t *testing.T) {
	var r Repacketizer
	// Exercise both forms of the frame size field, including an empty frame.
	for _, size := range []int{0, 251, 252, 1275} {
		p := append([]byte{0x80}, bytes.Repeat([]byte{byte(size)}, size)...)
		if err := r.Cat(p); err != nil {
			t.Fatal(err)
		}
		clear(p)
	}
	packet, err := r.Out()
	if err != nil {
		t.Fatal(err)
	}
	expect := []byte{0x83, 0x84, 0, 251, 252, 0}
	if !bytes.HasPrefix(packet, expect) {
		t.Fatalf("unexpected VBR sizes %x", packet[:len(expect)])
	}
	var copyR Repacketizer
	if err = copyR.Cat(packet); err != nil {
		t.Fatal(err)
	}
	for i, size := range []int{0, 251, 252, 1275} {
		out, err := copyR.AppendRange(nil, i, i+1)
		if err != nil || !bytes.Equal(out, append([]byte{0x80}, bytes.Repeat([]byte{byte(size)}, size)...)) {
			t.Fatal(i, err)
		}
	}
	r.Reset()
	// Two equal frames, trailing padding, then up to the 120 ms limit.
	if err = r.Cat([]byte{0x83, 0x42, 1, 10, 20, 0}); err != nil {
		t.Fatal(err)
	}
	out, _ := r.Out()
	if !bytes.Equal(out, []byte{0x81, 10, 20}) {
		t.Fatalf("CBR %x", out)
	}
	for r.NumFrames() < 48 {
		if err = r.Cat([]byte{0x80, 0}); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range [][]byte{{0x80, 1}, {0x84, 1}, {0x83, 0}, {0x82, 255}} {
		if err = r.Cat(bad); err == nil || r.NumFrames() != 48 {
			t.Fatalf("accepted invalid packet %x", bad)
		}
	}
}

func TestShortSpeechFrames(t *testing.T) {
	const rate = 24000
	for _, profile := range []struct{ n, channels int }{{60, 1}, {120, 2}} {
		enc, err := NewEncoder(WithSampleRate(rate), WithChannels(profile.channels), WithBitrate(24000*profile.channels), WithVBR(true))
		if err != nil {
			t.Fatal(err)
		}
		dec, err := NewDecoderWithOutput(rate, profile.channels)
		if err != nil {
			t.Fatal(err)
		}
		input := make([]int16, rate/2*profile.channels)
		for i := range len(input) / profile.channels {
			phase := 2 * math.Pi * (135*float64(i)/rate + 220*float64(i*i)/(rate*rate))
			for ch := range profile.channels {
				p := phase + 0.15*float64(ch)
				input[i*profile.channels+ch] = int16(4200*math.Sin(p) + 2200*math.Sin(2*p) + 1400*math.Sin(5*p))
			}
		}
		output := make([]int16, len(input))
		frame := profile.n * profile.channels
		packet := make([]byte, 1276)
		for i := 0; i < len(input); i += frame {
			n, err := enc.EncodePacket(input[i:i+frame], packet)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = dec.DecodeToInt16(packet[:n], output[i:i+frame]); err != nil {
				t.Fatal(err)
			}
			if enc.celtEncoder.FinalRange() != dec.rangeFinal {
				t.Fatalf("entropy mismatch at sample %d", i)
			}
		}
		// CELT overlap delays decoded audio by 2.5 ms.
		lag := rate / 400 * profile.channels
		var xy, xx, yy float64
		for i := frame; i < len(output)-lag; i++ {
			x, y := float64(input[i]), float64(output[i+lag])
			xy += x * y
			xx += x * x
			yy += y * y
		}
		if corr := xy / math.Sqrt(xx*yy); !(corr > 0.82) {
			t.Fatalf("%d samples, %d channels: correlation %.3f", profile.n, profile.channels, corr)
		}
	}
}
