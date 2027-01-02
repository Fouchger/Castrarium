package indexers

import (
	"crypto/sha1"
	"encoding/hex"
	"testing"
)

func TestTorrentInfoHash(t *testing.T) {
	info := "d6:lengthi5e4:name1:x12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaae"
	torrent := "d8:announce10:http://t/a4:info" + info + "7:comment2:hie"
	sum := sha1.Sum([]byte(info))
	got, err := TorrentInfoHash([]byte(torrent))
	if err != nil || got != hex.EncodeToString(sum[:]) {
		t.Fatalf("hash %q %v", got, err)
	}
	for _, bad := range []string{"", "x", "d4:infoe", "d4:info", "d3:fooi1ee"} {
		if _, err := TorrentInfoHash([]byte(bad)); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}

func TestMagnetHash(t *testing.T) {
	h := "c12fe1c06bba254a9dc9f519b335aa7c1367a88a"
	if got := MagnetHash("magnet:?xt=urn:btih:" + h + "&dn=x"); got != h {
		t.Fatalf("hex: %q", got)
	}
	if got := MagnetHash("magnet:?xt=urn:btih:YLRAS7WB6AQUI3FBAL5R6BIPWHTS6L4I"); len(got) != 40 {
		t.Fatalf("base32: %q", got)
	}
	if MagnetHash("http://x/y") != "" || MagnetHash("magnet:?dn=x") != "" {
		t.Fatal("not a magnet with a hash")
	}
}
