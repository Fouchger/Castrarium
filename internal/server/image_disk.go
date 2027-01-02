package server

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// imageDisk is the on-disk cache of proxied images, switched on by Settings > General > Enable Image Caching (Seerr's
// cacheImages). Images are kept for imageTTL; when the folder grows past max bytes the oldest files are removed until it
// is at 90 % of max. Files are named by a hash of the key, so a name from the web can never reach another path.
type imageDisk struct {
	dir string
	max int64
	on  atomic.Bool

	mu    sync.Mutex
	total int64
	ready bool
}

func newImageDisk(dir string, max int64) *imageDisk { return &imageDisk{dir: dir, max: max} }

func (d *imageDisk) enabled() bool { return d != nil && d.dir != "" && d.on.Load() }

func (d *imageDisk) path(key string) string {
	h := sha256.Sum256([]byte(key))
	return filepath.Join(d.dir, hex.EncodeToString(h[:]))
}

// get returns the stored bytes of a key that is not older than imageTTL.
func (d *imageDisk) get(key string) ([]byte, bool) {
	p := d.path(key)
	st, err := os.Stat(p)
	if err != nil || time.Since(st.ModTime()) > imageTTL {
		return nil, false
	}
	b, err := os.ReadFile(p)
	return b, err == nil && len(b) > 0
}

func (d *imageDisk) scan() (total int64) {
	es, _ := os.ReadDir(d.dir)
	for _, e := range es {
		if i, err := e.Info(); err == nil && !e.IsDir() {
			total += i.Size()
		}
	}
	return total
}

// put stores an image and trims the folder when it is over the limit.
func (d *imageDisk) put(key string, val []byte) {
	if err := os.MkdirAll(d.dir, 0o755); err != nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.ready {
		d.total, d.ready = d.scan(), true
	}
	p := d.path(key)
	tmp, err := os.CreateTemp(d.dir, ".part-*")
	if err != nil {
		return
	}
	_, werr := tmp.Write(val)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), p) != nil {
		_ = os.Remove(tmp.Name())
		return
	}
	d.total += int64(len(val))
	if d.total > d.max {
		d.trim()
	}
}

// trim removes the oldest files until the folder is at 90 % of the limit. Called with mu held.
func (d *imageDisk) trim() {
	type f struct {
		p    string
		size int64
		at   time.Time
	}
	var fs []f
	es, _ := os.ReadDir(d.dir)
	var total int64
	for _, e := range es {
		i, err := e.Info()
		if err != nil || e.IsDir() {
			continue
		}
		fs = append(fs, f{filepath.Join(d.dir, e.Name()), i.Size(), i.ModTime()})
		total += i.Size()
	}
	sort.Slice(fs, func(a, b int) bool { return fs[a].at.Before(fs[b].at) })
	goal := d.max / 10 * 9
	for _, x := range fs {
		if total <= goal {
			break
		}
		if os.Remove(x.p) == nil {
			total -= x.size
		}
	}
	d.total = total
}

// clear removes every stored image (the switch was turned off).
func (d *imageDisk) clear() {
	d.mu.Lock()
	defer d.mu.Unlock()
	es, _ := os.ReadDir(d.dir)
	for _, e := range es {
		if !e.IsDir() {
			_ = os.Remove(filepath.Join(d.dir, e.Name()))
		}
	}
	d.total, d.ready = 0, true
}
