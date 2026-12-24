//go:build manual

// Run manually against a real Cloudflare-protected target, with the
// cfsolver-py sidecar already up (docker compose up -d cfsolver), e.g.:
//
//	go test -tags manual -run TestManualSolve -v ./internal/cfsolver/...
//
// Outside the compose network (e.g. the sidecar published on localhost
// instead), set CFSOLVER_URL to point at it directly.
//
// nowsecure.nl is the standard Cloudflare-challenge test target used by
// FlareSolverr/Byparr's own docs. Excluded from normal `go test ./...` and
// `go vet ./...` runs via the build tag -- it needs the sidecar and
// network access neither CI nor a plain build has.
package cfsolver

import (
	"context"
	"strings"
	"testing"
)

func TestManualSolve(t *testing.T) {
	result, err := Solve(context.Background(), "https://nowsecure.nl")
	if err != nil {
		t.Fatalf("Solve: %v", err)
	}
	if strings.Contains(result.HTML, "Just a moment") {
		t.Fatalf("challenge not cleared; HTML still shows the interstitial")
	}
	found := false
	for _, c := range result.Cookies {
		if c.Name == "cf_clearance" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no cf_clearance cookie in result (got %d cookies)", len(result.Cookies))
	}
	t.Logf("solved: %d cookies, %d bytes HTML, UA=%s", len(result.Cookies), len(result.HTML), result.UserAgent)
}
