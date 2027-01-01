package cardigann

import (
	"strings"
	"testing"

	"castrarium/internal/indexers"
)

func TestTorrentsCSVShape(t *testing.T) {
	body := `{"torrents":[{"infohash":"232cd67eb3ffbd7c37bf9ec3ee887417e5ae1ee6","name":"Invented Linux Guide","size_bytes":8554738,"created_unix":1784214068,"seeders":23,"leechers":2,"completed":100,"scraped_date":1796001035,"id":120305}],"next":120305}`
	res := runAgainst(t, "torrentscsv", "/service/search", "application/json", body, indexers.Query{Text: "linux"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "Invented Linux Guide" || r.Seeders != 23 || r.Peers != 25 || r.Size != 8554738 || r.Grabs != 100 || r.InfoHash != "232cd67eb3ffbd7c37bf9ec3ee887417e5ae1ee6" {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:232cd67e") || !strings.Contains(r.MagnetURL, "dn=Invented+Linux+Guide") || len(r.Categories) != 1 || r.Categories[0] != 8010 {
		t.Fatalf("magnet %q cats %v", r.MagnetURL, r.Categories)
	}
	if r.PublishDate.Unix() != 1784214068 {
		t.Fatalf("date %v", r.PublishDate)
	}
	if res := runAgainst(t, "torrentscsv", "/service/search", "application/json", `{"torrents":[],"next":null}`, indexers.Query{Text: "zz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestTorrentKittyShape(t *testing.T) {
	body := `<html><body><table id="archiveResult">
<tr><th class="name">Torrent Description</th><th class="size">Torrent Size</th><th class="date">Upload Date</th><td class="action"></td></tr>
<tr><td class="name">invented-distro-1.0-amd64.iso</td><td class="size">223.04 MB</td><td class="date">2026-07-20</td><td class="action"><a href="/information/E1FC140A6391357FA1CF08DDB70274F9C05EB88B" rel="information">Detail</a><a href="magnet:?xt=urn:btih:E1FC140A6391357FA1CF08DDB70274F9C05EB88B&dn=invented" rel="magnet">Open</a></td></tr>
</table></body></html>`
	res := runAgainst(t, "torrentkitty", "/search/invented/", "text/html", body, indexers.Query{Text: "invented"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "invented-distro-1.0-amd64.iso" || r.Size != int64(233874391) || r.InfoHash != "e1fc140a6391357fa1cf08ddb70274f9c05eb88b" {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:E1FC") || !strings.HasSuffix(r.InfoURL, "/information/E1FC140A6391357FA1CF08DDB70274F9C05EB88B") || len(r.Categories) != 1 || r.Categories[0] != 8010 {
		t.Fatalf("%q %q %v", r.MagnetURL, r.InfoURL, r.Categories)
	}
	if r.PublishDate.Format("2006-01-02") != "2026-07-20" {
		t.Fatalf("date %v", r.PublishDate)
	}
	if res := runAgainst(t, "torrentkitty", "/search/zz/", "text/html", `<html><body><table id="archiveResult"><tr><th class="name">x</th></tr></table></body></html>`, indexers.Query{Text: "zz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestSubsPleaseShape(t *testing.T) {
	body := `{"Invented Show - 12":{"time":"01/01/27","release_date":"Fri, 01 Jan 2027 10:00:00 +0000","show":"Invented Show","episode":"12","downloads":[{"res":"720","magnet":"magnet:?xt=urn:btih:OPJ54OODVM6FHF6EYN37EL52MNMA5OFF&dn=%5BSubsPlease%5D%20Invented%20Show%20-%2012%20%28720p%29%20%5B09481FEB%5D.mkv&xl=735738457&tr=udp%3A%2F%2Fx"},{"res":"1080","magnet":"magnet:?xt=urn:btih:7MQKREFLWT6YWI7ZNTB434YSGIXXTORD&dn=%5BSubsPlease%5D%20Invented%20Show%20-%2012%20%281080p%29%20%5BCCF5F44D%5D.mkv&xl=1400000000&tr=udp%3A%2F%2Fx"}]}}`
	res := runAgainst(t, "subsplease", "/api/", "application/json", body, indexers.Query{Text: "invented"})
	if len(res) != 2 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "[SubsPlease] Invented Show - 12 (720p) [09481FEB].mkv" || r.Size != 735738457 || r.InfoHash == "" {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:OPJ54") || len(r.Categories) != 1 || r.Categories[0] != 5070 {
		t.Fatalf("magnet %q cats %v", r.MagnetURL, r.Categories)
	}
	if res := runAgainst(t, "subsplease", "/api/", "application/json", `[]`, indexers.Query{Text: "zz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}
