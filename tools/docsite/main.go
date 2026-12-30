// Command docsite builds the GitHub wiki from docs/ and checks that the
// documentation is internally consistent.
//
// docs/wiki/*.md        -> User Manual pages, named after the file (Home, Installation, ...)
// docs/design/**/*.md   -> Developer pages, named Dev-<path>
// docs/README.md        -> Developer page "Documentation-Guide"
//
// Files whose name starts with "_" (templates) are not published.
// Every relative link and every #anchor must resolve, otherwise the run fails.
//
//	go run ./tools/docsite -check          check only
//	go run ./tools/docsite -out build/wiki write the wiki pages
package main

import (
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const repoBlob = "https://github.com/Fouchger/Castrarium/blob/dev/"

type page struct {
	src     string // repo-relative, slash separated
	name    string // wiki page name
	section string // "user" or "dev"
	title   string
	body    string
	anchors map[string]bool
}

var (
	linkRe    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	headingRe = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
)

func main() {
	check := flag.Bool("check", false, "check only, write nothing")
	out := flag.String("out", "build/wiki", "output directory for the generated wiki pages")
	root := flag.String("root", ".", "repository root")
	flag.Parse()

	pages, errs := load(*root)
	byPath := map[string]*page{}
	for _, p := range pages {
		byPath[p.src] = p
	}
	names := map[string]string{}
	for _, p := range pages {
		if other, dup := names[p.name]; dup {
			errs = append(errs, fmt.Sprintf("%s and %s both publish as %q", other, p.src, p.name))
		}
		names[p.name] = p.src
	}
	for _, p := range pages {
		p.body, errs = rewrite(p, byPath, *root, errs)
	}
	if len(errs) > 0 {
		sort.Strings(errs)
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "docsite:", e)
		}
		fmt.Fprintf(os.Stderr, "docsite: %d problem(s)\n", len(errs))
		os.Exit(1)
	}
	if *check {
		fmt.Printf("docsite: %d pages, all links and anchors resolve\n", len(pages))
		return
	}
	if err := write(*out, pages); err != nil {
		fmt.Fprintln(os.Stderr, "docsite:", err)
		os.Exit(1)
	}
	fmt.Printf("docsite: wrote %d pages to %s\n", len(pages), *out)
}

func load(root string) ([]*page, []string) {
	var pages []*page
	var errs []string
	add := func(src, name, section string) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(src)))
		if err != nil {
			errs = append(errs, err.Error())
			return
		}
		body := strings.ReplaceAll(string(b), "\r\n", "\n")
		p := &page{src: src, name: name, section: section, body: body, anchors: anchorsOf(body)}
		p.title = titleOf(body, name)
		pages = append(pages, p)
	}
	walk := func(dir string, fn func(rel string)) {
		_ = filepath.WalkDir(filepath.Join(root, dir), func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".md") || strings.HasPrefix(d.Name(), "_") {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			fn(filepath.ToSlash(rel))
			return nil
		})
	}
	walk("docs/wiki", func(rel string) {
		add(rel, strings.TrimSuffix(path.Base(rel), ".md"), "user")
	})
	walk("docs/design", func(rel string) {
		sub := strings.TrimSuffix(strings.TrimPrefix(rel, "docs/design/"), ".md")
		name := "Dev-" + strings.ReplaceAll(sub, "/", "-")
		if sub == "README" {
			name = "Developer-Home"
		}
		add(rel, name, "dev")
	})
	add("docs/README.md", "Documentation-Guide", "dev")
	return pages, errs
}

func titleOf(body, fallback string) string {
	for _, l := range strings.Split(body, "\n") {
		if m := headingRe.FindStringSubmatch(l); m != nil && len(m[1]) == 1 {
			return m[2]
		}
	}
	return fallback
}

// slug follows GitHub's heading anchor rule closely enough for our headings.
func slug(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.NewReplacer("`", "", "*", "", "_", "_").Replace(h)
	var b strings.Builder
	for _, r := range h {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r > 127:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func anchorsOf(body string) map[string]bool {
	out := map[string]bool{}
	seen := map[string]int{}
	inFence := false
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := headingRe.FindStringSubmatch(l); m != nil {
			s := slug(m[2])
			if n := seen[s]; n > 0 {
				out[fmt.Sprintf("%s-%d", s, n)] = true
			} else {
				out[s] = true
			}
			seen[s]++
		}
	}
	return out
}

// rewrite resolves every relative link in p, reports broken ones, and returns
// the body with links turned into wiki page links plus a "generated" banner.
func rewrite(p *page, byPath map[string]*page, root string, errs []string) (string, []string) {
	lines := strings.Split(p.body, "\n")
	inFence := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		parts := strings.Split(l, "`")
		for j := 0; j < len(parts); j += 2 { // even parts are outside inline code
			parts[j] = fixLinks(parts[j], p, byPath, root, &errs)
		}
		lines[i] = strings.Join(parts, "`")
	}
	banner := fmt.Sprintf("> Generated from [`%s`](%s%s) on the `dev` branch. Do not edit this wiki page: change the source file and merge to `dev`.\n\n", p.src, repoBlob, p.src)
	body := strings.Join(lines, "\n")
	// Keep the page title first, put the banner under it.
	if i := strings.Index(body, "\n"); strings.HasPrefix(body, "# ") && i > 0 {
		return body[:i+1] + "\n" + banner + strings.TrimLeft(body[i+1:], "\n"), errs
	}
	return banner + body, errs
}

func fixLinks(l string, p *page, byPath map[string]*page, root string, errsp *[]string) string {
	errs := *errsp
	defer func() { *errsp = errs }()
	return linkRe.ReplaceAllStringFunc(l, func(m string) string {
		target := linkRe.FindStringSubmatch(m)[1]
		if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
			return m
		}
		file, frag, _ := strings.Cut(target, "#")
		if file == "" { // same page
			if frag != "" && !p.anchors[frag] {
				errs = append(errs, fmt.Sprintf("%s: anchor #%s not found", p.src, frag))
			}
			return m
		}
		resolved := path.Clean(path.Join(path.Dir(p.src), file))
		if t, ok := byPath[resolved]; ok {
			if frag != "" && !t.anchors[frag] {
				errs = append(errs, fmt.Sprintf("%s: %s has no heading #%s", p.src, resolved, frag))
			}
			link := t.name
			if frag != "" {
				link += "#" + frag
			}
			return "](" + link + ")"
		}
		if st, err := os.Stat(filepath.Join(root, filepath.FromSlash(resolved))); err == nil && !strings.HasPrefix(resolved, "..") {
			if st.IsDir() {
				return "](" + repoBlob[:len(repoBlob)-len("blob/dev/")] + "tree/dev/" + resolved + ")"
			}
			return "](" + repoBlob + resolved + ")"
		}
		errs = append(errs, fmt.Sprintf("%s: broken link %q", p.src, target))
		return m
	})
}

func write(out string, pages []*page) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for _, p := range pages {
		if err := os.WriteFile(filepath.Join(out, p.name+".md"), []byte(p.body), 0o644); err != nil {
			return err
		}
	}
	var sb strings.Builder
	sb.WriteString("**[Home](Home)**\n\n### User Manual\n\n")
	for _, p := range pages {
		if p.section == "user" && p.name != "Home" {
			fmt.Fprintf(&sb, "- [%s](%s)\n", p.title, p.name)
		}
	}
	sb.WriteString("\n### Developer\n\n")
	for _, p := range pages {
		if p.section == "dev" {
			fmt.Fprintf(&sb, "- [%s](%s)\n", p.title, p.name)
		}
	}
	return os.WriteFile(filepath.Join(out, "_Sidebar.md"), []byte(sb.String()), 0o644)
}
