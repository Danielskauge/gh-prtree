package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
)

var ghVersionRe = regexp.MustCompile(`^gh version \d`)

// useRealGh points go-gh at the real GitHub CLI, which it asks for the
// token when that is kept in the system keychain. Other tools named gh
// (conda and pip install some) can come first on PATH, so each candidate
// must answer --version with "gh version <digit>".
func useRealGh() {
	if os.Getenv("GH_PATH") != "" {
		return
	}
	var cands []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir != "" {
			cands = append(cands, filepath.Join(dir, "gh"))
		}
	}
	cands = append(cands, "/opt/homebrew/bin/gh", "/usr/local/bin/gh", "/usr/bin/gh",
		"/home/linuxbrew/.linuxbrew/bin/gh", "/snap/bin/gh")
	for _, c := range cands {
		if st, err := os.Stat(c); err != nil || st.IsDir() || st.Mode()&0o111 == 0 {
			continue
		}
		if out, err := exec.Command(c, "--version").Output(); err == nil && ghVersionRe.Match(out) {
			os.Setenv("GH_PATH", c)
			return
		}
	}
}
