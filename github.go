package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

// PR is everything prtree needs to know about one pull request.
type PR struct {
	ID             string
	Number         int
	Title          string
	URL            string
	Draft          bool
	ReviewDecision string // APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED or ""
	Mergeable      string // MERGEABLE, CONFLICTING, UNKNOWN
	Base, Head     string
	CrossRepo      bool
	HeadOwner      string
	Updated        time.Time
	ReqReviewers   int
	Opinions       []string // latest opinionated review states
	CIFail         bool
	CIRunning      bool
	Behind         int // -1 when unknown
}

// ---------- GraphQL ----------

type client struct {
	gql *api.GraphQLClient
}

// newClient uses gh's own login for the given host.
func newClient(host string) (*client, error) {
	gql, err := api.NewGraphQLClient(api.ClientOptions{Host: host})
	if err != nil {
		return nil, err
	}
	return &client{gql: gql}, nil
}

// graphql runs a query. With partial set, GraphQL errors are ignored and
// whatever data came back is kept (say, one deleted branch in a batch).
func (c *client) graphql(query string, vars map[string]any, out any, partial ...bool) error {
	err := c.gql.Do(query, vars, out)
	var gqlErr *api.GraphQLError
	if err != nil && len(partial) > 0 && partial[0] && errors.As(err, &gqlErr) {
		return nil
	}
	return err
}

const prFields = `
  id number title url isDraft reviewDecision mergeable
  baseRefName headRefName isCrossRepository updatedAt
  headRepositoryOwner { login }
  reviewRequests { totalCount }
  latestOpinionatedReviews(first: 20) { nodes { state } }
  statusCheckRollup {
    state
    contexts {
      checkRunCountsByState { state count }
      statusContextCountsByState { state count }
    }
  }`

type countByState struct {
	State string `json:"state"`
	Count int    `json:"count"`
}

type prNode struct {
	ID                  string    `json:"id"`
	Number              int       `json:"number"`
	Title               string    `json:"title"`
	URL                 string    `json:"url"`
	IsDraft             bool      `json:"isDraft"`
	ReviewDecision      string    `json:"reviewDecision"`
	Mergeable           string    `json:"mergeable"`
	BaseRefName         string    `json:"baseRefName"`
	HeadRefName         string    `json:"headRefName"`
	IsCrossRepository   bool      `json:"isCrossRepository"`
	UpdatedAt           time.Time `json:"updatedAt"`
	HeadRepositoryOwner *struct {
		Login string `json:"login"`
	} `json:"headRepositoryOwner"`
	ReviewRequests struct {
		TotalCount int `json:"totalCount"`
	} `json:"reviewRequests"`
	LatestOpinionatedReviews struct {
		Nodes []struct {
			State string `json:"state"`
		} `json:"nodes"`
	} `json:"latestOpinionatedReviews"`
	StatusCheckRollup *struct {
		State    string `json:"state"`
		Contexts struct {
			CheckRunCountsByState      []countByState `json:"checkRunCountsByState"`
			StatusContextCountsByState []countByState `json:"statusContextCountsByState"`
		} `json:"contexts"`
	} `json:"statusCheckRollup"`
}

var (
	ciFailStates = map[string]bool{
		"FAILURE": true, "ERROR": true, "TIMED_OUT": true, "CANCELLED": true,
		"ACTION_REQUIRED": true, "STARTUP_FAILURE": true,
	}
	ciRunningStates = map[string]bool{
		"PENDING": true, "EXPECTED": true, "IN_PROGRESS": true, "QUEUED": true,
		"WAITING": true, "REQUESTED": true,
	}
)

func (n prNode) toPR() *PR {
	p := &PR{
		ID: n.ID, Number: n.Number, Title: n.Title, URL: n.URL, Draft: n.IsDraft,
		ReviewDecision: n.ReviewDecision, Mergeable: n.Mergeable,
		Base: n.BaseRefName, Head: n.HeadRefName, CrossRepo: n.IsCrossRepository,
		Updated: n.UpdatedAt, ReqReviewers: n.ReviewRequests.TotalCount, Behind: -1,
	}
	if n.HeadRepositoryOwner != nil {
		p.HeadOwner = n.HeadRepositoryOwner.Login
	}
	for _, r := range n.LatestOpinionatedReviews.Nodes {
		p.Opinions = append(p.Opinions, r.State)
	}
	if r := n.StatusCheckRollup; r != nil {
		// The rollup only says FAILURE once every check has finished, so
		// also look at the per-state counts to report a failure early.
		failed, running := ciFailStates[r.State], ciRunningStates[r.State]
		for _, c := range append(r.Contexts.CheckRunCountsByState, r.Contexts.StatusContextCountsByState...) {
			if c.Count > 0 && ciFailStates[c.State] {
				failed = true
			}
			if c.Count > 0 && ciRunningStates[c.State] {
				running = true
			}
		}
		p.CIFail, p.CIRunning = failed, running && !failed
	}
	return p
}

// fetchPRs returns the author's open PRs in owner/repo and the repo's default branch.
func (c *client) fetchPRs(owner, repo, author string) ([]*PR, string, error) {
	q := `query($q: String!, $owner: String!, $name: String!, $after: String) {
  repository(owner: $owner, name: $name) { defaultBranchRef { name } }
  search(query: $q, type: ISSUE, first: 50, after: $after) {
    pageInfo { hasNextPage endCursor }
    nodes { ... on PullRequest {` + prFields + ` } }
  }
}`
	search := fmt.Sprintf("repo:%s/%s is:pr is:open author:%s", owner, repo, author)
	var prs []*PR
	var defaultBranch string
	var after any
	for {
		var res struct {
			Repository *struct {
				DefaultBranchRef *struct {
					Name string `json:"name"`
				} `json:"defaultBranchRef"`
			} `json:"repository"`
			Search struct {
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
				Nodes []prNode `json:"nodes"`
			} `json:"search"`
		}
		err := c.graphql(q, map[string]any{"q": search, "owner": owner, "name": repo, "after": after}, &res)
		if err != nil {
			return nil, "", err
		}
		if res.Repository == nil {
			return nil, "", fmt.Errorf("repository %s/%s not found", owner, repo)
		}
		if res.Repository.DefaultBranchRef != nil {
			defaultBranch = res.Repository.DefaultBranchRef.Name
		}
		for _, n := range res.Search.Nodes {
			if n.Number != 0 {
				prs = append(prs, n.toPR())
			}
		}
		if !res.Search.PageInfo.HasNextPage {
			break
		}
		after = res.Search.PageInfo.EndCursor
	}
	return prs, defaultBranch, nil
}

// refreshMergeable re-asks GitHub for PRs whose mergeable state was UNKNOWN:
// GitHub computes it lazily, and the first request kicks that off.
func (c *client) refreshMergeable(prs []*PR) {
	var ids []string
	byID := map[string]*PR{}
	for _, p := range prs {
		if p.Mergeable == "UNKNOWN" {
			ids = append(ids, p.ID)
			byID[p.ID] = p
		}
	}
	if len(ids) == 0 {
		return
	}
	time.Sleep(2 * time.Second)
	var res struct {
		Nodes []*struct {
			ID        string `json:"id"`
			Mergeable string `json:"mergeable"`
		} `json:"nodes"`
	}
	q := `query($ids: [ID!]!) { nodes(ids: $ids) { ... on PullRequest { id mergeable } } }`
	if c.graphql(q, map[string]any{"ids": ids}, &res) != nil {
		return
	}
	for _, n := range res.Nodes {
		if n != nil && byID[n.ID] != nil {
			byID[n.ID].Mergeable = n.Mergeable
		}
	}
}

// fillBehind sets Behind (commits the head is missing from its base) for every PR,
// with one aliased query per 100 PRs.
func (c *client) fillBehind(owner, repo string, prs []*PR) {
	const chunk = 100
	var wg sync.WaitGroup
	for start := 0; start < len(prs); start += chunk {
		end := min(start+chunk, len(prs))
		wg.Add(1)
		go func(part []*PR) {
			defer wg.Done()
			var decl, body strings.Builder
			vars := map[string]any{"owner": owner, "name": repo}
			decl.WriteString("$owner: String!, $name: String!")
			for i, p := range part {
				head := "refs/heads/" + p.Head
				if p.CrossRepo && p.HeadOwner != "" {
					head = p.HeadOwner + ":" + p.Head
				}
				vars[fmt.Sprintf("b%d", i)] = "refs/heads/" + p.Base
				vars[fmt.Sprintf("h%d", i)] = head
				fmt.Fprintf(&decl, ", $b%d: String!, $h%d: String!", i, i)
				fmt.Fprintf(&body, "c%d: ref(qualifiedName: $b%d) { compare(headRef: $h%d) { behindBy } }\n", i, i, i)
			}
			q := "query(" + decl.String() + ") { repository(owner: $owner, name: $name) {\n" + body.String() + "} }"
			var res struct {
				Repository map[string]*struct {
					Compare *struct {
						BehindBy int `json:"behindBy"`
					} `json:"compare"`
				} `json:"repository"`
			}
			if c.graphql(q, vars, &res, true) != nil {
				return
			}
			for i, p := range part {
				if r := res.Repository[fmt.Sprintf("c%d", i)]; r != nil && r.Compare != nil {
					p.Behind = r.Compare.BehindBy
				}
			}
		}(prs[start:end])
	}
	wg.Wait()
}
