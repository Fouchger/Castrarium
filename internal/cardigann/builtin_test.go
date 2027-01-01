package cardigann

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"castrarium/internal/indexers"
)

// Every built-in definition must parse and carry the facts the catalogue promises.
func TestBuiltinDefinitionsAreValid(t *testing.T) {
	c := Builtin()
	if len(c.Problems) > 0 {
		t.Fatalf("problems: %v", c.Problems)
	}
	if len(c.List()) < 3 {
		t.Fatalf("expected the shipped definitions, got %d", len(c.List()))
	}
	for _, d := range c.List() {
		if d.Type != "public" && d.Type != "semi-private" && d.Type != "private" {
			t.Errorf("%s: type must be public, semi-private or private", d.ID)
		}
		if d.Description == "" || d.Language == "" {
			t.Errorf("%s: missing description or language", d.ID)
		}
		if cats, _ := d.Categories(); len(cats) == 0 {
			t.Errorf("%s: no categories", d.ID)
		}
	}
}

// runAgainst serves a fixed answer at the path and runs the built-in definition against it.
func runAgainst(t *testing.T, id, path, contentType, body string, q indexers.Query) []indexers.Result {
	t.Helper()
	def, ok := Builtin().Get(id)
	if !ok {
		t.Fatalf("no built-in definition %q", id)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == path {
			w.Header().Set("Content-Type", contentType)
			_, _ = w.Write([]byte(body))
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	d := *def
	d.Links = StringOrList{srv.URL + "/"}
	res, err := New(&d, nil).Search(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestThePirateBayShape(t *testing.T) {
	body := `[{"id":"7349687","name":"The Matrix (1999) 1080p","info_hash":"D7A46713EAEE18C746B3254B7D1492A50FD9D6CE","leechers":"115","seeders":"852","num_files":"6","username":"x","added":"1339543961","status":"vip","category":"207","imdb":"tt0133093","size":"1992277407"}]`
	res := runAgainst(t, "thepiratebay", "/q.php", "application/json", body, indexers.Query{Text: "matrix"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "The Matrix (1999) 1080p" || r.Seeders != 852 || r.Peers != 967 || r.Size != 1992277407 || r.InfoHash != "d7a46713eaee18c746b3254b7d1492a50fd9d6ce" {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(r.MagnetURL, "magnet:?xt=urn:btih:D7A46713") || !strings.Contains(r.MagnetURL, "dn=The+Matrix") || len(r.Categories) != 1 || r.Categories[0] != 2040 {
		t.Fatalf("magnet %q cats %v", r.MagnetURL, r.Categories)
	}
	if r.PublishDate.Unix() != 1339543961 {
		t.Fatalf("date %v", r.PublishDate)
	}
	none := `[{"id":"0","name":"No results returned","info_hash":"0000000000000000000000000000000000000000","leechers":"0","seeders":"0","num_files":"0","username":"","added":"0","status":"member","category":"0","imdb":"","size":"0"}]`
	if res := runAgainst(t, "thepiratebay", "/q.php", "application/json", none, indexers.Query{Text: "zzzz"}); len(res) != 0 {
		t.Fatalf("the no-results row must not be a release: %+v", res)
	}
}

func TestNyaaShape(t *testing.T) {
	body := `<html><body><table><tbody>
<tr class="default"><td><a href="/?c=1_2" title="Anime - English-translated"><img></a></td>
<td colspan="2"><a href="/view/1#comments" class="comments">1</a><a href="/view/1" title="x">[A&amp;C] One Piece 459</a></td>
<td class="text-center"><a href="/download/1.torrent">d</a><a href="magnet:?xt=urn:btih:6924c0f84dbdb157c0c55896a2a80e2c22129712&amp;dn=x">m</a></td>
<td class="text-center">173.0 GiB</td><td class="text-center" data-timestamp="1798728434">2026-12-31 14:47</td>
<td class="text-center">17</td><td class="text-center">13</td><td class="text-center">37</td></tr></tbody></table></body></html>`
	res := runAgainst(t, "nyaa", "/", "text/html", body, indexers.Query{Text: "one piece"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "[A&C] One Piece 459" || r.Seeders != 17 || r.Peers != 30 || r.Grabs != 37 || r.Size != int64(173*(1<<30)) || r.InfoHash != "6924c0f84dbdb157c0c55896a2a80e2c22129712" {
		t.Fatalf("%+v", r)
	}
	if !strings.HasSuffix(r.DownloadURL, "/download/1.torrent") || !strings.HasSuffix(r.InfoURL, "/view/1") || len(r.Categories) != 1 || r.Categories[0] != 5070 {
		t.Fatalf("%q %q %v", r.DownloadURL, r.InfoURL, r.Categories)
	}
	if res := runAgainst(t, "nyaa", "/", "text/html", "<html>No results found</html>", indexers.Query{Text: "zzzz"}); len(res) != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestInternetArchiveShape(t *testing.T) {
	body := `{"response":{"numFound":1,"start":0,"docs":[{"identifier":"some-item","title":"Some Item","mediatype":"movies","item_size":2048,"publicdate":"2022-05-29T21:06:13Z","downloads":44}]}}`
	res := runAgainst(t, "internetarchive", "/advancedsearch.php", "application/json", body, indexers.Query{Text: "item"})
	if len(res) != 1 {
		t.Fatalf("%d results", len(res))
	}
	r := res[0]
	if r.Title != "Some Item" || r.Size != 2048 || r.Grabs != 44 || !strings.HasSuffix(r.DownloadURL, "/download/some-item/some-item_archive.torrent") || len(r.Categories) != 1 || r.Categories[0] != 2000 {
		t.Fatalf("%+v", r)
	}
	if r.PublishDate.Year() != 2022 {
		t.Fatalf("date %v", r.PublishDate)
	}
}

// TestLiveBuiltin asks the real sites. It needs the internet and is not part of CI: run it with
// CASTRARIUM_LIVE_DEFINITIONS=1 after writing or changing a definition, and record the date in the definition's header.
// liveTerm is the search text for sites where "ubuntu" finds nothing by design (anime-only sites).
var liveTerm = map[string]string{"animetosho": "one piece", "bangumi-moe": "one piece", "subsplease": "one piece"}

func TestLiveBuiltin(t *testing.T) {
	if os.Getenv("CASTRARIUM_LIVE_DEFINITIONS") == "" {
		t.Skip("set CASTRARIUM_LIVE_DEFINITIONS=1 to check the definitions against the real sites")
	}
	for _, d := range Builtin().List() {
		if d.Type != "public" {
			continue
		}
		t.Run(d.ID, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60e9)
			defer cancel()
			term := "ubuntu"
			if w, ok := liveTerm[d.ID]; ok {
				term = w
			}
			res, err := New(d, nil).Search(ctx, indexers.Query{Text: term})
			if err != nil {
				t.Fatal(err)
			}
			if len(res) == 0 {
				t.Fatal("no results for a common search")
			}
			x := res[0]
			if x.Title == "" || (x.DownloadURL == "" && x.MagnetURL == "" && x.InfoHash == "") {
				t.Fatalf("first result is incomplete: %+v", x)
			}
			t.Logf("%d results, first: %q seeders=%d size=%d date=%s cats=%v", len(res), x.Title, x.Seeders, x.Size, x.PublishDate.Format("2006-01-02"), x.Categories)
		})
	}
}

func TestUnverifiedFlag(t *testing.T) {
	d, err := Parse([]byte("id: x\nname: X\ntype: public\nunverified: true\nlinks: [https://x.test]\nsearch: {path: /, rows: {selector: tr}, fields: {title: {selector: td}, download: {selector: a, attribute: href}}}\n"))
	if err != nil || !d.Unverified {
		t.Fatalf("%v %+v", err, d)
	}
}

// TestLiveReport walks the public definitions still marked unverified, one site at a time and slowly, and writes what it
// found to the file named by CASTRARIUM_LIVE_REPORT (one line per definition: id, verdict, result count, search text,
// detail). A site that answers 403, 429 or a browser check is recorded and left alone, never retried.
// CASTRARIUM_LIVE_ONLY limits it to a comma-separated list of ids.
func TestLiveReport(t *testing.T) {
	path := os.Getenv("CASTRARIUM_LIVE_REPORT")
	if path == "" {
		t.Skip("set CASTRARIUM_LIVE_REPORT=<file> to check the unverified public definitions against the real sites")
	}
	only := map[string]bool{}
	for _, id := range strings.Split(os.Getenv("CASTRARIUM_LIVE_ONLY"), ",") {
		if id != "" {
			only[id] = true
		}
	}
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	for _, d := range Builtin().List() {
		if d.Type != "public" || !d.Unverified || (len(only) > 0 && !only[d.ID]) {
			continue
		}
		verdict, n, term, detail := "fail", 0, "", ""
		for _, q := range []string{"ubuntu", "one piece", "2024"} {
			term = q
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			res, err := New(d, nil).Search(ctx, indexers.Query{Text: q})
			cancel()
			if err != nil {
				detail = err.Error()
				if errors.Is(err, ErrChallenge) {
					verdict = "challenge"
				} else if strings.Contains(detail, "status 403") || strings.Contains(detail, "status 429") {
					verdict = "blocked"
				}
				break // an error is recorded once, never retried
			}
			n = len(res)
			if n > 0 {
				x := res[0]
				if x.Title == "" || (x.DownloadURL == "" && x.MagnetURL == "" && x.InfoHash == "") {
					verdict, detail = "incomplete", fmt.Sprintf("%+v", x)
				} else {
					verdict = "ok"
				}
				break
			}
			verdict, detail = "empty", "no results"
			time.Sleep(3 * time.Second)
		}
		fmt.Fprintf(out, "%s\t%s\t%d\t%s\t%s\n", d.ID, verdict, n, term, strings.ReplaceAll(detail, "\n", " "))
		time.Sleep(3 * time.Second)
	}
}

func TestTemplateHyphenConfigAndJoin(t *testing.T) {
	vars := map[string]any{"Config": map[string]any{"filter-id": "2", "on": true}, "Categories": []string{"1", "2"}}
	for tpl, want := range map[string]string{
		"{{ .Config.filter-id }}":                         "2",
		"{{ if .Config.filter-id }}y{{ else }}n{{ end }}": "y",
		"{{ .Config.missing-key }}":                       "",
		`{{ join .Categories "," }}`:                      "1,2",
		`{{ join "," .Categories }}`:                      "1,2",
	} {
		got, err := apply(tpl, vars)
		if err != nil || got != want {
			t.Errorf("%s: got %q %v want %q", tpl, got, err, want)
		}
	}
	if got, err := apply(`{{ join .Categories "," }}`, map[string]any{}); err != nil || got != "" {
		t.Errorf("empty: %q %v", got, err)
	}
}

func TestTemplateNestedAndRegexEscapes(t *testing.T) {
	vars := map[string]any{"Config": map[string]any{}, "Categories": []string{"1", "2"}, "Keywords": "a  b"}
	for tpl, want := range map[string]string{
		`{{ if eq "x{{ join .Categories "," }}" "x1,2" }}yes{{ else }}no{{ end }}`: "yes",
		`{{ re_replace .Keywords "\s+" "-" }}`:                                     "a-b",
		`{{ re_replace "p07 q" "\b0(\d{1})\b" "$1" }}`:                             "p07 q",
		`{{ re_replace "a 07 b" "\b0(\d)\b" "<$1>" }}`:                             "a <7> b",
		`{{ "say \"hi\"" }}`:                                                       `say "hi"`,
	} {
		got, err := apply(tpl, vars)
		if err != nil || got != want {
			t.Errorf("%s: got %q %v want %q", tpl, got, err, want)
		}
	}
}

func TestGoLayoutFromDotNet(t *testing.T) {
	for in, want := range map[string]string{
		"yyyy-MM-dd HH:mm:ss zzz":       "2006-01-02 15:04:05 -07:00",
		"ddd, dd MMM yyyy HH:mm:ss zzz": "Mon, 02 Jan 2006 15:04:05 -07:00",
		"MM/dd/yyyy h:mm tt":            "01/02/2006 3:04 PM",
		"dd 'of' MMMM yyyy":             "02 of January 2006",
		"2006-01-02 15:04":              "2006-01-02 15:04",
		"Jan 2, 2006":                   "Jan 2, 2006",
	} {
		if got := goLayout(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
	got, err := filterDate([]string{"yyyy-MM-dd HH:mm:ss zzz"}, "2020-06-20 10:11:12 +02:00", time.Now())
	if err != nil || !strings.Contains(got, "20 Jun 2020") {
		t.Errorf("%q %v", got, err)
	}
}
