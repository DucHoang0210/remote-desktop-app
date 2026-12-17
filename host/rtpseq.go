package main

import "github.com/pion/rtp"

// rtpRewriter keeps sequence numbers and timestamps continuous on one video
// track while ffmpeg is restarted with new settings. Every ffmpeg run starts
// at random values; without rewriting, the browser would treat the new
// packets as old or lost ones and the picture would freeze.
type rtpRewriter struct {
	started  bool
	lastSeq  uint16
	lastTS   uint32
	seqDelta uint16
	tsDelta  uint32
	pending  bool // the next packet starts a new ffmpeg run
	gapTS    uint32
}

// Restart marks the start of a new ffmpeg run. gapTS is how far the first new
// timestamp lands after the last one sent (one frame at the new rate).
func (r *rtpRewriter) Restart(gapTS uint32) {
	r.pending = true
	r.gapTS = gapTS
}

// Rewrite updates pkt in place.
func (r *rtpRewriter) Rewrite(pkt *rtp.Packet) {
	if r.started && r.pending {
		r.seqDelta = r.lastSeq + 1 - pkt.SequenceNumber
		r.tsDelta = r.lastTS + r.gapTS - pkt.Timestamp
	}
	r.pending = false
	pkt.SequenceNumber += r.seqDelta
	pkt.Timestamp += r.tsDelta
	// Only move forward: a reordered older packet does not rewind the position.
	if !r.started || int16(pkt.SequenceNumber-r.lastSeq) > 0 {
		r.lastSeq = pkt.SequenceNumber
		r.lastTS = pkt.Timestamp
	}
	r.started = true
}
