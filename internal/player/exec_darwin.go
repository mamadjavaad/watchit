//go:build darwin

package player

import (
	"os"
	"os/exec"
)

func hideCmdWindow(cmd *exec.Cmd) {
	if os.Getenv("SSL_CERT_FILE") != "" {
		return
	}
	for _, caPath := range []string{
		"/etc/ssl/cert.pem",
		"/opt/homebrew/etc/ca-certificates/cert.pem",
		"/usr/local/etc/ca-certificates/cert.pem",
	} {
		if st, err := os.Stat(caPath); err == nil && !st.IsDir() {
			env := cmd.Env
			if len(env) == 0 {
				env = os.Environ()
			}
			cmd.Env = append(env, "SSL_CERT_FILE="+caPath)
			return
		}
	}
}
