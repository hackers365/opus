// SPDX-FileCopyrightText: 2026 The Pion community <https://pion.ly>
// SPDX-License-Identifier: MIT

package opus

import "time"

// Repacketizer joins or splits complete coding frames without decoding them.
// Its zero value is ready to use. Cat takes ownership of a copy of the payload.
type Repacketizer struct {
	toc   byte
	count int
	ends  [49]int
	body  []byte
}

// Reset discards the accumulated frames while keeping the storage for reuse.
func (r *Repacketizer) Reset() { r.count = 0; r.body = r.body[:0] }

// NumFrames returns the number of individual coding frames.
func (r *Repacketizer) NumFrames() int { return r.count }

// PacketDuration reads the exact duration from the packet header, as opus_packet_get_nb_samples does.
// Cat or a decoder validates the payload framing.
func PacketDuration(packet []byte) (time.Duration, error) {
	if len(packet) == 0 {
		return 0, errMalformedPacket
	}
	toc := tableOfContentsHeader(packet[0])
	count := 1
	switch toc.frameCode() {
	case frameCodeTwoEqualFrames, frameCodeTwoDifferentFrames:
		count = 2
	case frameCodeArbitraryFrames:
		if len(packet) < 2 {
			return 0, errMalformedPacket
		}
		count = int(packet[1] & 63)
	}
	frameNS := toc.configuration().frameDuration().nanoseconds()
	if count == 0 || count > maxOpusPacketDurationNanosecond/frameNS {
		return 0, errMalformedPacket
	}
	return time.Duration(count * frameNS), nil
}

// Cat appends all frames of a compatible packet, up to 120 ms in total.
// An invalid or incompatible packet leaves the accumulated frames intact.
func (r *Repacketizer) Cat(packet []byte) error {
	if len(packet) == 0 {
		return errMalformedPacket
	}
	toc := tableOfContentsHeader(packet[0])
	var storage [48][]byte
	frames, err := parsePacketFramesInto(packet, toc, storage[:0])
	if err != nil {
		return err
	}
	config := packet[0] & 0xfc
	total := r.count + len(frames)
	if (r.count > 0 && r.toc != config) || total > 48 || total > maxOpusPacketDurationNanosecond/toc.configuration().frameDuration().nanoseconds() {
		return errMalformedPacket
	}
	r.toc = config
	for _, f := range frames {
		r.body = append(r.body, f...)
		r.count++
		r.ends[r.count] = len(r.body)
	}
	return nil
}

// AppendRange appends frames [begin,end) as one RFC 6716 packet to dst.
// Passing nil returns a packet independent of the Repacketizer and its inputs.
func (r *Repacketizer) AppendRange(dst []byte, begin, end int) ([]byte, error) {
	if begin < 0 || end > r.count || end <= begin {
		return dst, errInvalidFrameSize
	}
	count := end - begin
	first := r.ends[begin+1] - r.ends[begin]
	vbr := false
	for i := begin + 1; i < end; i++ {
		if r.ends[i+1]-r.ends[i] != first {
			vbr = true
			break
		}
	}
	switch {
	case count == 1:
		dst = append(dst, r.toc)
	case count == 2 && !vbr:
		dst = append(dst, r.toc|1)
	case count == 2:
		dst = append(dst, r.toc|2)
	default:
		control := byte(count)
		if vbr {
			control |= 0x80
		}
		dst = append(dst, r.toc|3, control)
	}
	if vbr {
		for i := begin; i < end-1; i++ {
			size := r.ends[i+1] - r.ends[i]
			if size < 252 {
				dst = append(dst, byte(size))
			} else {
				lo := 252 + size%4
				dst = append(dst, byte(lo), byte((size-lo)/4))
			}
		}
	}
	return append(dst, r.body[r.ends[begin]:r.ends[end]]...), nil
}

// Out returns all accumulated frames in an independently owned packet.
func (r *Repacketizer) Out() ([]byte, error) { return r.AppendRange(nil, 0, r.count) }
