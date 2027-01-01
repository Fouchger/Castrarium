package audiotags

import (
	"encoding/binary"
	"io"
	"strings"
)

// readMP4 reads the iTunes-style tags of an MP4 file: moov > udta > meta > ilst.
func readMP4(r io.ReadSeeker, out fields) error {
	size, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		return ErrNoTags
	}
	start, end, ok := findAtom(r, 0, size, "moov")
	if !ok {
		return ErrNoTags
	}
	start, end, ok = findAtom(r, start, end, "udta")
	if !ok {
		return ErrNoTags
	}
	start, end, ok = findAtom(r, start, end, "meta")
	if !ok {
		return ErrNoTags
	}
	start += 4 // meta is a full box: version and flags
	start, end, ok = findAtom(r, start, end, "ilst")
	if !ok || end-start > maxTagBytes {
		return ErrNoTags
	}
	b := make([]byte, end-start)
	if _, err := r.Seek(start, io.SeekStart); err != nil {
		return ErrNoTags
	}
	if _, err := io.ReadFull(r, b); err != nil {
		return ErrNoTags
	}
	for _, it := range atoms(b) {
		switch it.name {
		case "\xa9ART":
			out.set(kArtist, dataOf(it.body))
		case "aART":
			out.set(kAlbumArtist, dataOf(it.body))
		case "\xa9alb":
			out.set(kAlbum, dataOf(it.body))
		case "----":
			var name, val string
			for _, a := range atoms(it.body) {
				switch a.name {
				case "name":
					if len(a.body) > 4 {
						name = string(a.body[4:])
					}
				case "data":
					val = dataOf(it.body)
				}
			}
			out.set(describedKeys[strings.ToLower(name)], val)
		}
	}
	return nil
}

type atom struct {
	name string
	body []byte
}

// atoms splits a buffer of MP4 atoms.
func atoms(b []byte) []atom {
	var out []atom
	for len(b) >= 8 {
		n := int(binary.BigEndian.Uint32(b))
		if n < 8 || n > len(b) {
			break
		}
		out = append(out, atom{name: string(b[4:8]), body: b[8:n]})
		b = b[n:]
	}
	return out
}

// dataOf is the text of the first "data" atom inside an item (after its 8 bytes of type and locale).
func dataOf(item []byte) string {
	for _, a := range atoms(item) {
		if a.name == "data" && len(a.body) > 8 {
			return string(a.body[8:])
		}
	}
	return ""
}

// findAtom finds a child atom by name between start and end, without reading the other atoms' bodies.
func findAtom(r io.ReadSeeker, start, end int64, name string) (int64, int64, bool) {
	for pos := start; pos+8 <= end; {
		if _, err := r.Seek(pos, io.SeekStart); err != nil {
			return 0, 0, false
		}
		var h [8]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return 0, 0, false
		}
		n := int64(binary.BigEndian.Uint32(h[:4]))
		hdr := int64(8)
		if n == 1 { // 64-bit size
			var big [8]byte
			if _, err := io.ReadFull(r, big[:]); err != nil {
				return 0, 0, false
			}
			n, hdr = int64(binary.BigEndian.Uint64(big[:])), 16
		} else if n == 0 {
			n = end - pos
		}
		if n < hdr || pos+n > end {
			return 0, 0, false
		}
		if string(h[4:8]) == name {
			return pos + hdr, pos + n, true
		}
		pos += n
	}
	return 0, 0, false
}
