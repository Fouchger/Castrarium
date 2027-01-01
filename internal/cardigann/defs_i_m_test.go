package cardigann

import (
	"strings"
	"testing"

	"castrarium/internal/indexers"
)

func TestKnabenShape(t *testing.T) {
	body := `<html><body><table><tbody>
<tr class="text-nowrap border-start" data-id="9df4c0a9179aa00a65de33c6b99bd24655e1a6ed"><td class="d-last-child"><a href="/browse/4000000/1">PC</a> <x>/</x> <a href="/browse/4004000/1">Unix</a></td>
<td class="text-wrap w-100"><a title="linux-test-1.0-amd64.iso" href="magnet:?xt=urn:btih:9DF4C0A9179AA00A65DE33C6B99BD24655E1A6ED&amp;dn=linux-test-1.0-amd64.iso">linux-test-1.0-amd64.iso</a><span>x</span></td>
<td title="2147483648 Bytes">2.00 GB</td><td title="2026-04-25 00:00:00">2026-04-25</td><td>110</td><td>52</td>
<td><a href="https://example.test/description.php?id=5">Some Site</a></td></tr>
</tbody></table></body></html>`
	res := runAgainst(t, "knaben", "/search/linux/0/1/seeders", "text/html", body, indexers.Query{Text: "linux"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "linux-test-1.0-amd64.iso" || r.Seeders != 110 || r.Peers != 162 || r.Size != 2147483648 || r.InfoHash != "9df4c0a9179aa00a65de33c6b99bd24655e1a6ed" {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:9DF4C0A9") || r.InfoURL != "https://example.test/description.php?id=5" || len(r.Categories) != 1 || r.Categories[0] != 4000 {
		t.Fatalf("magnet %q info %q cats %v", r.MagnetURL, r.InfoURL, r.Categories)
	}
	if r.PublishDate.Year() != 2026 {
		t.Fatalf("date %v", r.PublishDate)
	}
	if res := runAgainst(t, "knaben", "/search/zzzz/0/1/seeders", "text/html", "<html><body><table></table></body></html>", indexers.Query{Text: "zzzz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestLimeTorrentsShape(t *testing.T) {
	body := `<html><body>
<table class="table2"><tr><th>Sponsored</th></tr><tr bgcolor="#FFFFFF"><td class="tdleft"><div class="tt-name"><a href="/ad/">Ad</a></div></td><td class="tdseed">1 KB/Sec</td></tr></table>
<table class="table2"><tr><th>Torrent Name</th></tr>
<tr bgcolor="#F4F4F4"><td class="tdleft"><div class="tt-name"><a href="http://itorrents.example/torrent/3A62D2B4A61D474B5AF9150F30EBA41C44D79A05.torrent?title=Test-Linux" rel="nofollow" class="csprite_dl14"></a><a href="/Test-Linux-torrent-1.html">Test Linux 1.0</a></div></td>
<td class="tdnormal">1 Year+ - in Applications</a></td><td class="tdnormal">25.5 MB</td><td class="tdseed">1,413</td><td class="tdleech">34</td><td class="tdright"></td></tr>
</table></body></html>`
	res := runAgainst(t, "limetorrents", "/search/all/linux/seeds/1/", "text/html", body, indexers.Query{Text: "linux"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "Test Linux 1.0" || r.Seeders != 1413 || r.Peers != 1447 || r.Size != 26738688 || r.InfoHash != "3a62d2b4a61d474b5af9150f30eba41c44d79a05" {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.DownloadURL, "/torrent/3A62D2B4A61D474B5AF9150F30EBA41C44D79A05.torrent") || !strings.HasSuffix(r.InfoURL, "/Test-Linux-torrent-1.html") || len(r.Categories) != 1 || r.Categories[0] != 4000 {
		t.Fatalf("%q %q %v", r.DownloadURL, r.InfoURL, r.Categories)
	}
	if r.PublishDate.IsZero() {
		t.Fatal("no date")
	}
	if res := runAgainst(t, "limetorrents", "/search/all/zzzz/seeds/1/", "text/html", "<html>No results found</html>", indexers.Query{Text: "zzzz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestLinuxTrackerShape(t *testing.T) {
	body := `<html><body><table class="torrent-table"><thead><tr><th>Name</th></tr></thead><tbody>
<tr><td class="torrent-name-cell"><a class="torrent-name" href="/torrents/e8cbdb334ffaa758d79ec634797b8c8b160a19d6/">Test-Distro-1.0-x86_64</a></td>
<td><span class="category-badge">Test</span></td><td class="muted-cell">Oct 30, 2026</td><td class="numeric muted-cell">516.5 MB</td>
<td class="numeric seeds stat-stack"><strong>3</strong></td><td class="numeric leeches stat-stack"><strong>1</strong></td><td class="numeric stat-stack"><strong>15</strong></td></tr>
</tbody></table></body></html>`
	res := runAgainst(t, "linuxtracker", "/torrents/", "text/html", body, indexers.Query{Text: "distro"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "Test-Distro-1.0-x86_64" || r.Seeders != 3 || r.Peers != 4 || r.Grabs != 15 || r.Size != 541589504 || r.InfoHash != "e8cbdb334ffaa758d79ec634797b8c8b160a19d6" {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:e8cbdb33") || !strings.HasSuffix(r.InfoURL, "/torrents/e8cbdb334ffaa758d79ec634797b8c8b160a19d6/") || len(r.Categories) != 1 || r.Categories[0] != 4020 {
		t.Fatalf("%q %q %v", r.MagnetURL, r.InfoURL, r.Categories)
	}
	if r.PublishDate.Year() != 2026 || r.PublishDate.Month() != 10 {
		t.Fatalf("date %v", r.PublishDate)
	}
	if res := runAgainst(t, "linuxtracker", "/torrents/", "text/html", `<html><div class="empty-state">x</div></html>`, indexers.Query{Text: "zzzz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}
