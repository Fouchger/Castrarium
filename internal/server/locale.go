package server

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"castrarium/internal/auth"
)

// The language and regions TMDB is asked for. Each comes from the signed-in user's saved settings, then the
// global (main) settings, then a default: language "en", discover and streaming region "US".

type prefs struct {
	Locale           string // TMDB's language parameter, e.g. "en" or "pt-BR"
	DiscoverRegion   string // TMDB's region parameter
	StreamingRegion  string // where watch providers are looked up
	OriginalLanguage string // the default "original language" filter of the discover lists; "" for none
}

const (
	defaultLocale = "en"
	defaultRegion = "US"
)

func firstSet(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// prefs resolves the settings for the caller in ctx (the global ones when nobody is signed in).
func (d *discoverAPI) prefs(ctx context.Context) prefs {
	var userLoc, userDisc, userStream, userOrig string
	if who := callerOf(ctx); who != nil && d.db != nil {
		_ = d.db.QueryRow(ctx, `SELECT locale, discover_region, streaming_region, original_language FROM user_settings WHERE user_id=$1`,
			who.User.ID).Scan(&userLoc, &userDisc, &userStream, &userOrig)
	}
	var glLoc, glDisc, glStream, glOrig string
	if d.settings != nil {
		if m, err := d.settings.Main(ctx); err == nil {
			glLoc, glDisc, glStream, glOrig = m.Locale, m.DiscoverRegion, m.StreamingRegion, m.OriginalLanguage
		}
	}
	valid := func(v string, ok func(string) bool) string {
		if ok(v) {
			return v
		}
		return ""
	}
	loc := func(v string) bool { return reLocale.MatchString(v) }
	reg := func(v string) bool { return reRegion.MatchString(v) }
	lang := func(v string) bool { return reLanguage.MatchString(v) }
	p := prefs{
		Locale:           firstSet(valid(userLoc, loc), valid(glLoc, loc), defaultLocale),
		DiscoverRegion:   firstSet(valid(userDisc, reg), valid(glDisc, reg), defaultRegion),
		StreamingRegion:  firstSet(valid(userStream, reg), valid(glStream, reg), defaultRegion),
		OriginalLanguage: firstSet(valid(userOrig, lang), valid(glOrig, lang)),
	}
	if p.OriginalLanguage == "all" {
		p.OriginalLanguage = ""
	}
	return p
}

// withLanguage returns q with TMDB's language set to the caller's locale.
func (p prefs) withLanguage(q url.Values) url.Values {
	q.Set("language", p.Locale)
	return q
}

// videoLanguages is TMDB's include_video_language: the locale's language and English.
func (p prefs) videoLanguages() string {
	base, _, _ := strings.Cut(p.Locale, "-")
	if base == "en" {
		return "en"
	}
	return base + ",en"
}

// discoverQuery is the TMDB discover query for a list: Seerr's parameters plus the caller's language and region.
// An explicit original-language filter in q wins over the saved one; withDefaultLang is false for the
// "language" pages, whose filter is the page itself.
func (d *discoverAPI) discoverQuery(ctx context.Context, kind string, q url.Values, withDefaultLang bool) url.Values {
	p := d.prefs(ctx)
	q = cloneValues(q)
	if q.Get("watchRegion") == "" && q.Get("watchProviders") != "" {
		q.Set("watchRegion", p.StreamingRegion)
	}
	o := discoverParams(kind, q)
	o.Set("language", p.Locale)
	if kind == "movie" {
		o.Set("region", p.DiscoverRegion)
	}
	if withDefaultLang && !o.Has("with_original_language") && p.OriginalLanguage != "" {
		o.Set("with_original_language", p.OriginalLanguage)
	}
	return o
}

// needWith is need with the message a refused caller reads.
func needWith(msg string, h http.HandlerFunc, perms ...auth.Permission) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := identityOf(r)
		if id == nil {
			writeErr(w, http.StatusUnauthorized, "not signed in")
			return
		}
		if !auth.HasAny(id.User.Permissions, perms...) {
			writeErr(w, http.StatusForbidden, msg)
			return
		}
		h(w, r)
	})
}

// validNumericID checks a path id that is passed on to TMDB: a positive number that fits an int32.
func validNumericID(s string) bool {
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && n > 0 && n <= math.MaxInt32 && strconv.FormatInt(n, 10) == s
}
