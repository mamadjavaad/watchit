//go:build darwin

package player

import (
	"os"
	"os/exec"
	"strings"
)

func findMacCABundle() string {
	if env := os.Getenv("SSL_CERT_FILE"); env != "" {
		return env
	}
	for _, caPath := range []string{
		"/etc/ssl/cert.pem",
		"/opt/homebrew/etc/ca-certificates/cert.pem",
		"/usr/local/etc/ca-certificates/cert.pem",
	} {
		if st, err := os.Stat(caPath); err == nil && !st.IsDir() {
			return caPath
		}
	}
	return ""
}

func hideCmdWindow(cmd *exec.Cmd) {
	if os.Getenv("SSL_CERT_FILE") != "" {
		return
	}
	if ca := findMacCABundle(); ca != "" {
		env := cmd.Env
		if len(env) == 0 {
			env = os.Environ()
		}
		cmd.Env = append(env, "SSL_CERT_FILE="+ca)
	}
}

func httpTLSArgs(mediaURL string) []string {
	if !strings.HasPrefix(mediaURL, "https://") {
		return nil
	}
	if ca := findMacCABundle(); ca != "" {
		return []string{"-ca_file", ca}
	}
	return nil
}
