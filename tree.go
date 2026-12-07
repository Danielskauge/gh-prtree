package main

import (
	"sort"
	"time"
)

// Node is one line of the tree: a PR, or (PR == nil) a header for a base
// branch that is neither the default branch nor any PR's head.
type Node struct {
	PR       *PR
	Header   string
	Parent   *Node
	Children []*Node
	latest   time.Time // most recent update in this subtree
}

// buildTree arranges PRs into stacks. A PR is a child of the PR whose head
// branch is its base branch. Returns the top-level nodes, most recently
// active first.
func buildTree(prs []*PR, defaultBranch string) []*Node {
	nodes := make([]*Node, len(prs))
	byHead := map[string]*Node{}
	for i, p := range prs {
		nodes[i] = &Node{PR: p}
		// Only same-repo heads can be another PR's base. If two open PRs
		// share a head branch, the most recently updated one is the parent.
		if !p.CrossRepo {
			if old := byHead[p.Head]; old == nil || p.Updated.After(old.PR.Updated) {
				byHead[p.Head] = nodes[i]
			}
		}
	}
	for _, n := range nodes {
		if par := byHead[n.PR.Base]; par != nil && par != n {
			n.Parent = par
		}
	}

	// Cycles (A based on B, B based on A) have no root. Cut each one at its
	// most recently updated PR, which then becomes a top-level PR.
	cutNodes := map[*Node]bool{}
	for _, n := range nodes {
		seen := map[*Node]bool{}
		var path []*Node
		cur := n
		for cur != nil && !seen[cur] {
			seen[cur] = true
			path = append(path, cur)
			cur = cur.Parent
		}
		if cur == nil {
			continue
		}
		// cur is on a cycle; find its members and cut at the newest.
		cut := cur
		for m := cur.Parent; m != cur; m = m.Parent {
			if m.PR.Updated.After(cut.PR.Updated) {
				cut = m
			}
		}
		cut.Parent = nil
		cutNodes[cut] = true
	}

	var top []*Node
	headers := map[string]*Node{}
	for _, n := range nodes {
		switch {
		case n.Parent != nil:
			n.Parent.Children = append(n.Parent.Children, n)
		case n.PR.Base == defaultBranch || byHead[n.PR.Base] == n || cutNodes[n]:
			top = append(top, n)
		default:
			h := headers[n.PR.Base]
			if h == nil {
				h = &Node{Header: n.PR.Base}
				headers[n.PR.Base] = h
				top = append(top, h)
			}
			n.Parent = h
			h.Children = append(h.Children, n)
		}
	}
	for _, n := range top {
		computeLatest(n)
	}
	sortNodes(top)
	return top
}

func computeLatest(n *Node) time.Time {
	if n.PR != nil {
		n.latest = n.PR.Updated
	}
	for _, c := range n.Children {
		if t := computeLatest(c); t.After(n.latest) {
			n.latest = t
		}
	}
	return n.latest
}

func sortNodes(ns []*Node) {
	sort.SliceStable(ns, func(i, j int) bool {
		if !ns[i].latest.Equal(ns[j].latest) {
			return ns[i].latest.After(ns[j].latest)
		}
		return number(ns[i]) > number(ns[j])
	})
	for _, n := range ns {
		sortNodes(n.Children)
	}
}

func number(n *Node) int {
	if n.PR == nil {
		return 0
	}
	return n.PR.Number
}

// statusWords lists a PR's problems. A PR with none gets "ready", but only
// when it could be merged now: a PR stacked on another open PR shows no
// word at all until its parent merges, since its parent's line already
// says what blocks it.
type word struct {
	text  string
	color string
}

const (
	cRed    = "31"
	cYellow = "33"
	cGreen  = "32"
	cDim    = "2"
)

func statusWords(p *PR, stacked bool) []word {
	var w []word
	if p.Draft {
		w = append(w, word{"draft", cDim})
	}
	if p.Mergeable == "CONFLICTING" {
		w = append(w, word{"conflict", cRed})
	}

	approved, changes := p.ReviewDecision == "APPROVED", p.ReviewDecision == "CHANGES_REQUESTED"
	if p.ReviewDecision == "" { // no review rule: fall back to what reviewers said
		for _, s := range p.Opinions {
			changes = changes || s == "CHANGES_REQUESTED"
			approved = approved || s == "APPROVED"
		}
		approved = approved && !changes
	}
	if changes {
		w = append(w, word{"changes", cRed})
	}
	if p.CIFail {
		w = append(w, word{"ci-fail", cRed})
	}
	if !p.Draft && !changes && !approved {
		switch {
		case p.ReqReviewers > 0:
			w = append(w, word{"review", cYellow})
		case p.ReviewDecision == "REVIEW_REQUIRED":
			w = append(w, word{"no-reviewer", cRed})
		}
	}
	if p.Behind > 0 {
		w = append(w, word{"rebase", cYellow})
	}
	if p.CIRunning {
		w = append(w, word{"ci-running", cYellow})
	}
	if len(w) == 0 && !stacked {
		w = append(w, word{"ready", cGreen})
	}
	return w
}
