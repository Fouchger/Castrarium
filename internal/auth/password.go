package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	MinPasswordLen = 8
	MaxPasswordLen = 128 // bounds the work an attacker can force

	// OWASP's argon2id minimum profile. The parameters are written into every hash, so they
	// can be raised later and old hashes upgraded on the next sign-in (NeedsRehash).
	argonMemKiB  = 19 * 1024
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	argonSaltLen = 16
)

var ErrPasswordPolicy = fmt.Errorf("password must be %d to %d characters", MinPasswordLen, MaxPasswordLen)

// CheckPolicy enforces the password length rules.
func CheckPolicy(pw string) error {
	if n := len([]rune(pw)); n < MinPasswordLen || n > MaxPasswordLen {
		return ErrPasswordPolicy
	}
	return nil
}

// HashPassword returns an encoded argon2id hash: $argon2id$v=19$m=..,t=..,p=..$salt$key.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemKiB, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
		argonMemKiB, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

type params struct {
	mem, time uint32
	threads   uint8
	salt, key []byte
}

func parseHash(enc string) (params, error) {
	var p params
	parts := strings.Split(enc, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return p, errors.New("unsupported hash")
	}
	var v int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &v); err != nil || v != argon2.Version {
		return p, errors.New("unsupported argon2 version")
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.mem, &p.time, &p.threads); err != nil {
		return p, errors.New("bad parameters")
	}
	// Refuse absurd stored parameters so a tampered row cannot exhaust memory.
	if p.mem > 1<<20 || p.time > 16 || p.threads == 0 || p.threads > 16 {
		return p, errors.New("unreasonable parameters")
	}
	var err error
	if p.salt, err = base64.RawStdEncoding.DecodeString(parts[4]); err != nil {
		return p, err
	}
	if p.key, err = base64.RawStdEncoding.DecodeString(parts[5]); err != nil || len(p.key) == 0 {
		return p, errors.New("bad key")
	}
	return p, nil
}

// VerifyPassword compares pw with an encoded hash in constant time.
func VerifyPassword(pw, enc string) bool {
	p, err := parseHash(enc)
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(pw), p.salt, p.time, p.mem, p.threads, uint32(len(p.key)))
	return subtle.ConstantTimeCompare(got, p.key) == 1
}

// NeedsRehash reports whether enc was made with weaker parameters than the current ones.
func NeedsRehash(enc string) bool {
	p, err := parseHash(enc)
	if err != nil {
		return true
	}
	return p.mem < argonMemKiB || p.time < argonTime || p.threads != argonThreads
}

var dummyHash, _ = HashPassword("castrarium-dummy-password")

// SpendTime verifies against a dummy hash so that "unknown user" takes as long as "wrong password".
func SpendTime(pw string) { VerifyPassword(pw, dummyHash) }

// RandomToken returns n random bytes as URL-safe base64.
func RandomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken returns the hex sha256 of a high-entropy token (API keys, reset tokens, session ids).
func HashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

// TokenEqual compares two hex hashes in constant time.
func TokenEqual(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
