// SPDX-FileCopyrightText: 2026 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

package opus

// EncodePacket encodes 2.5, 5, 10, 20, 40 or 60 ms of interleaved PCM.
// Durations above 20 ms contain two or three consecutive CELT frames.
func (e *Encoder) EncodePacket(in []int16, out []byte) (int, error) {
	unit := e.sampleRate / 400 * e.channels
	if unit == 0 || len(in)%unit != 0 {
		return 0, errInvalidFrameSize
	}
	lm, count := 0, 1
	switch len(in) / unit {
	case 1:
	case 2:
		lm = 1
	case 4:
		lm = 2
	case 8:
		lm = 3
	case 16:
		lm, count = 3, 2
	case 24:
		lm, count = 3, 3
	default:
		return 0, errInvalidFrameSize
	}
	if count == 1 {
		return e.encodeIntFrame(in, out, lm)
	}
	header := count - 1 // code 1 has one byte, code 3 has two
	if e.vbr {
		header += 2 * (count - 1)
	}
	perFrame := min(maxOpusFrameSize, (len(out)-header)/count)
	if perFrame < e.payloadBudget(lm) {
		return 0, errOutBufferTooSmall
	}
	r := &e.packetizer
	r.Reset()
	frameSamples := len(in) / count
	for i := range count {
		buf := e.packetScratch[:perFrame+1]
		n, err := e.encodeIntFrame(in[i*frameSamples:(i+1)*frameSamples], buf, lm)
		if err != nil {
			return 0, err
		}
		if err = r.Cat(buf[:n]); err != nil {
			return 0, err
		}
	}
	packet, err := r.AppendRange(out[:0:len(out)], 0, count)
	return len(packet), err
}

func (e *Encoder) encodeIntFrame(in []int16, out []byte, lm int) (int, error) {
	pcm := e.scratch.pcm[:len(in)]
	for i, v := range in {
		pcm[i] = float32(v) / 32768
	}
	return e.encodeFloatFrame(pcm, out, lm)
}
