package blocklist

import (
	"errors"
	"slices"
	"testing"

	"github.com/Fouchger/Castrarium/internal/tmdb"
)

func TestCheckTags(t *testing.T) {
	got, err := checkTags("1, x,2,3,", func(id int) error {
		if id == 2 {
			return tmdb.ErrKeywordNotFound
		}
		return nil
	})
	if err != nil || !slices.Equal(got, []string{"1", "3"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := checkTags("1", func(int) error { return errors.New("timeout") }); err == nil {
		t.Fatal("an outage must be reported, not treated as an unknown tag")
	}
}
