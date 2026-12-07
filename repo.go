package main

import (
	"os/exec"
	"strings"

	"github.com/cli/go-gh/v2/pkg/repository"
)

// currentRepo is the repo gh itself would use here: GH_REPO, then the
// default set with `gh repo set-default`, then the git remotes.
func currentRepo() (repository.Repository, error) {
	r, err := repository.Current()
	if err != nil {
		return r, errNotRepo
	}
	return r, nil
}

var errNotRepo = errorString("not in a GitHub repository")

type errorString string

func (e errorString) Error() string { return string(e) }

func currentBranch() string {
	out, err := exec.Command("git", "symbolic-ref", "--quiet", "--short", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
