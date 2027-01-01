package cardigann

import (
	"strings"
	"testing"

	"castrarium/internal/indexers"
)

func TestDmhyShape(t *testing.T) {
	body := `<html><body><table id="topic_list"><thead><tr><th>date</th></tr></thead><tbody>
<tr class=""><td width="98">2026/12/30 13:31<span style="display: none;">2026/12/30 13:31</span></td>
<td><a class="sort-2" href="/topics/list/sort_id/2"><font>Anime</font></a></td>
<td class="title"><a href="/topics/view/100_Some_Show_01.html" target="_blank">[Group] <span class="keyword">Some</span> Show - 01 [1080p]</a></td>
<td><a class="download-arrow arrow-magnet" href="magnet:?xt=urn:btih:HYLBK7YIPHVUH2PFD5C5JBP676IKO4UD&amp;dn=x">&nbsp;</a>
<a class="download-xl" href="javascript:void(0);" data-magnet="magnet:?xt=urn:btih:3e16157f0879eb43e9e51f45d485feff90a77283" onclick="x()">x</a></td>
<td>699.4MB</td><td><span class="btl_1">12</span></td><td><span class="bts_1">3</span></td><td>99</td><td><a href="/u">user</a></td></tr>
</tbody></table></body></html>`
	res := runAgainst(t, "dmhy", "/topics/list", "text/html", body, indexers.Query{Text: "some show"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "[Group] Some Show - 01 [1080p]" || r.Seeders != 12 || r.Peers != 15 || r.Grabs != 99 || r.InfoHash != "3e16157f0879eb43e9e51f45d485feff90a77283" {
		t.Fatalf("%+v", r)
	}
	if r.Size < 733000000 || r.Size > 734000000 {
		t.Fatalf("size %d", r.Size)
	}
	if !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:") || !strings.HasSuffix(r.InfoURL, "/topics/view/100_Some_Show_01.html") || len(r.Categories) != 1 || r.Categories[0] != 5070 {
		t.Fatalf("%q %q %v", r.MagnetURL, r.InfoURL, r.Categories)
	}
	if r.PublishDate.Year() != 2026 || r.PublishDate.Month() != 12 {
		t.Fatalf("date %v", r.PublishDate)
	}
	none := `<html><body><div>沒有可顯示資源</div></body></html>`
	if res := runAgainst(t, "dmhy", "/topics/list", "text/html", none, indexers.Query{Text: "zzzz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestFilemoodShape(t *testing.T) {
	body := `<html><body><table><tr><td class="dn-title"><p class="filedir">
<a href="/some-tool-1.0.iso-5b1e0d988fc7a0c9e99bd852071681a59974b39f.html" title="Some tool"><span class="highlated">some</span><span>-tool-1.0.iso</span></a></p></td>
<td class="dn-status"><p class="text"><b>979/64</b></p></td><td class="dn-size"><p class="text"><b>6.5 GB</b></p></td>
<td class="dn-btn"><a href="/x.html">DOWNLOAD</a></td></tr>
<tr><td colspan="3"><div></div></td></tr></table></body></html>`
	res := runAgainst(t, "filemood", "/result", "text/html", body, indexers.Query{Text: "some"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "some-tool-1.0.iso" || r.Seeders != 979 || r.Peers != 1043 || r.InfoHash != "5b1e0d988fc7a0c9e99bd852071681a59974b39f" {
		t.Fatalf("%+v", r)
	}
	if r.Size < 6900000000 || r.Size > 7100000000 {
		t.Fatalf("size %d", r.Size)
	}
	if !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:5b1e0d98") || !strings.Contains(r.MagnetURL, "dn=some-tool-1.0.iso") || !strings.HasSuffix(r.InfoURL, ".html") || len(r.Categories) != 1 {
		t.Fatalf("%q %q %v", r.MagnetURL, r.InfoURL, r.Categories)
	}
	if res := runAgainst(t, "filemood", "/result", "text/html", "<html><body></body></html>", indexers.Query{Text: "zzzz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestEztvShape(t *testing.T) {
	body := `{"imdb_id":"0944947","torrents_count":1,"limit":100,"page":1,"torrents":[{"id":3207243,"hash":"a017ac9bf02de9e36f1f9177bdb60612186b0b0d","filename":"Some.Show.S01E10.1080p.WEB.x264-GRP[eztv].mkv","magnet_url":"magnet:?xt=urn:btih:a017ac9bf02de9e36f1f9177bdb60612186b0b0d&dn=Some.Show","title":"Some Show S01E10","season":"1","episode":"10","seeds":5,"peers":2,"date_released_unix":1594711151,"size_bytes":"10387327388"}]}`
	res := runAgainst(t, "eztv", "/api/get-torrents", "application/json", body, indexers.Query{Text: "some show"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "Some.Show.S01E10.1080p.WEB.x264-GRP[eztv].mkv" || r.Seeders != 5 || r.Peers != 7 || r.Size != 10387327388 || r.InfoHash != "a017ac9bf02de9e36f1f9177bdb60612186b0b0d" {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:a017ac9b") || !strings.HasSuffix(r.InfoURL, "/ep/3207243/") || len(r.Categories) != 1 || r.Categories[0] != 5000 {
		t.Fatalf("%q %q %v", r.MagnetURL, r.InfoURL, r.Categories)
	}
	if r.PublishDate.Unix() != 1594711151 {
		t.Fatalf("date %v", r.PublishDate)
	}
	none := `{"imdb_id":"1","torrents_count":0,"limit":100,"page":1}`
	if res := runAgainst(t, "eztv", "/api/get-torrents", "application/json", none, indexers.Query{Text: "zzzz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}
