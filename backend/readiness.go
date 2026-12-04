package main

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/felixgeelhaar/ghostline/backend/internal/domain"
)

type readinessReason struct {
	Subject   string `json:"subject"`
	Outcome   string `json:"outcome"`
	Message   string `json:"message"`
	SourceURL string `json:"sourceUrl,omitempty"`
	Action    string `json:"action,omitempty"`
}

type readinessFindings struct {
	High   int `json:"high"`
	Medium int `json:"medium"`
	Low    int `json:"low"`
}

// readinessSchemaVersion versions the readiness response. Agents read it through
// GET /api/readiness; a change that removes or redefines a field raises it.
const readinessSchemaVersion = 1

// readinessResponse is the verdict for one pull request's head. Every reason
// describes evidence about HeadSHA and nothing else.
type readinessResponse struct {
	SchemaVersion int    `json:"schemaVersion"`
	Repository    string `json:"repository"`
	Number        int    `json:"number"`
	// BaseRef is the branch the pull request targets, so a caller can check it
	// against the branch its own gate requires.
	BaseRef      string             `json:"baseRef"`
	HeadSHA      string             `json:"headSha"`
	HeadShortSHA string             `json:"headShortSha"`
	HeadURL      string             `json:"headUrl"`
	Verdict      string             `json:"verdict"`
	NextAction   string             `json:"nextAction"`
	Reasons      []readinessReason  `json:"reasons"`
	Findings     *readinessFindings `json:"findings,omitempty"`
}

type githubReadinessPR struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Merged bool   `json:"merged"`
	Draft  bool   `json:"draft"`
	Head   struct {
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref  string `json:"ref"`
		Repo struct {
			Name  string `json:"name"`
			Owner struct {
				Login string `json:"login"`
			} `json:"owner"`
		} `json:"repo"`
	} `json:"base"`
}

type githubBranchProtection struct {
	Protection *struct {
		RequiredStatusChecks *struct {
			Contexts []string `json:"contexts"`
			Checks   []struct {
				Context string `json:"context"`
				AppID   *int64 `json:"app_id"`
			} `json:"checks"`
		} `json:"required_status_checks"`
	} `json:"protection"`
}

type githubAllCheckRuns struct {
	TotalCount int `json:"total_count"`
	CheckRuns  []struct {
		ID         int64   `json:"id"`
		Name       string  `json:"name"`
		HeadSHA    string  `json:"head_sha"`
		Status     string  `json:"status"`
		Conclusion *string `json:"conclusion"`
		HTMLURL    string  `json:"html_url"`
		App        *struct {
			ID int64 `json:"id"`
		} `json:"app"`
	} `json:"check_runs"`
}

const maxReadinessCheckRunPages = 10

// loadReadiness answers the UI, which posts the imported pull request's URL.
func (a api) loadReadiness(c *gin.Context) {
	var body struct {
		URL string `json:"url"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.URL) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a GitHub pull request URL."})
		return
	}
	owner, repo, number, err := parsePRURL(body.URL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	a.respondReadiness(c, owner, repo, number, domain.ReadinessGate{})
}

// queryReadiness answers agents: GET /api/readiness?repo=OWNER/REPO&pr=N.
func (a api) queryReadiness(c *gin.Context) {
	// The session cookie is SameSite=Lax, so a link on another site would send it with
	// a GET. Browsers mark such a request cross-site; agents send no such header.
	if c.GetHeader("Sec-Fetch-Site") == "cross-site" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Ghostline does not answer readiness requests from other sites."})
		return
	}
	// A link can only start a navigation, which asks for HTML. Asking for JSON shows
	// a client that a link on another site did not start, also in a browser that
	// sends no Fetch Metadata.
	if !acceptsJSON(c.GetHeader("Accept")) {
		c.JSON(http.StatusNotAcceptable, gin.H{"error": "Ask for readiness with Accept: application/json."})
		return
	}
	query, err := parseReadinessQuery(c.Request.URL.RawQuery)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	a.respondReadiness(c, query.owner, query.repo, query.number, query.gate)
}

// acceptsJSON reports whether the Accept header names application/json itself with a
// quality above zero; a wildcard such as */* does not count.
func acceptsJSON(header string) bool {
	for _, item := range strings.Split(header, ",") {
		mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(item))
		if err != nil || mediaType != "application/json" {
			continue
		}
		quality, ok := params["q"]
		if !ok {
			return true
		}
		if q, err := strconv.ParseFloat(quality, 64); err == nil && q > 0 && q <= 1 {
			return true
		}
	}
	return false
}

var (
	githubOwnerName      = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	githubRepositoryName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
	positiveDecimal      = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
)

// maxReadinessGateChecks bounds the checks one readiness query may add.
const maxReadinessGateChecks = 20

var (
	gitBranchName = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,255}$`)
	checkName     = regexp.MustCompile(`^[^\x00-\x1f\x7f]{1,100}$`)
)

var errReadinessQuery = errors.New("Ask for one pull request as ?repo=OWNER/REPO&pr=NUMBER, optionally with one base=BRANCH and up to 20 check=NAME, with nothing else in the query.")

// readinessQuery is one agent's question: which pull request, and what its own merge
// gate adds to the repository's rules.
type readinessQuery struct {
	owner, repo string
	number      int
	gate        domain.ReadinessGate
}

// parseReadinessQuery accepts exactly one repo=OWNER/REPO and one pr=NUMBER, with
// GitHub's naming rules, plus at most one base=BRANCH and up to
// maxReadinessGateChecks check=NAME, and nothing else. A pair that does not decode
// rejects the query, rather than being dropped as url.URL.Query would.
func parseReadinessQuery(rawQuery string) (readinessQuery, error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil || len(query["repo"]) != 1 || len(query["pr"]) != 1 || len(query["base"]) > 1 || len(query["check"]) > maxReadinessGateChecks {
		return readinessQuery{}, errReadinessQuery
	}
	for key := range query {
		if key != "repo" && key != "pr" && key != "base" && key != "check" {
			return readinessQuery{}, errReadinessQuery
		}
	}
	owner, name, ok := strings.Cut(query.Get("repo"), "/")
	if !ok || !githubOwnerName.MatchString(owner) || !githubRepositoryName.MatchString(name) || name == "." || name == ".." {
		return readinessQuery{}, errors.New("repo must be OWNER/REPO, such as felixgeelhaar/ghostline.")
	}
	if !positiveDecimal.MatchString(query.Get("pr")) {
		return readinessQuery{}, errors.New("pr must be a positive pull request number.")
	}
	number, err := strconv.Atoi(query.Get("pr"))
	if err != nil {
		return readinessQuery{}, errors.New("pr must be a positive pull request number.")
	}
	result := readinessQuery{owner: owner, repo: name, number: number}
	if bases, ok := query["base"]; ok {
		if !gitBranchName.MatchString(bases[0]) || strings.Contains(bases[0], "..") {
			return readinessQuery{}, errors.New("base must be a branch name, such as main.")
		}
		result.gate.Base = bases[0]
	}
	for _, check := range query["check"] {
		if !checkName.MatchString(check) || strings.TrimSpace(check) != check {
			return readinessQuery{}, errors.New("check must name one status check, such as Go checks.")
		}
		result.gate.Checks = append(result.gate.Checks, check)
	}
	return result, nil
}

// respondReadiness evaluates the pull request's head against the repository's rules
// and the caller's gate, and writes the verdict or an error.
func (a api) respondReadiness(c *gin.Context, owner, repo string, number int, gate domain.ReadinessGate) {
	ctx := c.Request.Context()
	if err := ensurePublicBeforeDataReads(ctx, a.gh, owner, repo); err != nil {
		respondGitHubError(c, err)
		return
	}
	pr, identity, err := fetchReadinessPR(ctx, a.gh, owner, repo, number)
	if err != nil {
		respondGitHubError(c, err)
		return
	}
	if !identity.Equal(domain.RepositoryIdentity{Owner: owner, Name: repo}) {
		if err := ensurePublicBeforeDataReads(ctx, a.gh, identity.Owner, identity.Name); err != nil {
			respondGitHubError(c, err)
			return
		}
	}
	if !fullSHA.MatchString(pr.Head.SHA) {
		c.JSON(http.StatusBadGateway, gin.H{"error": "GitHub did not identify the pull request's head commit, so no readiness evidence can be tied to it."})
		return
	}
	// Only an open pull request's verdict depends on the default branch; a merged or
	// closed one is not applicable whatever the branch is.
	open := pr.State == "open"
	var defaultBranch string
	if open {
		var err error
		if defaultBranch, err = fetchDefaultBranch(ctx, a.gh, identity); err != nil {
			respondGitHubError(c, err)
			return
		}
	}

	evidence := gatherReadinessEvidence(ctx, a.gh, identity, pr, defaultBranch)
	evidence.Gate = gate

	// GitHub requests are separate snapshots. A verdict is only returned when the
	// head did not move while its evidence was being read.
	verified, verifiedIdentity, err := fetchReadinessPR(ctx, a.gh, identity.Owner, identity.Name, pr.Number)
	if err != nil {
		respondGitHubError(c, err)
		return
	}
	verifiedDefault := defaultBranch
	if open {
		if verifiedDefault, err = fetchDefaultBranch(ctx, a.gh, identity); err != nil {
			respondGitHubError(c, err)
			return
		}
	}
	if !sameReadinessSnapshot(pr, verified) || !verifiedIdentity.Equal(identity) || verifiedDefault != defaultBranch {
		c.JSON(http.StatusConflict, gin.H{"error": "This pull request changed while its readiness was being checked. Check it again."})
		return
	}

	result := domain.EvaluateReadiness(evidence)
	response := readinessResponse{SchemaVersion: readinessSchemaVersion, Repository: identity.FullName(), Number: pr.Number, BaseRef: pr.Base.Ref, HeadSHA: result.HeadSHA, Verdict: string(result.Verdict), NextAction: result.NextAction, Reasons: make([]readinessReason, 0, len(result.Reasons))}
	if fullSHA.MatchString(result.HeadSHA) {
		response.HeadShortSHA = result.HeadSHA[:7]
		response.HeadURL = fmt.Sprintf("https://github.com/%s/%s/commit/%s", url.PathEscape(identity.Owner), url.PathEscape(identity.Name), result.HeadSHA)
	}
	for _, reason := range result.Reasons {
		response.Reasons = append(response.Reasons, readinessReason{Subject: reason.Subject, Outcome: string(reason.Outcome), Message: reason.Message, SourceURL: safeURL(reason.SourceURL), Action: reason.Action})
	}
	if result.Findings != nil {
		response.Findings = &readinessFindings{High: result.Findings.High, Medium: result.Findings.Medium, Low: result.Findings.Low}
	}
	c.JSON(http.StatusOK, response)
}

// sameReadinessSnapshot reports whether every pull-request fact the verdict uses is
// unchanged: the head, whether it is open, merged or a draft, and the branch it targets.
func sameReadinessSnapshot(before, after githubReadinessPR) bool {
	return before.Head.SHA == after.Head.SHA && before.State == after.State && before.Merged == after.Merged && before.Draft == after.Draft && before.Base.Ref == after.Base.Ref
}

var errDefaultBranchUnknown = errors.New("GitHub did not report the repository's default branch")

func fetchDefaultBranch(ctx context.Context, gh *githubClient, repo domain.RepositoryIdentity) (string, error) {
	var repository struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := gh.get(ctx, fmt.Sprintf("/repos/%s/%s", url.PathEscape(repo.Owner), url.PathEscape(repo.Name)), &repository); err != nil {
		return "", err
	}
	if repository.DefaultBranch == "" {
		return "", errDefaultBranchUnknown
	}
	return repository.DefaultBranch, nil
}

func fetchReadinessPR(ctx context.Context, gh *githubClient, owner, repo string, number int) (githubReadinessPR, domain.RepositoryIdentity, error) {
	var pr githubReadinessPR
	if err := gh.get(ctx, fmt.Sprintf("/repos/%s/%s/pulls/%d", url.PathEscape(owner), url.PathEscape(repo), number), &pr); err != nil {
		return pr, domain.RepositoryIdentity{}, err
	}
	identity, err := domain.NewRepositoryIdentity(pr.Base.Repo.Owner.Login, pr.Base.Repo.Name)
	if err != nil {
		return pr, identity, errRepositoryVisibilityUnknown
	}
	return pr, identity, nil
}

// gatherReadinessEvidence reads every source for the head. A source that cannot be read
// becomes an explicit gap in the evidence, never a passing result.
func gatherReadinessEvidence(ctx context.Context, gh *githubClient, repo domain.RepositoryIdentity, pr githubReadinessPR, defaultBranch string) domain.ReadinessEvidence {
	head := pr.Head.SHA
	repoPath := fmt.Sprintf("/repos/%s/%s", url.PathEscape(repo.Owner), url.PathEscape(repo.Name))
	evidence := domain.ReadinessEvidence{HeadSHA: head, Open: pr.State == "open", Merged: pr.Merged, Draft: pr.Draft, BaseRef: pr.Base.Ref, DefaultBranch: defaultBranch}
	// A pull request that is not open has nothing left to merge, so no evidence
	// could change its verdict.
	if !fullSHA.MatchString(head) || !evidence.Open {
		return evidence
	}

	var comparison struct {
		BehindBy *int   `json:"behind_by"`
		HTMLURL  string `json:"html_url"`
	}
	if err := gh.get(ctx, fmt.Sprintf("%s/compare/%s...%s", repoPath, url.PathEscape(defaultBranch), head), &comparison); err != nil || comparison.BehindBy == nil {
		evidence.BehindBy = domain.BehindUnknown
	} else {
		evidence.BehindBy = *comparison.BehindBy
		evidence.CompareURL = comparison.HTMLURL
	}

	evidence.RequiredChecks, evidence.RequiredChecksKnown = fetchRequiredChecks(ctx, gh, repoPath, defaultBranch)
	runs, err := fetchAllCheckRunsForHead(ctx, gh, repoPath, head)
	if err == nil {
		evidence.CheckRuns = runs
		var statuses []check
		statuses, err = fetchCommitStatuses(ctx, gh, repoPath+"/commits/"+head, head)
		for _, status := range statuses {
			state := status.Conclusion
			if status.Status != "completed" {
				state = "pending"
			}
			evidence.Statuses = append(evidence.Statuses, domain.CommitStatusEvidence{Context: status.Name, State: state, UpdatedAt: status.UpdatedAt, URL: status.URL})
		}
	}
	if err != nil {
		evidence.CheckEvidenceUnavailableReason = checksUnavailableReason(err)
	}

	reviews := fetchQodoReviews(ctx, gh, repo, pr.Number)
	if reviews.Availability != reviewsAvailable {
		evidence.ReviewUnavailableReason = reviews.Reason
		return evidence
	}
	evidence.Review, evidence.SummaryNamesHead = domain.SelectQodoReviewEvidence(qodoReviewCandidates(reviews.Items), head)
	return evidence
}

func fetchRequiredChecks(ctx context.Context, gh *githubClient, repoPath, branch string) ([]domain.RequiredCheck, bool) {
	var branchData githubBranchProtection
	if err := gh.get(ctx, fmt.Sprintf("%s/branches/%s", repoPath, url.PathEscape(branch)), &branchData); err != nil {
		return nil, false
	}
	if branchData.Protection == nil || branchData.Protection.RequiredStatusChecks == nil {
		return nil, true
	}
	statusChecks := branchData.Protection.RequiredStatusChecks
	required := make([]domain.RequiredCheck, 0, len(statusChecks.Contexts))
	if len(statusChecks.Checks) > 0 {
		for _, item := range statusChecks.Checks {
			requirement := domain.RequiredCheck{Context: item.Context}
			if item.AppID != nil {
				requirement.AppID = *item.AppID
			}
			required = append(required, requirement)
		}
		return required, true
	}
	for _, name := range statusChecks.Contexts {
		required = append(required, domain.RequiredCheck{Context: name})
	}
	return required, true
}

// fetchAllCheckRunsForHead reads every run on the head, not only the latest per name,
// so an earlier failure on the same commit stays visible.
func fetchAllCheckRunsForHead(ctx context.Context, gh *githubClient, repoPath, head string) ([]domain.CheckRunEvidence, error) {
	runs := make([]domain.CheckRunEvidence, 0)
	for page := 1; page <= maxReadinessCheckRunPages; page++ {
		var batch githubAllCheckRuns
		if err := gh.get(ctx, fmt.Sprintf("%s/commits/%s/check-runs?filter=all&per_page=%d&page=%d", repoPath, head, checksPageSize, page), &batch); err != nil {
			return nil, err
		}
		for _, run := range batch.CheckRuns {
			if run.HeadSHA != head {
				return nil, errRevisionMismatch
			}
			if run.ID <= 0 {
				return nil, errCheckRunWithoutID
			}
			evidence := domain.CheckRunEvidence{ID: run.ID, Name: run.Name, Status: run.Status, URL: run.HTMLURL}
			if run.Conclusion != nil {
				evidence.Conclusion = *run.Conclusion
			}
			if run.App != nil {
				evidence.AppID = run.App.ID
			}
			runs = append(runs, evidence)
		}
		if len(batch.CheckRuns) < checksPageSize || len(runs) >= batch.TotalCount {
			return runs, nil
		}
	}
	return nil, errTooManyCheckRuns
}

var errTooManyCheckRuns = errors.New("the head has more check runs than Ghostline reads")

// qodoReviewCandidates hands the parsed Qodo comments to the domain readiness rules.
func qodoReviewCandidates(reviews []qodoReview) []domain.QodoReviewCandidate {
	candidates := make([]domain.QodoReviewCandidate, 0, len(reviews))
	for _, review := range reviews {
		counts := review.severityCounts
		candidates = append(candidates, domain.QodoReviewCandidate{CommentID: review.ID, Summary: review.Kind == "summary", CommitSHA: review.CommitSHA, URL: review.URL, UpdatedAt: review.updatedAt, High: counts.High, Medium: counts.Medium, Low: counts.Low, CountsReadable: counts.Readable, CountsFormat: review.countsFormat})
	}
	return candidates
}
