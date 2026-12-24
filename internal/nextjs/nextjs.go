// Package nextjs manages the Next.js frontend as a child process, so the
// whole app (API + frontend) ships and runs as a single Docker image.
package nextjs

import (
	"os"
	"os/exec"

	"github.com/Fouchger/Castrarium/internal/applog"
)

// Start launches the Next.js standalone server (node server.js, produced by
// `next build` with output: 'standalone') on the given port, inheriting
// this process's environment plus PORT. It returns the running command so
// the caller can wait on or stop it; a nil, nil result means no subprocess
// was started because standaloneDir doesn't exist (e.g. local `next dev`
// is being used instead, via NEXT_DEV_URL).
func Start(standaloneDir, port string) (*exec.Cmd, error) {
	if _, err := os.Stat(standaloneDir + "/server.js"); err != nil {
		return nil, nil
	}

	cmd := exec.Command("node", "server.js")
	cmd.Dir = standaloneDir
	cmd.Env = append(os.Environ(), "PORT="+port, "HOSTNAME=127.0.0.1")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return nil, err
	}
	applog.Infof("Next.js", "frontend started (pid %d) on 127.0.0.1:%s", cmd.Process.Pid, port)
	return cmd, nil
}
