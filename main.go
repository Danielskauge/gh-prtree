// gh prtree prints your open pull requests in the current repo as a stack tree,
// with a few colored words for whatever needs attention.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/cli/go-gh/v2/pkg/browser"
)

const usage = `usage:
  gh prtree             print your open PRs in this repo as a stack tree
  gh prtree open <n>    open PR #n in the browser
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "gh prtree:", err)
		os.Exit(1)
	}
}

// Undocumented, for testing against other people's PRs (GH_REPO picks the
// repo, as it does for gh itself):
//
//	PRTREE_AUTHOR=login  PRTREE_BRANCH=branch

func run(args []string) error {
	useRealGh()
	if len(args) > 0 {
		switch args[0] {
		case "open":
			if len(args) != 2 {
				return fmt.Errorf("usage: gh prtree open <number>")
			}
			return openPR(args[1])
		case "-h", "--help", "help":
			fmt.Print(usage)
			return nil
		default:
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
	}

	repo, err := currentRepo()
	if err != nil {
		return err
	}
	c, err := newClient(repo.Host)
	if err != nil {
		return err
	}
	author := os.Getenv("PRTREE_AUTHOR")
	if author == "" {
		author = "@me"
	}
	prs, defaultBranch, err := c.fetchPRs(repo.Owner, repo.Name, author)
	if err != nil {
		return err
	}

	w, tty := termWidth(os.Stdout.Fd())
	_, noColor := os.LookupEnv("NO_COLOR")
	o := renderOpts{Color: tty && !noColor && os.Getenv("TERM") != "dumb"}
	o.Links = o.Color && supportsLinks()
	if tty {
		o.Width = w
	}

	if len(prs) == 0 {
		fmt.Println(style(o, cDim, fmt.Sprintf("No open PRs by you in %s/%s.", repo.Owner, repo.Name)))
		return nil
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); c.refreshMergeable(prs) }()
	go func() { defer wg.Done(); c.fillBehind(repo.Owner, repo.Name, prs) }()
	wg.Wait()

	if o.Current = os.Getenv("PRTREE_BRANCH"); o.Current == "" && os.Getenv("GH_REPO") == "" {
		o.Current = currentBranch()
	}
	fmt.Print(render(buildTree(prs, defaultBranch), o))
	return nil
}

func openPR(arg string) error {
	n, err := strconv.Atoi(strings.TrimPrefix(arg, "#"))
	if err != nil || n <= 0 {
		return fmt.Errorf("not a PR number: %s", arg)
	}
	repo, err := currentRepo()
	if err != nil {
		return err
	}
	url := fmt.Sprintf("https://%s/%s/%s/pull/%d", repo.Host, repo.Owner, repo.Name, n)
	// Honors GH_BROWSER, gh's browser setting and BROWSER, like gh itself.
	return browser.New("", os.Stdout, os.Stderr).Browse(url)
}
