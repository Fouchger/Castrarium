package cardigann

import (
	"strings"
	"testing"

	"castrarium/internal/indexers"
)

func TestRutorShape(t *testing.T) {
	body := `<html><body><div id="index"><b>Страницы: 1</b> Результатов поиска 2 (max. 2000)<table width="100%"><tr class="backgr"><td>Добавлен</td><td colspan="2">Название</td><td>Размер</td><td>Пиры</td></tr>` +
		`<tr class="gai"><td>23&nbsp;Июл&nbsp;26</td><td colspan = "2"><a class="downgif" href="//d.rutor.info/download/111"><img alt="D" /></a><a href="magnet:?xt=urn:btih:43dac96caa5b7110fa359fdda61428e99607eefb&dn=rutor.info&tr=udp://opentor.net:6969"><img alt="M" /></a>
<a href="/torrent/111/example-pack-1-0">Example Pack 1.0 [amd64] (2026) PC </a></td>
<td align="right">4.39&nbsp;GB</td><td align="center"><span class="green"><img alt="S" />&nbsp;12</span>&nbsp;<img alt="L" /><span class="red">&nbsp;3</span></td></tr>` +
		`<tr class="tum"><td>14&nbsp;Июн&nbsp;26</td><td ><a class="downgif" href="//d.rutor.info/download/222"><img alt="D" /></a><a href="magnet:?xt=urn:btih:c088536d07fb23f48f40eca9d9d4b4ecc033f4a5&dn=rutor.info"><img alt="M" /></a>
<a href="/torrent/222/second-item">Second Item</a></td> <td align="right">2<img alt="C" /></td>
<td align="right">700&nbsp;MB</td><td align="center"><span class="green"><img alt="S" />&nbsp;0</span>&nbsp;<img alt="L" /><span class="red">&nbsp;0</span></td></tr></table></div></body></html>`
	res := runAgainst(t, "rutor", "/search/0/0/000/0/example", "text/html; charset=utf-8", body, indexers.Query{Text: "example"})
	if len(res) != 2 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "Example Pack 1.0 [amd64] (2026) PC" || r.Seeders != 12 || r.Peers != 15 || r.Size < 4000000000 || r.Size > 4900000000 {
		t.Fatalf("%+v", r)
	}
	if r.InfoHash != "43dac96caa5b7110fa359fdda61428e99607eefb" || !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:43dac96c") || !strings.HasSuffix(r.DownloadURL, "/download/111") {
		t.Fatalf("links %+v", r)
	}
	if len(r.Categories) != 1 || r.PublishDate.Year() != 2026 || r.PublishDate.Month() != 7 || r.PublishDate.Day() != 23 {
		t.Fatalf("cats %v date %v", r.Categories, r.PublishDate)
	}
	if res[1].Title != "Second Item" || res[1].Seeders != 0 {
		t.Fatalf("%+v", res[1])
	}
	none := `<html><body><div id="index"><b>Страницы: 1</b> Результатов поиска 0 (max. 2000)</div></body></html>`
	if got := runAgainst(t, "rutor", "/search/0/0/000/0/zzz", "text/html; charset=utf-8", none, indexers.Query{Text: "zzz"}); len(got) != 0 {
		t.Fatalf("%d results for an empty page", len(got))
	}
}

