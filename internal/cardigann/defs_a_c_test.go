package cardigann

import (
	"strings"
	"testing"

	"castrarium/internal/indexers"
)

func TestAnimeToshoShape(t *testing.T) {
	body := `<html><body><div><div class="home_list_datesep">06/05/2026</div>
<div class="home_list_entry home_list_entry_alt"><div class="date" title="Date/time submitted: 06/05/2026 11:02">11:02</div>
<div class="size" title="Total file size: 2,012,372,487 bytes">1.874 GB</div>
<div class="link"><a href="https://example.test/view/show-01.n1">Show.01.1080p</a></div>
<div class="links"><a href="https://example.test/dl/1.torrent" class="dllink">Torrent</a>/<a href="magnet:?xt=urn:btih:PDJTN7UDSTJTYMLDI7FWSWCVSAUEFDZA&amp;dn=Show.01">Magnet</a>
<span title="Seeders: 2 / Leechers: 10">[2&#8593;/10&#8595;]</span></div></div>
<div class="home_list_entry"><div class="date" title="Date/time submitted: 04/05/2026 21:50">21:50</div>
<div class="size" title="Total file size: 1,000 bytes">1 KB</div>
<div class="link"><a href="https://example.test/view/show-02.n2">Show.02</a></div>
<div class="links"><a href="magnet:?xt=urn:btih:6924c0f84dbdb157c0c55896a2a80e2c22129712">Magnet</a></div></div></div></body></html>`
	res := runAgainst(t, "animetosho", "/search", "text/html", body, indexers.Query{Text: "show"})
	if len(res) != 2 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "Show.01.1080p" || r.Size != 2012372487 || r.Seeders != 2 || r.Peers != 12 {
		t.Fatalf("%+v", r)
	}
	if len(r.InfoHash) != 40 || !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:PDJT") || !strings.HasSuffix(r.DownloadURL, "/dl/1.torrent") || !strings.HasSuffix(r.InfoURL, "/view/show-01.n1") {
		t.Fatalf("%+v", r)
	}
	if len(r.Categories) != 1 || r.Categories[0] != 5070 || r.PublishDate.Year() != 2026 || r.PublishDate.Month() != 5 || r.PublishDate.Day() != 6 {
		t.Fatalf("cats %v date %v", r.Categories, r.PublishDate)
	}
	if res[1].InfoHash != "6924c0f84dbdb157c0c55896a2a80e2c22129712" || res[1].Size != 1000 {
		t.Fatalf("%+v", res[1])
	}
	none := `<html><body><div><div class="home_list_datesep">-</div><div>No items found!</div></div></body></html>`
	if res := runAgainst(t, "animetosho", "/search", "text/html", none, indexers.Query{Text: "zzzz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestBangumiMoeShape(t *testing.T) {
	body := `{"torrents":[{"_id":"abc123","title":"[Group] Show - 01 (1080p)","downloads":18,"leechers":3,"seeders":7,"publish_time":"2026-09-28T02:01:37.607Z","magnet":"magnet:?xt=urn:btih:5f647b282e8f644ca72ba425179a64e40eae8d02","infoHash":"5f647b282e8f644ca72ba425179a64e40eae8d02","size":"1.04 GB"}],"count":1,"page_count":1,"success":true}`
	res := runAgainst(t, "bangumi-moe", "/api/v2/torrent/search", "application/json", body, indexers.Query{Text: "show"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "[Group] Show - 01 (1080p)" || r.Seeders != 7 || r.Peers != 10 || r.Grabs != 18 || r.Size < 1116000000 || r.Size > 1117000000 || r.InfoHash != "5f647b282e8f644ca72ba425179a64e40eae8d02" {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:5f647b28") || !strings.HasSuffix(r.InfoURL, "/torrent/abc123") || len(r.Categories) != 1 || r.Categories[0] != 5070 || r.PublishDate.Year() != 2026 {
		t.Fatalf("%+v", r)
	}
	none := `{"torrents":[],"count":0,"page_count":0,"success":true}`
	if res := runAgainst(t, "bangumi-moe", "/api/v2/torrent/search", "application/json", none, indexers.Query{Text: "zzzz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}
