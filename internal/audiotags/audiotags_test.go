package audiotags

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

const (
	artistMB = "5b11f4ce-a62d-471e-81fc-a69a8278c7da"
	albumMB  = "1b022e01-4da6-387b-8658-8678046e4cef"
	rgMB     = "f5093c06-23e3-404f-aeaa-40f72885ee3a"
)

func want(t *testing.T, got Tags, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if got.AlbumArtistID != artistMB || got.ArtistID != artistMB || got.AlbumID != albumMB || got.ReleaseGroupID != rgMB ||
		got.Artist != "Nirvana" || got.AlbumArtist != "Nirvana" || got.Album != "Nevermind" {
		t.Fatalf("got %+v", got)
	}
}

// ---- ID3 ----

func ss(n int) []byte {
	return []byte{byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
}

func id3Frame(ver int, id string, body []byte) []byte {
	switch ver {
	case 2:
		return append(append([]byte(id), byte(len(body)>>16), byte(len(body)>>8), byte(len(body))), body...)
	case 4:
		return append(append(append([]byte(id), ss(len(body))...), 0, 0), body...)
	}
	n := make([]byte, 4)
	binary.BigEndian.PutUint32(n, uint32(len(body)))
	return append(append(append([]byte(id), n...), 0, 0), body...)
}

func latin(s string) []byte { return append([]byte{0}, s...) }
func txxx(desc, val string, enc byte) []byte {
	switch enc {
	case 1: // UTF-16 LE with BOM
		w := func(s string) []byte {
			b := []byte{0xFF, 0xFE}
			for _, u := range utf16.Encode([]rune(s)) {
				b = append(b, byte(u), byte(u>>8))
			}
			return b
		}
		return append(append(append([]byte{1}, w(desc)...), 0, 0), w(val)...)
	case 3:
		return append(append(append([]byte{3}, desc...), 0), val...)
	}
	return append(append(append([]byte{0}, desc...), 0), val...)
}

func id3File(ver int, frames ...[]byte) []byte {
	var body []byte
	for _, f := range frames {
		body = append(body, f...)
	}
	body = append(body, make([]byte, 20)...) // padding
	h := append([]byte{'I', 'D', '3', byte(ver), 0, 0}, ss(len(body))...)
	return append(append(h, body...), 0xFF, 0xFB, 0x90, 0x00) // and the start of audio
}

func TestID3v23AndV24(t *testing.T) {
	for _, ver := range []int{3, 4} {
		for _, enc := range []byte{0, 1, 3} {
			file := id3File(ver,
				id3Frame(ver, "TPE1", latin("Nirvana")), id3Frame(ver, "TPE2", latin("Nirvana")), id3Frame(ver, "TALB", latin("Nevermind")),
				id3Frame(ver, "TXXX", txxx("MusicBrainz Artist Id", artistMB, enc)),
				id3Frame(ver, "TXXX", txxx("MusicBrainz Album Artist Id", artistMB, enc)),
				id3Frame(ver, "TXXX", txxx("MusicBrainz Album Id", albumMB, enc)),
				id3Frame(ver, "TXXX", txxx("MusicBrainz Release Group Id", rgMB, enc)),
			)
			got, err := ReadFrom(bytes.NewReader(file), ".mp3")
			want(t, got, err)
		}
	}
}

func TestID3v22(t *testing.T) {
	file := id3File(2, id3Frame(2, "TP1", latin("Nirvana")), id3Frame(2, "TP2", latin("Nirvana")), id3Frame(2, "TAL", latin("Nevermind")),
		id3Frame(2, "TXX", txxx("MusicBrainz Artist Id", artistMB, 0)), id3Frame(2, "TXX", txxx("MusicBrainz Album Artist Id", artistMB, 0)),
		id3Frame(2, "TXX", txxx("MusicBrainz Album Id", albumMB, 0)), id3Frame(2, "TXX", txxx("MusicBrainz Release Group Id", rgMB, 0)))
	got, err := ReadFrom(bytes.NewReader(file), ".mp3")
	want(t, got, err)
}

func TestID3IdWithSeveralArtistsTakesTheFirst(t *testing.T) {
	other := "a74b1b7f-71a5-4011-9441-d0b5e4122711"
	file := id3File(3, id3Frame(3, "TXXX", txxx("MusicBrainz Artist Id", artistMB+"/"+other, 0)))
	got, _ := ReadFrom(bytes.NewReader(file), ".mp3")
	if got.ArtistID != artistMB {
		t.Fatalf("%+v", got)
	}
}

func TestID3Untagged(t *testing.T) {
	if _, err := ReadFrom(bytes.NewReader([]byte{0xFF, 0xFB, 0x90, 0, 0, 0, 0, 0, 0, 0, 0, 0}), ".mp3"); err != ErrNoTags {
		t.Fatalf("want ErrNoTags, got %v", err)
	}
}

func TestID3TruncatedDoesNotPanic(t *testing.T) {
	file := id3File(3, id3Frame(3, "TXXX", txxx("MusicBrainz Artist Id", artistMB, 0)))
	for n := 0; n < len(file); n += 7 {
		ReadFrom(bytes.NewReader(file[:n]), ".mp3")
	}
}

// ---- Vorbis comments: FLAC, Ogg Vorbis, Opus ----

func vorbisBlock(comments ...string) []byte {
	le := func(n int) []byte { b := make([]byte, 4); binary.LittleEndian.PutUint32(b, uint32(n)); return b }
	b := append(le(5), "test1"...)
	b = append(b, le(len(comments))...)
	for _, c := range comments {
		b = append(append(b, le(len(c))...), c...)
	}
	return b
}

var vorbisComments = []string{"artist=Nirvana", "ALBUMARTIST=Nirvana", "Album=Nevermind",
	"MUSICBRAINZ_ARTISTID=" + artistMB, "MUSICBRAINZ_ALBUMARTISTID=" + artistMB, "MUSICBRAINZ_ALBUMID=" + albumMB, "MUSICBRAINZ_RELEASEGROUPID=" + rgMB}

func TestFLAC(t *testing.T) {
	streaminfo := append([]byte{0, 0, 0, 34}, make([]byte, 34)...)
	comment := vorbisBlock(vorbisComments...)
	hdr := []byte{0x80 | 4, byte(len(comment) >> 16), byte(len(comment) >> 8), byte(len(comment))}
	file := append(append(append([]byte("fLaC"), streaminfo...), hdr...), comment...)
	got, err := ReadFrom(bytes.NewReader(file), ".flac")
	want(t, got, err)
}

func TestFLACWithoutCommentBlock(t *testing.T) {
	file := append([]byte("fLaC"), 0x80, 0, 0, 34)
	file = append(file, make([]byte, 34)...)
	if _, err := ReadFrom(bytes.NewReader(file), ".flac"); err != ErrNoTags {
		t.Fatalf("got %v", err)
	}
}

// oggPages writes packets into pages, splitting a packet over several pages when it is long.
func oggPages(packets ...[]byte) []byte {
	var out []byte
	seq := 0
	for _, p := range packets {
		for first := true; ; first = false {
			n := len(p)
			take := n
			if take > 255*10 {
				take = 255 * 10
			}
			var segs []byte
			for rest := take; ; rest -= 255 {
				if rest >= 255 {
					segs = append(segs, 255)
					if rest == 255 && take == n {
						segs = append(segs, 0)
						break
					}
					continue
				}
				segs = append(segs, byte(rest))
				break
			}
			_ = first
			h := make([]byte, 27)
			copy(h, "OggS")
			h[26] = byte(len(segs))
			seq++
			out = append(append(append(out, h...), segs...), p[:take]...)
			p = p[take:]
			if len(p) == 0 {
				break
			}
		}
	}
	return out
}

func TestOggVorbisCommentSplitOverPages(t *testing.T) {
	big := append([]string{}, vorbisComments...)
	big = append(big, "COMMENT="+string(bytes.Repeat([]byte("x"), 6000))) // forces several pages
	id := append([]byte("\x01vorbis"), make([]byte, 20)...)
	comment := append([]byte("\x03vorbis"), vorbisBlock(big...)...)
	file := oggPages(id, comment, []byte("\x05vorbis-setup"))
	got, err := ReadFrom(bytes.NewReader(file), ".ogg")
	want(t, got, err)
}

func TestOpus(t *testing.T) {
	head := append([]byte("OpusHead"), make([]byte, 11)...)
	tags := append([]byte("OpusTags"), vorbisBlock(vorbisComments...)...)
	got, err := ReadFrom(bytes.NewReader(oggPages(head, tags)), ".opus")
	want(t, got, err)
}

// ---- MP4 ----

func atomOf(name string, body ...[]byte) []byte {
	var b []byte
	for _, x := range body {
		b = append(b, x...)
	}
	n := make([]byte, 4)
	binary.BigEndian.PutUint32(n, uint32(8+len(b)))
	return append(append(n, name...), b...)
}

func textItem(name, val string) []byte {
	return atomOf(name, atomOf("data", []byte{0, 0, 0, 1, 0, 0, 0, 0}, []byte(val)))
}

func freeform(name, val string) []byte {
	return atomOf("----", atomOf("mean", []byte{0, 0, 0, 0}, []byte("com.apple.iTunes")),
		atomOf("name", []byte{0, 0, 0, 0}, []byte(name)), atomOf("data", []byte{0, 0, 0, 1, 0, 0, 0, 0}, []byte(val)))
}

func TestMP4WithMoovAfterMdat(t *testing.T) {
	ilst := atomOf("ilst", textItem("\xa9ART", "Nirvana"), textItem("aART", "Nirvana"), textItem("\xa9alb", "Nevermind"),
		freeform("MusicBrainz Artist Id", artistMB), freeform("MusicBrainz Album Artist Id", artistMB),
		freeform("MusicBrainz Album Id", albumMB), freeform("MusicBrainz Release Group Id", rgMB))
	meta := atomOf("meta", []byte{0, 0, 0, 0}, ilst)
	moov := atomOf("moov", atomOf("udta", meta))
	file := append(append(atomOf("ftyp", []byte("M4A \x00\x00\x00\x00")), atomOf("mdat", make([]byte, 5000))...), moov...)
	got, err := ReadFrom(bytes.NewReader(file), ".m4a")
	want(t, got, err)
}

func TestUnsupportedAndRead(t *testing.T) {
	if _, err := ReadFrom(bytes.NewReader(nil), ".wav"); err != ErrUnsupported {
		t.Fatalf("got %v", err)
	}
	p := filepath.Join(t.TempDir(), "a.mp3")
	os.WriteFile(p, id3File(3, id3Frame(3, "TXXX", txxx("MusicBrainz Artist Id", artistMB, 0))), 0o644)
	got, err := Read(p)
	if err != nil || got.ArtistID != artistMB {
		t.Fatalf("%+v %v", got, err)
	}
}
