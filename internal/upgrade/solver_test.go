package upgrade

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// composeWithSolver is what a release from v0.0.4 on looks like: Locksmith is a service of the stack.
const composeWithSolver = composeNew + "  solver:\n    image: ghcr.io/fouchger/castrarium-solver:${CASTRARIUM_VERSION:-0.0.4}\n"

func withSolver(fetch Fetch) Fetch {
	return func(ctx context.Context, u string) ([]byte, error) {
		if strings.HasSuffix(u, "docker-compose.yml") {
			return []byte(composeWithSolver), nil
		}
		return fetch(ctx, u)
	}
}

func TestHasService(t *testing.T) {
	if !HasService(composeWithSolver, "solver") || HasService(composeNew, "solver") || !HasService(strings.ReplaceAll(composeWithSolver, "\n", "\r\n"), "solver") {
		t.Fatal("HasService")
	}
	// an image name or a comment that mentions the solver is not the service
	if HasService("services:\n  castrarium:\n    image: ghcr.io/x/castrarium-solver:1\n    # solver:\n", "solver") {
		t.Fatal("matched a mention")
	}
}

// An upgrade from a release without Locksmith (v0.0.3) pulls and starts it, and the app is still recreated alone.
func TestUpgradeAddsTheSolver(t *testing.T) {
	e, f, fetch := setup(t)
	f.fail = map[string]string{"image inspect ghcr.io/fouchger/castrarium-solver": "no such image"}
	st := Execute(context.Background(), e, f, withSolver(fetch))
	if st.State != "done" {
		t.Fatalf("%+v", st)
	}
	calls := strings.Join(f.calls, "\n")
	for _, want := range []string{"manifest inspect ghcr.io/fouchger/castrarium-solver:0.0.4", " pull castrarium solver", " up -d --no-deps solver", " up -d --no-deps castrarium"} {
		if !strings.Contains(calls, want) {
			t.Fatalf("missing %q in:\n%s", want, calls)
		}
	}
	if !strings.Contains(strings.Join(st.Steps, "\n"), "about 3.5 GB") {
		t.Fatal("the size of the solver image is not said")
	}
}

func TestUpgradeRefusesWhenTheSolverImageIsNotPublished(t *testing.T) {
	e, f, fetch := setup(t)
	f.fail = map[string]string{"manifest inspect ghcr.io/fouchger/castrarium-solver": "no such manifest", "image inspect ghcr.io/fouchger/castrarium-solver": "no such image"}
	st := Execute(context.Background(), e, f, withSolver(fetch))
	if st.State != "refused" || !strings.Contains(st.Message, "castrarium-solver:0.0.4 is not published") {
		t.Fatalf("%+v", st)
	}
	for _, c := range f.calls {
		if strings.Contains(c, " up -d") || strings.Contains(c, "docker run") {
			t.Fatalf("changed something: %s", c)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(e.Workspace, "docker-compose.yml")); string(b) != composeOld {
		t.Fatal("compose file changed")
	}
}

// Locksmith that will not start must not undo an upgrade: the app works without it.
func TestUpgradeSurvivesASolverThatWillNotStart(t *testing.T) {
	e, f, fetch := setup(t)
	f.fail = map[string]string{" up -d --no-deps solver": "no space left on device"}
	st := Execute(context.Background(), e, f, withSolver(fetch))
	if st.State != "done" {
		t.Fatalf("%+v", st)
	}
	if !strings.Contains(strings.Join(st.Steps, "\n"), "Castrarium works without it") {
		t.Fatal("the solver failure is not reported")
	}
}

// Going back to a compose file that has no solver service must not name it, and one that has it brings it back too.
func TestRollbackNamesTheSolverOnlyWhenTheOldFileHasIt(t *testing.T) {
	for _, old := range []string{composeOld, composeOld + "  solver:\n    image: ghcr.io/fouchger/castrarium-solver:${CASTRARIUM_VERSION:-0.0.3}\n"} {
		e, f, fetch := setup(t)
		os.WriteFile(filepath.Join(e.Workspace, "docker-compose.yml"), []byte(old), 0o644)
		f.health = []string{"unhealthy|running", "healthy|running"}
		st := Execute(context.Background(), e, f, withSolver(fetch))
		if st.State != "rolledback" {
			t.Fatalf("%+v", st)
		}
		last := ""
		for _, c := range f.calls {
			if strings.Contains(c, " up -d --no-deps castrarium") {
				last = c
			}
		}
		if hasSolver := strings.HasSuffix(last, " solver"); hasSolver != HasService(old, "solver") {
			t.Fatalf("rollback call %q for old compose with solver=%v", last, HasService(old, "solver"))
		}
	}
}
