package audiotags

import (
	"encoding/binary"
	"io"
	"strings"
	"unicode/utf16"
)

const maxTagBytes = 8 << 20 // an ID3 block larger than this (cover art aside) is not worth reading

// readID3 reads an ID3v2.2, 2.3 or 2.4 block at the start of the file.
func readID3(r io.ReadSeeker, out fields) error {
	var h [10]byte
	if _, err := io.ReadFull(r, h[:]); err != nil || string(h[:3]) != "ID3" {
		return ErrNoTags
	}
	ver, flags := h[3], h[5]
	size := syncsafe(h[6:10])
	if size > maxTagBytes {
		size = maxTagBytes
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(r, buf); err != nil {
		return ErrNoTags
	}
	if flags&0x40 != 0 && len(buf) >= 4 && ver >= 3 { // extended header
		var n int
		if ver == 4 {
			n = syncsafe(buf[:4])
		} else {
			n = int(binary.BigEndian.Uint32(buf[:4])) + 4
		}
		if n > len(buf) {
			return ErrNoTags
		}
		buf = buf[n:]
	}
	idLen, hdrLen := 4, 10
	if ver == 2 {
		idLen, hdrLen = 3, 6
	}
	for len(buf) >= hdrLen {
		id := string(buf[:idLen])
		if id[0] == 0 { // padding
			return nil
		}
		var n int
		switch ver {
		case 2:
			n = int(buf[3])<<16 | int(buf[4])<<8 | int(buf[5])
		case 4:
			n = syncsafe(buf[4:8])
		default:
			n = int(binary.BigEndian.Uint32(buf[4:8]))
		}
		if n < 0 || hdrLen+n > len(buf) {
			return nil
		}
		frame := buf[hdrLen : hdrLen+n]
		buf = buf[hdrLen+n:]
		switch id {
		case "TXXX", "TXX":
			if desc, val, ok := describedText(frame); ok {
				out.set(describedKeys[strings.ToLower(strings.TrimSpace(desc))], val)
			}
		case "TPE1", "TP1":
			out.set(kArtist, plainText(frame))
		case "TPE2", "TP2":
			out.set(kAlbumArtist, plainText(frame))
		case "TALB", "TAL":
			out.set(kAlbum, plainText(frame))
		}
	}
	return nil
}

func syncsafe(b []byte) int {
	return int(b[0]&0x7f)<<21 | int(b[1]&0x7f)<<14 | int(b[2]&0x7f)<<7 | int(b[3]&0x7f)
}

// plainText is a text frame: an encoding byte, then the text (several values are separated by a null).
func plainText(frame []byte) string {
	if len(frame) < 2 {
		return ""
	}
	s := decodeText(frame[0], frame[1:])
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	return s
}

// describedText is a TXXX frame: encoding, a description, the terminator, the value.
func describedText(frame []byte) (desc, val string, ok bool) {
	if len(frame) < 2 {
		return "", "", false
	}
	enc, body := frame[0], frame[1:]
	wide := enc == 1 || enc == 2
	i := -1
	if wide {
		for j := 0; j+1 < len(body); j += 2 {
			if body[j] == 0 && body[j+1] == 0 {
				i = j
				break
			}
		}
	} else {
		for j, c := range body {
			if c == 0 {
				i = j
				break
			}
		}
	}
	if i < 0 {
		return "", "", false
	}
	skip := 1
	if wide {
		skip = 2
	}
	return decodeText(enc, body[:i]), decodeText(enc, body[i+skip:]), true
}

func decodeText(enc byte, b []byte) string {
	switch enc {
	case 0: // ISO-8859-1
		rs := make([]rune, len(b))
		for i, c := range b {
			rs[i] = rune(c)
		}
		return string(rs)
	case 1, 2: // UTF-16 with a byte order mark (1) or big endian without (2)
		var order binary.ByteOrder = binary.BigEndian
		if len(b) >= 2 && enc == 1 {
			switch {
			case b[0] == 0xFF && b[1] == 0xFE:
				order, b = binary.LittleEndian, b[2:]
			case b[0] == 0xFE && b[1] == 0xFF:
				b = b[2:]
			}
		}
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			u = append(u, order.Uint16(b[i:]))
		}
		return string(utf16.Decode(u))
	default: // 3: UTF-8
		return string(b)
	}
}
