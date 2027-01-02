package indexers

import (
	"context"
	"crypto/sha1"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const maxTorrent = 8 << 20

// FetchTorrent downloads a .torrent file from an indexer. The error never repeats the address: it carries the API key.
func (c *Client) FetchTorrent(ctx context.Context, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, errors.New("the download address is not valid")
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/x-bittorrent, */*;q=0.5")
	resp, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("could not reach the indexer: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the indexer answered HTTP %d for the download", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxTorrent+1))
	if err != nil || len(b) > maxTorrent {
		return nil, errors.New("the torrent file could not be read or is too large")
	}
	if len(b) == 0 || b[0] != 'd' {
		return nil, errors.New("the indexer did not send a torrent file (it may need a login or a browser check)")
	}
	return b, nil
}

// TorrentInfoHash is the SHA-1 of the "info" dictionary of a .torrent file, as lower case hex.
func TorrentInfoHash(b []byte) (string, error) {
	if len(b) == 0 || b[0] != 'd' {
		return "", errors.New("not a torrent file")
	}
	pos := 1
	for pos < len(b) && b[pos] != 'e' {
		key, next, err := bencodeString(b, pos)
		if err != nil {
			return "", err
		}
		end, err := bencodeSkip(b, next)
		if err != nil {
			return "", err
		}
		if key == "info" {
			sum := sha1.Sum(b[next:end])
			return hex.EncodeToString(sum[:]), nil
		}
		pos = end
	}
	return "", errors.New("the torrent has no info section")
}

func bencodeString(b []byte, pos int) (string, int, error) {
	i := pos
	n := 0
	for i < len(b) && b[i] >= '0' && b[i] <= '9' {
		n = n*10 + int(b[i]-'0')
		if n > len(b) {
			return "", 0, errors.New("bad torrent")
		}
		i++
	}
	if i == pos || i >= len(b) || b[i] != ':' || i+1+n > len(b) {
		return "", 0, errors.New("bad torrent")
	}
	return string(b[i+1 : i+1+n]), i + 1 + n, nil
}

// bencodeSkip returns the position after the value that starts at pos.
func bencodeSkip(b []byte, pos int) (int, error) {
	if pos >= len(b) {
		return 0, errors.New("bad torrent")
	}
	switch c := b[pos]; {
	case c == 'i':
		i := pos + 1
		for i < len(b) && b[i] != 'e' {
			i++
		}
		if i >= len(b) {
			return 0, errors.New("bad torrent")
		}
		return i + 1, nil
	case c == 'l' || c == 'd':
		i := pos + 1
		for i < len(b) && b[i] != 'e' {
			var err error
			if c == 'd' {
				if _, i, err = bencodeString(b, i); err != nil {
					return 0, err
				}
			}
			if i, err = bencodeSkip(b, i); err != nil {
				return 0, err
			}
		}
		if i >= len(b) {
			return 0, errors.New("bad torrent")
		}
		return i + 1, nil
	case c >= '0' && c <= '9':
		_, next, err := bencodeString(b, pos)
		return next, err
	}
	return 0, errors.New("bad torrent")
}

// MagnetHash returns the info hash of a magnet link as lower case hex, or "" when it has none. A base32 hash is converted.
func MagnetHash(magnet string) string {
	u, err := url.Parse(magnet)
	if err != nil || !strings.EqualFold(u.Scheme, "magnet") {
		return ""
	}
	for _, xt := range u.Query()["xt"] {
		h, ok := strings.CutPrefix(strings.ToLower(xt), "urn:btih:")
		if !ok {
			continue
		}
		switch len(h) {
		case 40:
			if _, err := hex.DecodeString(h); err == nil {
				return h
			}
		case 32:
			if raw, err := base32.StdEncoding.DecodeString(strings.ToUpper(h)); err == nil {
				return hex.EncodeToString(raw)
			}
		}
	}
	return ""
}
