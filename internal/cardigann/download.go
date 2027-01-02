package cardigann

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// Download is what a release turns out to be: a magnet link, or the bytes of a torrent file.
type Download struct {
	Magnet string
	File   []byte
}

// Download gets the torrent or magnet of a release, with the session Search used (the login cookies of a private
// tracker). When the definition has a download block the link a search returned is a detail page: it is fetched, and the
// block's selectors say where on it the real link is, as the definitions written for other readers expect. Without one the
// link is the torrent itself.
func (r *Runner) Download(ctx context.Context, link string) (*Download, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.login(ctx); err != nil {
		return nil, err
	}
	d, err := r.download(ctx, link)
	if err != nil && r.Def.Login.Enabled() && errors.Is(err, errSessionLost) {
		r.loggedIn = false
		if err := r.login(ctx); err != nil {
			return nil, err
		}
		return r.download(ctx, link)
	}
	return d, err
}

func (r *Runner) download(ctx context.Context, link string) (*Download, error) {
	target := link
	if sels := r.Def.Download.Selectors; len(sels) > 0 && !strings.HasPrefix(link, "magnet:") {
		method := strings.ToUpper(firstNonEmpty(r.Def.Download.Method, "get"))
		p, err := r.do(ctx, method, link, nil, nil)
		if err != nil {
			return nil, err
		}
		if p.status == 401 || p.status == 403 || (r.Def.Login.Enabled() && onLoginPage(p, r.Def.Login)) {
			return nil, errSessionLost
		}
		if p.status >= 400 {
			return nil, fmt.Errorf("the page of the release answered with status %d", p.status)
		}
		doc, err := goquery.NewDocumentFromReader(bytes.NewReader(p.body))
		if err != nil {
			return nil, err
		}
		found, err := r.downloadLink(htmlNode{doc.Selection}, p.url)
		if err != nil {
			return nil, err
		}
		target = found
	}
	if strings.HasPrefix(target, "magnet:") {
		return &Download{Magnet: target}, nil
	}
	p, err := r.do(ctx, http.MethodGet, target, nil, nil)
	if err != nil {
		return nil, err
	}
	if p.status == 401 || p.status == 403 || (r.Def.Login.Enabled() && onLoginPage(p, r.Def.Login)) {
		return nil, errSessionLost
	}
	if p.status >= 400 {
		return nil, fmt.Errorf("the download answered with status %d", p.status)
	}
	return &Download{File: p.body}, nil
}

// downloadLink applies the download block's selectors to a page and returns the first link they find, made absolute.
func (r *Runner) downloadLink(root node, at *url.URL) (string, error) {
	vars := r.vars()
	for _, s := range r.Def.Download.Selectors {
		sel, err := apply(s.Selector, vars)
		if err != nil {
			return "", err
		}
		found := root.find(sel)
		if len(found) == 0 {
			continue
		}
		attr := firstNonEmpty(s.Attribute, "href")
		v, ok := found[0].text(attr)
		if !ok {
			continue
		}
		if v, err = runFilters(s.Filters, v, vars); err != nil {
			continue
		}
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if strings.HasPrefix(v, "magnet:") {
			return v, nil
		}
		u, err := url.Parse(v)
		if err != nil {
			continue
		}
		if at != nil {
			u = at.ResolveReference(u)
		}
		return u.String(), nil
	}
	return "", errors.New("the page of the release has no download link")
}
