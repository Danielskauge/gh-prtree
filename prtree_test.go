package main

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func pr(n int, base, head string, hoursAgo int) *PR {
	return &PR{Number: n, Title: "PR " + head, Base: base, Head: head, URL: "u",
		Mergeable: "MERGEABLE", Behind: 0, Updated: t0.Add(-time.Duration(hoursAgo) * time.Hour)}
}

func plain(top []*Node, width int, cur string) string {
	return render(top, renderOpts{Width: width, Current: cur})
}

func TestBranchingStackAndOrder(t *testing.T) {
	prs := []*PR{
		pr(1, "main", "a", 10),
		pr(2, "a", "b", 9),
		pr(3, "a", "c", 1), // newer sibling sorts first
		pr(4, "c", "d", 5),
		pr(5, "main", "x", 3), // standalone, older than the stack's newest
		pr(6, "release/1", "r", 2),
	}
	got := plain(buildTree(prs, "main"), 0, "")
	want := `#1 PR a    ready
├ #3 PR c
│ └ #4 PR d
└ #2 PR b
on release/1
└ #6 PR r  ready
#5 PR x    ready
`
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCycleIsCut(t *testing.T) {
	prs := []*PR{pr(1, "b", "a", 5), pr(2, "a", "b", 1), pr(3, "z", "z", 2)}
	got := plain(buildTree(prs, "main"), 0, "")
	// #2 is newest in the cycle, so it becomes the root; #3 targets itself.
	want := "#2 PR b  ready\n└ #1 PR a\n#3 PR z  ready\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestStatusWords(t *testing.T) {
	cases := []struct {
		mod  func(*PR)
		want string
	}{
		{func(p *PR) {}, "ready"},
		{func(p *PR) { p.Draft = true; p.ReviewDecision = "REVIEW_REQUIRED" }, "draft"},
		{func(p *PR) { p.ReviewDecision = "REVIEW_REQUIRED" }, "no-reviewer"},
		{func(p *PR) { p.ReviewDecision = "REVIEW_REQUIRED"; p.ReqReviewers = 1 }, "review"},
		{func(p *PR) { p.ReviewDecision = "APPROVED"; p.ReqReviewers = 1 }, "ready"},
		{func(p *PR) { p.Opinions = []string{"APPROVED", "CHANGES_REQUESTED"} }, "changes"},
		{func(p *PR) { p.CIFail = true; p.Mergeable = "CONFLICTING"; p.Behind = 3 }, "conflict ci-fail rebase"},
		{func(p *PR) { p.CIRunning = true }, "ci-running"},
		{func(p *PR) { p.Mergeable = "UNKNOWN"; p.Behind = -1 }, "ready"},
	}
	for i, c := range cases {
		p := pr(1, "main", "a", 0)
		c.mod(p)
		var got []string
		for _, w := range statusWords(p, false) {
			got = append(got, w.text)
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("case %d: got %q want %q", i, s, c.want)
		}
	}
}

func TestWrapAndMarker(t *testing.T) {
	p := pr(12, "main", "feat", 0)
	p.Title = "A rather long title that will not fit in a narrow terminal"
	p.CIFail = true
	got := plain(buildTree([]*PR{p}, "main"), 40, "feat")
	want := "* #12 A rather long title that will not\n      fit in a narrow terminal  ci-fail\n"
	if got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
	for _, l := range strings.Split(strings.TrimSpace(got), "\n") {
		if width(l) > 40 {
			t.Errorf("line too wide: %q", l)
		}
	}
}

func TestLinksAndColorOnlyWhenAsked(t *testing.T) {
	top := buildTree([]*PR{pr(7, "main", "a", 0)}, "main")
	if s := plain(top, 0, ""); strings.Contains(s, "\x1b") {
		t.Fatalf("escape codes in plain output: %q", s)
	}
	s := render(top, renderOpts{Color: true, Links: true})
	if !strings.Contains(s, "\x1b]8;;u\x1b\\#7\x1b]8;;\x1b\\") {
		t.Fatalf("no OSC 8 link: %q", s)
	}
}
