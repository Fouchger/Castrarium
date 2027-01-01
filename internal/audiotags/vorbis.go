package audiotags

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
)

const maxCommentBytes = 4 << 20

// readFLAC reads the VORBIS_COMMENT block of a FLAC file.
func readFLAC(r io.ReadSeeker, out fields) error {
	var m [4]byte
	if _, err := io.ReadFull(r, m[:]); err != nil || string(m[:]) != "fLaC" {
		return ErrNoTags
	}
	for {
		var h [4]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return ErrNoTags
		}
		last, typ := h[0]&0x80 != 0, h[0]&0x7f
		n := int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3])
		if typ == 4 {
			if n > maxCommentBytes {
				return ErrNoTags
			}
			b := make([]byte, n)
			if _, err := io.ReadFull(r, b); err != nil {
				return ErrNoTags
			}
			parseVorbisComments(b, out)
			return nil
		}
		if last {
			return ErrNoTags
		}
		if _, err := r.Seek(n, io.SeekCurrent); err != nil {
			return ErrNoTags
		}
	}
}

// parseVorbisComments reads the comment structure shared by FLAC, Vorbis and Opus: a vendor string, then KEY=value
// entries, each with a little-endian length.
func parseVorbisComments(b []byte, out fields) {
	if len(b) < 4 {
		return
	}
	n := int(binary.LittleEndian.Uint32(b))
	b = b[4:]
	if n < 0 || n > len(b) {
		return
	}
	b = b[n:]
	if len(b) < 4 {
		return
	}
	count := int(binary.LittleEndian.Uint32(b))
	b = b[4:]
	for i := 0; i < count && len(b) >= 4; i++ {
		l := int(binary.LittleEndian.Uint32(b))
		b = b[4:]
		if l < 0 || l > len(b) {
			return
		}
		kv := string(b[:l])
		b = b[l:]
		if eq := strings.IndexByte(kv, '='); eq > 0 {
			out.set(vorbisKeys[strings.ToUpper(kv[:eq])], kv[eq+1:])
		}
	}
}

// readOgg finds the comment packet (second packet of a Vorbis stream, "OpusTags" packet of an Opus one).
func readOgg(r io.ReadSeeker, out fields) error {
	var packet []byte
	packets := 0
	total := 0
	for packets < 3 {
		var h [27]byte
		if _, err := io.ReadFull(r, h[:]); err != nil || string(h[:4]) != "OggS" {
			return ErrNoTags
		}
		segs := make([]byte, h[26])
		if _, err := io.ReadFull(r, segs); err != nil {
			return ErrNoTags
		}
		for _, s := range segs {
			chunk := make([]byte, s)
			if _, err := io.ReadFull(r, chunk); err != nil {
				return ErrNoTags
			}
			total += int(s)
			if total > maxCommentBytes {
				return ErrNoTags
			}
			packet = append(packet, chunk...)
			if s < 255 { // the packet ends here
				packets++
				switch {
				case bytes.HasPrefix(packet, []byte("\x03vorbis")):
					parseVorbisComments(packet[7:], out)
					return nil
				case bytes.HasPrefix(packet, []byte("OpusTags")):
					parseVorbisComments(packet[8:], out)
					return nil
				}
				packet = packet[:0]
				if packets >= 3 {
					return ErrNoTags
				}
			}
		}
	}
	return ErrNoTags
}
