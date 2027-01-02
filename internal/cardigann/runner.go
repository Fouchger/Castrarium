package cardigann

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/indexers"

	"github.com/PuerkitoBio/goquery"
)

// maxPage caps what is read from one response.
const maxPage = 16 << 20

// rawKey carries a query string that is sent exactly as written (some sites care about the order of the parameters).
const rawKey = "\x00raw"

// ErrChallenge means the site answered with a bot check (for example Cloudflare's "Just a moment") that was not passed:
// no Solver is set, or the page was still a check after one solve.
var ErrChallenge = errors.New("the site asked for a browser check that was not passed")

// Solver passes a browser check for one request (GET or POST; the answer carries the page). internal/solver's adapter is the
// intended implementation. The runner detects the challenge (see isChallenge), calls Solve once, keeps the returned
// cookies in the client's jar and switches to the returned user agent so later requests are not challenged again.
type Solver interface {
	Solve(ctx context.Context, req SolveRequest) (*SolveResult, error)
}

// SolveRequest is a request the runner could not complete.
type SolveRequest struct {
	Method, URL string
	Form        url.Values
	UserAgent   string
	Cookies     []*http.Cookie
}

// SolveResult is the solved page.
type SolveResult struct {
	Status    int
	URL       string
	Body      []byte
	UserAgent string
	// Solver is optional: it passes browser checks (see Solver).
	Solver  Solver
	Cookies []*http.Cookie
}

// Runner logs in to one tracker and searches it.
type Runner struct {
	Def    *Definition
	Config map[string]string // the user's settings (username, password, cookie, ...)
	HTTP   *http.Client      // optional: the one client every request goes through; made with a cookie jar when nil
	// UserAgent is sent with every request (a solver transport may replace it for hosts it has cleared).
	UserAgent string
	// Solver is optional: it passes browser checks (see Solver).
	Solver Solver

	mu       sync.Mutex
	base     *url.URL
	loggedIn bool
	lastReq  time.Time
}

// New makes a runner.
func New(def *Definition, config map[string]string) *Runner {
	return &Runner{Def: def, Config: config, UserAgent: "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"}
}

func (r *Runner) client() *http.Client {
	if r.HTTP == nil {
		jar, _ := cookiejar.New(nil)
		r.HTTP = &http.Client{Timeout: 30 * time.Second, Jar: jar, CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return nil
		}}
	}
	return r.HTTP
}

// page is a response that has been read.
type page struct {
	status int
	url    *url.URL
	header http.Header
	body   []byte
}

func (r *Runner) vars() map[string]any {
	cfg := map[string]string{}
	for _, s := range r.Def.Settings {
		if d := s.DefaultValue(); d != "" {
			cfg[s.Name] = d
		}
	}
	for k, v := range r.Config {
		cfg[k] = v
	}
	return baseVars(cfg, time.Now())
}

// do sends one request, waiting for the definition's request delay and passing challenges to the solver.
func (r *Runner) do(ctx context.Context, method, target string, form url.Values, headers map[string]string) (*page, error) {
	if d := time.Duration(r.Def.RequestDelay * float64(time.Second)); d > 0 {
		if wait := time.Until(r.lastReq.Add(d)); wait > 0 {
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	r.lastReq = time.Now()

	var body io.Reader
	raw, hasRaw := "", false
	if v, ok := form[rawKey]; ok && len(v) == 1 {
		raw, hasRaw = v[0], true
		form = url.Values{}
	}
	if method == http.MethodPost {
		if hasRaw {
			body = strings.NewReader(raw)
		} else {
			body = strings.NewReader(form.Encode())
		}
	} else if len(form) > 0 || hasRaw {
		u, err := url.Parse(target)
		if err != nil {
			return nil, err
		}
		if hasRaw {
			u.RawQuery = strings.TrimPrefix(u.RawQuery+"&"+raw, "&")
		} else {
			q := u.Query()
			for k, vs := range form {
				for _, v := range vs {
					q.Add(k, v)
				}
			}
			u.RawQuery = q.Encode()
		}
		target = u.String()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", r.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := r.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("the request to %s failed: %w", hostOf(target), errors.Unwrap(err))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return nil, err
	}
	p := &page{status: resp.StatusCode, url: resp.Request.URL, header: resp.Header, body: b}
	if isChallenge(p) {
		if r.Solver == nil {
			return nil, ErrChallenge
		}
		// one solve per request: the answer is used as it is, and a page that is still a check is an error
		jar := r.client().Jar
		var cookies []*http.Cookie
		if jar != nil {
			cookies = jar.Cookies(resp.Request.URL)
		}
		res, err := r.Solver.Solve(ctx, SolveRequest{Method: method, URL: target, Form: form, UserAgent: r.UserAgent, Cookies: cookies})
		if err != nil {
			return nil, fmt.Errorf("the browser check could not be passed: %w", err)
		}
		if res.UserAgent != "" {
			r.UserAgent = res.UserAgent
		}
		if jar != nil {
			jar.SetCookies(resp.Request.URL, res.Cookies)
		}
		u, _ := url.Parse(res.URL)
		if u == nil {
			u = resp.Request.URL
		}
		p = &page{status: res.Status, url: u, header: http.Header{}, body: res.Body}
		if isChallenge(p) {
			return nil, ErrChallenge
		}
	}
	return p, nil
}

func hostOf(s string) string {
	if u, err := url.Parse(s); err == nil {
		return u.Host
	}
	return "the site"
}

var challengeTitle = regexp.MustCompile(`(?i)<title>\s*(just a moment|attention required|ddos-guard|checking your browser)`)

// isChallenge spots a bot check: Cloudflare marks one with a cf-mitigated header, or serves a 403/503 page with a known title.
func isChallenge(p *page) bool {
	if strings.EqualFold(p.header.Get("Cf-Mitigated"), "challenge") {
		return true
	}
	if p.status == 403 || p.status == 503 || p.status == 429 {
		head := p.body
		if len(head) > 4096 {
			head = head[:4096]
		}
		return challengeTitle.Match(head)
	}
	return false
}

func (r *Runner) resolve(p string) (string, error) {
	if strings.HasPrefix(p, "magnet:") {
		return p, nil
	}
	if r.base == nil {
		return "", errors.New("no working site address yet")
	}
	u, err := url.Parse(p)
	if err != nil {
		return "", err
	}
	return r.base.ResolveReference(u).String(), nil
}

// pickBase finds the first link of the definition that answers.
func (r *Runner) pickBase(ctx context.Context) error {
	if r.base != nil {
		return nil
	}
	links := append([]string{}, r.Def.Links...)
	if c := strings.TrimSpace(r.Config["url"]); c != "" {
		links = append([]string{c}, links...)
	}
	// A link that answers is usable even if its front page does not (some sites are only a service with no page at the
	// root, and answer 5xx there). Such a link is kept as a fallback and used when no other link answers better.
	var last error
	var fallback *url.URL
	base := func(l string) *url.URL {
		u, _ := url.Parse(l)
		if !strings.HasSuffix(u.Path, "/") {
			u.Path += "/"
		}
		return u
	}
	for _, l := range links {
		if indexers.ValidateURL(l) != nil {
			continue
		}
		p, err := r.do(ctx, http.MethodGet, l, nil, nil)
		if err != nil {
			last = err
			continue
		}
		if p.status >= 500 {
			last = fmt.Errorf("%s answered with status %d", hostOf(l), p.status)
			if fallback == nil {
				fallback = base(l)
			}
			continue
		}
		r.base = base(l)
		return nil
	}
	if fallback != nil {
		r.base = fallback
		return nil
	}
	if last == nil {
		last = errors.New("the definition has no usable link")
	}
	return last
}

// Login signs in when the definition has a login step and the session is not already valid.
func (r *Runner) Login(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.login(ctx)
}

func (r *Runner) login(ctx context.Context) error {
	if err := r.pickBase(ctx); err != nil {
		return err
	}
	l := r.Def.Login
	if !l.Enabled() || r.loggedIn {
		return nil
	}
	vars := r.vars()
	inputs := map[string]string{}
	for k, v := range l.Inputs {
		out, err := apply(v, vars)
		if err != nil {
			return err
		}
		inputs[k] = out
	}
	headers := map[string]string{}
	for k, v := range l.Headers {
		out, err := apply(v, vars)
		if err != nil {
			return err
		}
		headers[k] = out
	}
	target, err := r.resolve(l.Path)
	if err != nil {
		return err
	}
	switch strings.ToLower(l.Method) {
	case "cookie":
		if err := r.setCookies(target, inputs["cookie"]); err != nil {
			return err
		}
	case "post":
		p, err := r.do(ctx, http.MethodPost, target, toValues(inputs), headers)
		if err != nil {
			return err
		}
		if err := r.loginResult(p); err != nil {
			return err
		}
	case "get":
		p, err := r.do(ctx, http.MethodGet, target, toValues(inputs), headers)
		if err != nil {
			return err
		}
		if err := r.loginResult(p); err != nil {
			return err
		}
	default: // form: load the page, keep its hidden inputs, add ours, submit
		p, err := r.do(ctx, http.MethodGet, target, nil, headers)
		if err != nil {
			return err
		}
		form, action, method := readForm(p, l.Form)
		for k, v := range inputs {
			form.Set(k, v)
		}
		if action == "" {
			action = p.url.String()
		} else if u, err := url.Parse(action); err == nil {
			action = p.url.ResolveReference(u).String()
		}
		p, err = r.do(ctx, method, action, form, headers)
		if err != nil {
			return err
		}
		if err := r.loginResult(p); err != nil {
			return err
		}
	}
	if !l.Test.empty() {
		ok, err := r.passesTest(ctx, l.Test)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("the login did not work: the page that needs a signed-in user did not load")
		}
	}
	r.loggedIn = true
	return nil
}

func toValues(m map[string]string) url.Values {
	v := url.Values{}
	for k, x := range m {
		v.Set(k, x)
	}
	return v
}

// readForm returns the inputs of a form with their values, its action and its method.
func readForm(p *page, selector string) (url.Values, string, string) {
	vals := url.Values{}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(p.body))
	if err != nil {
		return vals, "", http.MethodPost
	}
	if selector == "" {
		selector = "form"
	}
	f := doc.Find(selector).First()
	f.Find("input[name], select[name], textarea[name]").Each(func(_ int, s *goquery.Selection) {
		t := strings.ToLower(s.AttrOr("type", "text"))
		if t == "submit" || t == "button" || t == "image" || t == "file" {
			return
		}
		if (t == "checkbox" || t == "radio") && !s.Is("[checked]") {
			return
		}
		vals.Set(s.AttrOr("name", ""), s.AttrOr("value", ""))
	})
	method := http.MethodPost
	if strings.EqualFold(f.AttrOr("method", "post"), "get") {
		method = http.MethodGet
	}
	return vals, f.AttrOr("action", ""), method
}

func (r *Runner) setCookies(target, header string) error {
	u, err := url.Parse(target)
	if err != nil {
		return err
	}
	req := http.Request{Header: http.Header{"Cookie": {header}}}
	cookies := req.Cookies()
	if len(cookies) == 0 {
		return errors.New("the cookie setting is empty or not in the form name=value; name2=value2")
	}
	jar := r.client().Jar
	if jar == nil {
		return errors.New("a custom HTTP client without a cookie jar cannot hold a login cookie")
	}
	jar.SetCookies(u, cookies)
	return nil
}

// loginResult turns a login response into an error when the definition's error blocks match it.
func (r *Runner) loginResult(p *page) error {
	if p.status >= 400 {
		return fmt.Errorf("the login answered with status %d", p.status)
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(p.body))
	if err != nil {
		return nil
	}
	for _, e := range r.Def.Login.Error {
		hit := false
		switch {
		case e.Path != "":
			hit = p.url.Path == e.Path || strings.HasSuffix(p.url.Path, e.Path)
		case e.Selector != "":
			hit = doc.Find(e.Selector).Length() > 0
		}
		if !hit {
			continue
		}
		msg := "the login was refused"
		if !e.Message.Empty() {
			if m, err := e.Message.value(htmlNode{doc.Selection}, r.vars()); err == nil && strings.TrimSpace(m) != "" {
				msg = strings.TrimSpace(m)
			}
		} else if e.Selector != "" {
			if m := strings.TrimSpace(doc.Find(e.Selector).First().Text()); m != "" {
				msg = m
			}
		}
		return errors.New(msg)
	}
	return nil
}

func (r *Runner) passesTest(ctx context.Context, t PageTest) (bool, error) {
	target := ""
	if t.Path != "" {
		var err error
		if target, err = r.resolve(t.Path); err != nil {
			return false, err
		}
	} else {
		target = r.base.String()
	}
	p, err := r.do(ctx, http.MethodGet, target, nil, nil)
	if err != nil {
		return false, err
	}
	if p.status >= 400 {
		return false, nil
	}
	if t.Path != "" && !strings.HasSuffix(strings.TrimSuffix(p.url.Path, "/"), strings.TrimSuffix(strings.SplitN(t.Path, "?", 2)[0], "/")) {
		return false, nil // redirected away, normally to the login page
	}
	if t.Selector != "" {
		doc, err := goquery.NewDocumentFromReader(bytes.NewReader(p.body))
		if err != nil {
			return false, err
		}
		return doc.Find(t.Selector).Length() > 0, nil
	}
	return true, nil
}

// Test checks the definition end to end: a working address, the login, and a search that returns rows.
func (r *Runner) Test(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.login(ctx); err != nil {
		return err
	}
	_, err := r.search(ctx, indexers.Query{})
	return err
}

// Search asks the tracker.
func (r *Runner) Search(ctx context.Context, q indexers.Query) ([]indexers.Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.login(ctx); err != nil {
		return nil, err
	}
	res, err := r.search(ctx, q)
	if err != nil && r.Def.Login.Enabled() && errors.Is(err, errSessionLost) {
		r.loggedIn = false
		if err := r.login(ctx); err != nil {
			return nil, err
		}
		return r.search(ctx, q)
	}
	return res, err
}

var errSessionLost = errors.New("the session is no longer signed in")

// queryVars are the variables a search template sees.
func (r *Runner) queryVars(q indexers.Query) map[string]any {
	v := r.vars()
	keywords := strings.TrimSpace(q.Text)
	if keywords == "" && q.Artist != "" {
		keywords = strings.TrimSpace(q.Artist + " " + q.Album)
	}
	if kf := r.Def.Search.KeywordsFilters; len(kf) > 0 {
		if out, err := runFilters(kf, keywords, v); err == nil {
			keywords = out
		}
	}
	cats := r.trackerCategories(q.Categories)
	season, ep := "", ""
	if q.Season > 0 {
		season = strconv.Itoa(q.Season)
	}
	if q.Episode > 0 {
		ep = strconv.Itoa(q.Episode)
	}
	imdb := strings.TrimPrefix(q.IMDbID, "tt")
	qv := map[string]any{"Series": "", "Ep": ep, "Season": season, "Year": "", "IMDBID": "", "IMDBIDShort": imdb, "TMDBID": "", "TVDBID": "", "Artist": q.Artist, "Album": q.Album}
	if q.Year > 0 {
		qv["Year"] = strconv.Itoa(q.Year)
	}
	if imdb != "" {
		qv["IMDBID"] = "tt" + imdb
	}
	if q.TMDbID > 0 {
		qv["TMDBID"] = strconv.Itoa(q.TMDbID)
	}
	if q.TVDbID > 0 {
		qv["TVDBID"] = strconv.Itoa(q.TVDbID)
	}
	v["Keywords"] = keywords
	v["Query"] = qv
	v["Categories"] = cats
	return v
}

// trackerCategories turns standard category ids into the tracker's own ids (a parent id selects its sub-categories).
func (r *Runner) trackerCategories(std []int) []string {
	cats, _ := r.Def.Categories()
	var out []string
	seen := map[string]bool{}
	for _, want := range std {
		for _, c := range cats {
			if c.Standard.ID == want || c.Standard.Parent == want {
				if !seen[c.TrackerID] {
					seen[c.TrackerID] = true
					out = append(out, c.TrackerID)
				}
			}
		}
	}
	return out
}

func (r *Runner) search(ctx context.Context, q indexers.Query) ([]indexers.Result, error) {
	vars := r.queryVars(q)
	var all []indexers.Result
	var firstErr error
	for _, sp := range r.Def.Search.Paths {
		// a path listing categories only applies when the query's categories include one of them (or names none)
		if len(sp.Categories) > 0 && len(q.Categories) > 0 {
			hit := false
			for _, c := range vars["Categories"].([]string) {
				for _, pc := range sp.Categories {
					hit = hit || c == pc
				}
			}
			if !hit {
				continue
			}
		}
		res, err := r.searchPath(ctx, sp, vars)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		all = append(all, res...)
	}
	if len(all) == 0 && firstErr != nil {
		return nil, firstErr
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 100
	}
	if len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

func (r *Runner) searchPath(ctx context.Context, sp SearchPath, vars map[string]any) ([]indexers.Result, error) {
	s := r.Def.Search
	path, err := apply(sp.Path, pathVars(sp.Path, vars))
	if err != nil {
		return nil, err
	}
	target, err := r.resolve(path)
	if err != nil {
		return nil, err
	}
	inputs := map[string]string{}
	if sp.InheritInputs == nil || *sp.InheritInputs {
		for k, v := range s.Inputs {
			inputs[k] = v
		}
	}
	for k, v := range sp.Inputs {
		inputs[k] = v
	}
	form := url.Values{}
	for k, v := range inputs {
		out, err := apply(v, vars)
		if err != nil {
			return nil, err
		}
		if k == "$raw" && len(inputs) == 1 { // the only input: sent exactly as written, in that order
			form.Set(rawKey, out)
			continue
		}
		if k == "$raw" { // a ready-made query string, merged with the other inputs
			if extra, err := url.ParseQuery(out); err == nil {
				for ek, evs := range extra {
					for _, ev := range evs {
						form.Add(ek, ev)
					}
				}
			}
			continue
		}
		if out == "" && strings.Contains(v, "{{") {
			continue // a parameter that has no value is left out
		}
		form.Set(k, out)
	}
	method := strings.ToUpper(firstNonEmpty(sp.Method, s.Method, "get"))
	headers := map[string]string{}
	for k, v := range s.Headers {
		out, err := apply(v, vars)
		if err != nil {
			return nil, err
		}
		headers[k] = out
	}
	p, err := r.do(ctx, method, target, form, headers)
	if err != nil {
		return nil, err
	}
	if p.status == 401 || p.status == 403 || (r.Def.Login.Enabled() && onLoginPage(p, r.Def.Login)) {
		return nil, errSessionLost
	}
	if p.status >= 400 {
		return nil, fmt.Errorf("the search answered with status %d", p.status)
	}
	rt := strings.ToLower(firstNonEmpty(sp.Response.Type, s.Response.Type, "html"))
	noRes := firstNonEmpty(sp.Response.NoResultsMessage, s.Response.NoResultsMessage)
	if noRes != "" && bytes.Contains(p.body, []byte(noRes)) {
		return nil, nil
	}
	return r.readResults(p, rt, vars)
}

func onLoginPage(p *page, l Login) bool {
	return l.Path != "" && strings.HasSuffix(p.url.Path, strings.SplitN(l.Path, "?", 2)[0]) && len(l.Path) > 1
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func (r *Runner) readResults(p *page, kind string, vars map[string]any) ([]indexers.Result, error) {
	var root node
	switch kind {
	case "json":
		var v any
		if err := json.Unmarshal(p.body, &v); err != nil {
			return nil, errors.New("the answer is not JSON")
		}
		root = jsonNode{v: v}
	default:
		doc, err := goquery.NewDocumentFromReader(bytes.NewReader(p.body))
		if err != nil {
			return nil, err
		}
		root = htmlNode{doc.Selection}
	}
	if c := r.Def.Search.Rows.Count; c.Selector != "" { // the answer says how many there are: none means no rows
		if v, err := c.value(root, vars); err == nil && strings.TrimSpace(v) == "0" {
			return nil, nil
		}
	}
	rows := r.expandRows(root.find(r.Def.Search.Rows.Selector.Selector))
	if n := r.Def.Search.Rows.After; n > 0 && len(rows) > n {
		rows = rows[n:]
	} else if n > 0 {
		rows = nil
	}
	var out []indexers.Result
	for _, row := range rows {
		if rm := r.Def.Search.Rows.Remove; rm != "" {
			row.remove(rm)
		}
		res, ok := r.readRow(row, p, vars)
		if ok {
			out = append(out, res)
		}
	}
	return out, nil
}

// readRow reads the fields in order; a later field can use the earlier ones as {{ .Result.name }}.
func (r *Runner) readRow(row node, p *page, vars map[string]any) (indexers.Result, bool) {
	result := map[string]any{}
	v := map[string]any{}
	for k, x := range vars {
		v[k] = x
	}
	v["Result"] = result
	for _, f := range r.Def.Search.Fields {
		name := strings.TrimSuffix(f.Name, "_optional")
		val, err := f.Sel.value(row, v)
		if err != nil {
			if strings.HasSuffix(f.Name, "_optional") || f.Sel.Optional {
				result[name] = ""
				continue
			}
			slog.Debug("a row was skipped: a required field could not be read", "definition", r.Def.ID, "field", f.Name, "error", err)
			return indexers.Result{}, false // a row without a required field is not a release
		}
		result[name] = val
	}
	return toResult(result, r.Def, r.base, p), true
}

var (
	sizeRe  = regexp.MustCompile(`(?i)^\s*([\d.,]+)\s*([kmgtp]?i?b|bytes?)?\s*$`)
	hashRe  = regexp.MustCompile(`(?i)btih:([0-9a-f]{40}|[a-z2-7]{32})`)
	digitRe = regexp.MustCompile(`[^\d]`)
)

func parseSize(s string) int64 {
	m := sizeRe.FindStringSubmatch(strings.ReplaceAll(s, "\u00a0", " "))
	if m == nil {
		return 0
	}
	num := m[1]
	if strings.Count(num, ",") > 0 && strings.Contains(num, ".") {
		num = strings.ReplaceAll(num, ",", "")
	} else {
		num = strings.ReplaceAll(num, ",", ".")
	}
	f, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0
	}
	unit := strings.ToLower(m[2])
	mult := float64(1)
	switch {
	case strings.HasPrefix(unit, "k"):
		mult = 1 << 10
	case strings.HasPrefix(unit, "m"):
		mult = 1 << 20
	case strings.HasPrefix(unit, "g"):
		mult = 1 << 30
	case strings.HasPrefix(unit, "t"):
		mult = 1 << 40
	case strings.HasPrefix(unit, "p"):
		mult = 1 << 50
	}
	return int64(f * mult)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(digitRe.ReplaceAllString(s, ""))
	return n
}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return strings.TrimSpace(s) }

// toResult maps the field values to a release. Field names follow the original Cardigann: title, details, download,
// magnet, infohash, category, size, seeders, leechers, grabs, date, downloadvolumefactor, uploadvolumefactor.
func toResult(f map[string]any, def *Definition, base *url.URL, p *page) indexers.Result {
	abs := func(s string) string {
		if s == "" || strings.HasPrefix(s, "magnet:") {
			return s
		}
		if u, err := url.Parse(s); err == nil {
			return base.ResolveReference(u).String()
		}
		return s
	}
	res := indexers.Result{Title: str(f, "title"), Protocol: indexers.Torznab}
	res.InfoURL = abs(str(f, "details"))
	res.DownloadURL = abs(str(f, "download"))
	res.MagnetURL = str(f, "magnet")
	res.InfoHash = strings.ToLower(str(f, "infohash"))
	if res.InfoHash == "" && res.MagnetURL != "" {
		if m := hashRe.FindStringSubmatch(res.MagnetURL); m != nil {
			res.InfoHash = strings.ToLower(m[1])
		}
	}
	res.InfoHash = hexHash(res.InfoHash)
	res.Size = parseSize(str(f, "size"))
	res.Seeders = atoi(str(f, "seeders"))
	res.Peers = atoi(str(f, "leechers")) + res.Seeders
	res.Grabs = atoi(str(f, "grabs"))
	if d := str(f, "date"); d != "" {
		if t, err := time.Parse(outputTime, d); err == nil {
			res.PublishDate = t
		} else if t, err := time.Parse(time.RFC3339, d); err == nil {
			res.PublishDate = t
		}
	}
	if v := str(f, "downloadvolumefactor"); v != "" {
		if x, err := strconv.ParseFloat(v, 64); err == nil && x == 0 {
			res.Freeleech = true
		}
	}
	cats, _ := def.Categories()
	for _, id := range strings.Split(str(f, "category"), ",") {
		id = strings.TrimSpace(id)
		for _, c := range cats {
			if c.TrackerID == id {
				res.Categories = append(res.Categories, c.Standard.ID)
			}
		}
	}
	res.GUID = firstNonEmpty(res.InfoURL, res.DownloadURL, res.MagnetURL, res.InfoHash)
	return res
}

// hexHash turns a 32-character base32 info hash (as some magnet links carry) into the usual 40-character hex form.
func hexHash(h string) string {
	if len(h) != 32 {
		return h
	}
	b, err := base32.StdEncoding.DecodeString(strings.ToUpper(h))
	if err != nil || len(b) != 20 {
		return h
	}
	return hex.EncodeToString(b)
}

// SeedCookies puts a cookie header ("name=value; name2=value2") into the runner's jar for target's site, for cookies a
// person earned in a browser (Locksmith's interactive session). A header without any cookie is an error.
func (r *Runner) SeedCookies(target, header string) error {
	u, err := url.Parse(target)
	if err != nil || u.Host == "" {
		return errors.New("the address of the tracker is not valid")
	}
	req := http.Request{Header: http.Header{"Cookie": {header}}}
	cookies := req.Cookies()
	if len(cookies) == 0 {
		return errors.New("no cookies in the saved browser session")
	}
	jar := r.client().Jar
	if jar == nil {
		return errors.New("a custom HTTP client without a cookie jar cannot hold cookies")
	}
	jar.SetCookies(u, cookies)
	return nil
}

// pathVars is vars with the search text made safe to put in a URL, for a path template. A definition writes
// "search?q={{ .Keywords }}" and expects "one piece" to arrive as "one%20piece"; left as it is the space goes out raw and
// the site answers 400. A template that already encodes the text itself (the urlencode filter) is left alone, so it is
// not encoded twice. "%20" rather than "+" because the text may land in a path segment as well as in a query.
func pathVars(path string, vars map[string]any) map[string]any {
	kw, ok := vars["Keywords"].(string)
	if !ok || kw == "" || strings.Contains(path, "urlencode") {
		return vars
	}
	out := make(map[string]any, len(vars))
	for k, v := range vars {
		out[k] = v
	}
	out["Keywords"] = strings.ReplaceAll(url.QueryEscape(kw), "+", "%20")
	return out
}

// expandRows handles a rows block with an attribute on a JSON answer: each row found by the selector holds a list under
// that name, and the items of the lists are the rows ("data.movies" with the attribute "torrents" gives one row per torrent
// of each movie). A field can still read the movie with "..title". A row without the list gives no rows.
func (r *Runner) expandRows(rows []node) []node {
	attr := r.Def.Search.Rows.Selector.Attribute
	if attr == "" {
		return rows
	}
	var out []node
	for _, row := range rows {
		if _, ok := row.(jsonNode); !ok {
			return rows // the attribute of an HTML row is not a list
		}
		out = append(out, row.find(attr)...)
	}
	return out
}
