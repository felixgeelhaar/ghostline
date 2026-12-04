package main

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/felixgeelhaar/ghostline/backend/internal/domain"
)

const (
	reviewsAvailable    = "available"
	reviewsUnavailable  = "unavailable"
	maxQodoCommentPages = 5
)

type qodoReviewSet struct {
	Availability             string       `json:"availability"`
	Reason                   string       `json:"reason,omitempty"`
	UnrecognizedCommentCount int          `json:"unrecognizedCommentCount"`
	Items                    []qodoReview `json:"items"`
}

type qodoReview struct {
	ID                   int64         `json:"id"`
	Provider             string        `json:"provider"`
	SourceType           string        `json:"sourceType"`
	SourceAuthor         string        `json:"sourceAuthor"`
	Kind                 string        `json:"kind"`
	Summary              string        `json:"summary,omitempty"`
	Findings             []qodoFinding `json:"findings"`
	UnparsedFindingCount int           `json:"unparsedFindingCount"`
	CommitSHA            string        `json:"commitSha,omitempty"`
	CommitURL            string        `json:"commitUrl,omitempty"`
	CreatedAt            time.Time     `json:"createdAt"`
	URL                  string        `json:"url"`

	// updatedAt is when GitHub last changed the comment; Qodo edits its review in place.
	updatedAt time.Time
	// severityCounts are attributed by the domain rules from the review's stated counts.
	severityCounts domain.QodoSeverityCounts
	countsFormat   string
}

type qodoFinding struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Categories  []string `json:"categories"`
	Lifecycle   string   `json:"lifecycle,omitempty"`
	Severity    string   `json:"severity,omitempty"`
	ActionLevel string   `json:"actionLevel,omitempty"`
	Description string   `json:"description,omitempty"`
	SourceURL   string   `json:"sourceUrl"`
}

type githubUser struct {
	Login string `json:"login"`
}

type githubIssueComment struct {
	ID        int64      `json:"id"`
	User      githubUser `json:"user"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	HTMLURL   string     `json:"html_url"`
	Body      string     `json:"body"`
}

var (
	qodoCommitMarker       = regexp.MustCompile(`(?i)<!--\s*(https://github\.com/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)/commit/([0-9a-f]{40}))\s*-->`)
	qodoFindingOrdinal     = regexp.MustCompile(`^\s*\d+\.\s*`)
	qodoFindingHeadingText = regexp.MustCompile(`^\s*\d+\.`)
	qodoFindingGroupCount  = regexp.MustCompile(`(?i)^view\s+.+\(\s*(\d+)\s*\)$`)
	qodoSeverityGroup      = regexp.MustCompile(`(?i)^view\s+(.+?)\s*\(\s*(\d+)\s*\)$`)
	qodoFindingTally       = regexp.MustCompile(`(?i)(bugs|rule violations|requirement gaps)\s*\(\s*(\d+)\s*\)`)
)

// parseQodoReviews extracts Qodo reviews from issue comments. A review's commit
// marker is kept only when it names the imported repository; a marker for any
// other repository is dropped, so the review shows no reviewed revision rather
// than another repository's commit.
func parseQodoReviews(comments []githubIssueComment, repo domain.RepositoryIdentity) ([]qodoReview, int) {
	reviews := make([]qodoReview, 0)
	unrecognized := 0
	for _, comment := range comments {
		if !isQodoReviewer(comment.User.Login) {
			continue
		}

		doc, err := html.Parse(strings.NewReader(comment.Body))
		if err != nil {
			unrecognized++
			continue
		}
		heading := findNode(doc, func(node *html.Node) bool {
			return node.Type == html.ElementNode && node.Data == "h3"
		})
		if heading == nil {
			unrecognized++
			continue
		}
		headingText := cleanQodoText(nodeText(heading))
		review := qodoReview{
			ID: comment.ID, Provider: "Qodo", SourceType: "github_issue_comment", SourceAuthor: comment.User.Login,
			CreatedAt: comment.CreatedAt, URL: comment.HTMLURL, Findings: []qodoFinding{},
			updatedAt: comment.UpdatedAt,
		}
		if review.updatedAt.IsZero() {
			review.updatedAt = comment.CreatedAt
		}
		switch headingText {
		case "PR Summary by Qodo":
			review.Kind = "summary"
			review.Summary = qodoSummaryText(heading)
		case "Code Review by Qodo":
			groups, badges := qodoBadgeGroups(doc)
			review.Findings, review.UnparsedFindingCount = qodoFindings(doc, badges, comment.ID, comment.HTMLURL)
			facts := qodoReviewCountFacts(doc)
			for _, group := range groups {
				if group.Count < 0 {
					review.countsFormat = "severity badges and numbered details"
					break
				}
			}
			facts.Groups = append(facts.Groups, groups...)
			review.severityCounts = domain.ReadQodoSeverityCounts(facts)
			counts := review.severityCounts
			if len(review.Findings) == 0 && counts.Readable && facts.StatesNoOpenFindings && counts.High+counts.Medium+counts.Low == 0 {
				review.Kind = "no_open_findings"
			} else {
				review.Kind = "findings"
			}
		default:
			unrecognized++
			continue
		}

		if match := qodoCommitMarker.FindStringSubmatch(comment.Body); match != nil &&
			repo.Equal(domain.RepositoryIdentity{Owner: match[2], Name: match[3]}) {
			review.CommitURL = match[1]
			review.CommitSHA = strings.ToLower(match[4])
		}
		reviews = append(reviews, review)
	}
	return reviews, unrecognized
}

// qodoReviewCountFacts reads the counts a Qodo code review states: its
// "View <severity> (N)" group headings, its "<kind> (N)" tallies, and whether it says it
// has no open findings. domain.ReadQodoSeverityCounts decides what they mean.
func qodoReviewCountFacts(root *html.Node) domain.QodoReviewCounts {
	var facts domain.QodoReviewCounts
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "summary" {
			if match := qodoSeverityGroup.FindStringSubmatch(nodeText(node)); match != nil {
				facts.Groups = append(facts.Groups, domain.QodoSeverityGroup{Severity: match[1], Count: statedCount(match[2])})
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	text := nodeText(root)
	for _, tally := range qodoFindingTally.FindAllStringSubmatch(text, -1) {
		facts.Tallies = append(facts.Tallies, domain.QodoFindingTally{Kind: tally[1], Count: statedCount(tally[2])})
	}
	facts.StatesNoOpenFindings = qodoReportsNoOpenFindings(text)
	return facts
}

type qodoBadge struct {
	severity, actionLevel string
}

// qodoBadgeGroups reads severity counts and individual finding labels from the
// format where a standalone image precedes the group's numbered details blocks.
func qodoBadgeGroups(root *html.Node) ([]domain.QodoSeverityGroup, map[*html.Node]qodoBadge) {
	body := findNode(root, func(node *html.Node) bool {
		return node.Type == html.ElementNode && node.Data == "body"
	})
	if body == nil {
		return nil, nil
	}

	var groups []domain.QodoSeverityGroup
	badges := make(map[*html.Node]qodoBadge)
	var badge qodoBadge
	var count int
	var empty, unknown, imageSeen bool
	finish := func() {
		if badge.severity == "" {
			return
		}
		if unknown || count == 0 && !empty || count > 0 && empty {
			count = -1
		}
		groups = append(groups, domain.QodoSeverityGroup{Severity: badge.severity, Count: count})
	}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		switch {
		case node.Type == html.ElementNode && node.Data == "img":
			finish()
			badge, count, empty, unknown = qodoStandaloneBadge(node), 0, false, false
			imageSeen = true
		case node.Type == html.ElementNode && node.Data == "details":
			summary := findNode(node, func(child *html.Node) bool {
				return child.Parent == node && child.Type == html.ElementNode && child.Data == "summary"
			})
			title := ""
			if summary != nil {
				title = nodeText(summary)
			}
			numbered := qodoFindingHeadingText.MatchString(title)
			switch {
			case badge.severity == "":
				if numbered || imageSeen && !qodoFindingGroupCount.MatchString(title) {
					groups = append(groups, domain.QodoSeverityGroup{Count: -1})
				}
			case numbered:
				count++
				badges[summary] = badge
			default:
				unknown = true
			}
			return // Nested details and images belong to this finding or legacy group.
		case node.Type == html.TextNode:
			empty = empty || strings.EqualFold(strings.Trim(nodeText(node), "_* "), "Nice, no open findings for this group")
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(body)
	finish()
	return groups, badges
}

func qodoStandaloneBadge(node *html.Node) qodoBadge {
	switch strings.ToLower(attribute(node, "alt")) {
	case "action required":
		return qodoBadge{severity: "High", actionLevel: "Action required"}
	case "remediation recommended":
		return qodoBadge{severity: "Medium", actionLevel: "Remediation recommended"}
	case "informational":
		return qodoBadge{severity: "Low", actionLevel: "Informational"}
	default:
		return qodoBadge{}
	}
}

// statedCount converts a count matched as digits; -1 marks one too large to read.
func statedCount(digits string) int {
	count, err := strconv.Atoi(digits)
	if err != nil {
		return -1
	}
	return count
}

func qodoReportsNoOpenFindings(value string) bool {
	text := strings.ToLower(cleanQodoText(value))
	return strings.Contains(text, "no open findings for this group") || strings.Contains(text, "great, no issues found")
}

func isQodoReviewer(login string) bool {
	switch strings.ToLower(login) {
	case "qodo-code-review", "qodo-code-review[bot]", "qodo-free-for-open-source-projects[bot]":
		return true
	default:
		return false
	}
}

func cleanQodoText(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func findNode(root *html.Node, predicate func(*html.Node) bool) *html.Node {
	if predicate(root) {
		return root
	}
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if found := findNode(child, predicate); found != nil {
			return found
		}
	}
	return nil
}

func nodeText(root *html.Node) string {
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			text.WriteString(node.Data)
			text.WriteByte(' ')
			return
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return cleanQodoText(text.String())
}

func qodoSummaryText(heading *html.Node) string {
	var text strings.Builder
	for node := heading.NextSibling; node != nil; node = node.NextSibling {
		if node.Type == html.ElementNode && (node.Data == "details" || node.Data == "img" && isQodoDivider(node)) {
			break
		}
		text.WriteString(nodeText(node))
		text.WriteByte(' ')
	}
	return cleanQodoText(text.String())
}

func isQodoDivider(node *html.Node) bool {
	alt := strings.ToLower(attribute(node, "alt"))
	src := strings.ToLower(attribute(node, "src"))
	return strings.Contains(alt, "grey divider") || strings.Contains(src, "light-grey-line")
}

func qodoFindings(root *html.Node, badges map[*html.Node]qodoBadge, commentID int64, sourceURL string) ([]qodoFinding, int) {
	findings := make([]qodoFinding, 0)
	unparsed := 0
	expected := 0
	ordinal := 0
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "summary" {
			text := nodeText(node)
			if group := qodoFindingGroupCount.FindStringSubmatch(text); group != nil {
				if count, err := strconv.Atoi(group[1]); err == nil {
					expected += count
				}
			}
			if qodoFindingHeadingText.MatchString(text) {
				ordinal++
				if finding := qodoFindingFromSummary(node, commentID, ordinal, sourceURL); finding.Title != "" {
					if badge, ok := badges[node]; ok {
						finding.Severity, finding.ActionLevel = badge.severity, badge.actionLevel
					}
					findings = append(findings, finding)
				} else {
					unparsed++
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	if missing := expected - len(findings); missing > unparsed {
		unparsed = missing
	}
	return findings, unparsed
}

func qodoFindingFromSummary(summary *html.Node, commentID int64, ordinal int, sourceURL string) qodoFinding {
	var title strings.Builder
	codes := make([]string, 0)
	var readHeading func(*html.Node)
	readHeading = func(node *html.Node) {
		if node.Type == html.TextNode {
			title.WriteString(node.Data)
			return
		}
		if node.Type == html.ElementNode && node.Data == "code" {
			codes = append(codes, nodeText(node))
			return
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			readHeading(child)
		}
	}
	readHeading(summary)
	finding := qodoFinding{ID: fmt.Sprintf("%d:%d", commentID, ordinal), Title: qodoFindingOrdinal.ReplaceAllString(cleanQodoText(title.String()), ""), Categories: []string{}, SourceURL: sourceURL}
	for _, code := range codes {
		value := cleanQodoText(code)
		switch {
		case strings.Contains(strings.ToLower(value), "new"), strings.Contains(strings.ToLower(value), "existing"), strings.Contains(strings.ToLower(value), "resolved"):
			finding.Lifecycle = value
		default:
			if !containsString(finding.Categories, value) {
				finding.Categories = append(finding.Categories, value)
			}
		}
	}
	if detail := ancestorFindingDetails(summary); detail != nil {
		finding.Description = findingDescription(detail)
		finding.Severity, finding.ActionLevel = findingLabels(summary)
	}
	return finding
}

func containsString(values []string, value string) bool {
	for _, existing := range values {
		if existing == value {
			return true
		}
	}
	return false
}

func ancestorFindingDetails(node *html.Node) *html.Node {
	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == html.ElementNode && parent.Data == "details" {
			return parent
		}
	}
	return nil
}

func findingDescription(detail *html.Node) string {
	description := findNode(detail, func(node *html.Node) bool {
		return node.Type == html.ElementNode && node.Data == "summary" && strings.EqualFold(nodeText(node), "Description")
	})
	if description == nil || description.Parent == nil {
		return ""
	}
	pre := findNode(description.Parent, func(node *html.Node) bool { return node.Type == html.ElementNode && node.Data == "pre" })
	if pre == nil {
		return ""
	}
	return nodeText(pre)
}

func findingLabels(summary *html.Node) (string, string) {
	for parent := summary.Parent; parent != nil; parent = parent.Parent {
		if parent.Type != html.ElementNode || parent.Data != "details" {
			continue
		}
		severity, actionLevel := "", ""
		var walk func(*html.Node)
		walk = func(node *html.Node) {
			if node.Type == html.ElementNode && node.Data == "img" {
				label := strings.TrimSpace(attribute(node, "alt"))
				if strings.EqualFold(label, "Low") || strings.EqualFold(label, "Medium") || strings.EqualFold(label, "High") || strings.EqualFold(label, "Critical") {
					severity = label
				} else if strings.Contains(strings.ToLower(label), "remediation") || strings.Contains(strings.ToLower(label), "informational") {
					actionLevel = label
				}
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
		}
		walk(parent)
		if severity != "" || actionLevel != "" {
			return severity, actionLevel
		}
	}
	return "", ""
}

func attribute(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}
	return ""
}

func fetchQodoReviews(ctx context.Context, gh *githubClient, repo domain.RepositoryIdentity, number int) qodoReviewSet {
	reviews := make([]qodoReview, 0)
	unrecognized := 0
	for page := 1; page <= maxQodoCommentPages; page++ {
		var batch []githubIssueComment
		path := fmt.Sprintf("/repos/%s/%s/issues/%d/comments?per_page=100&page=%d", url.PathEscape(repo.Owner), url.PathEscape(repo.Name), number, page)
		if err := gh.get(ctx, path, &batch); err != nil {
			return qodoReviewSet{Availability: reviewsUnavailable, Reason: "Qodo review comments could not be loaded from GitHub.", Items: []qodoReview{}}
		}
		parsed, unrecognizedBatch := parseQodoReviews(batch, repo)
		reviews = append(reviews, parsed...)
		unrecognized += unrecognizedBatch
		if len(batch) < 100 {
			return qodoReviewSet{Availability: reviewsAvailable, UnrecognizedCommentCount: unrecognized, Items: reviews}
		}
	}
	// Every page was full. One more page tells whether the list really goes on.
	var next []githubIssueComment
	nextPath := fmt.Sprintf("/repos/%s/%s/issues/%d/comments?per_page=100&page=%d", url.PathEscape(repo.Owner), url.PathEscape(repo.Name), number, maxQodoCommentPages+1)
	if err := gh.get(ctx, nextPath, &next); err != nil {
		return qodoReviewSet{Availability: reviewsUnavailable, Reason: "Qodo review comments could not be loaded from GitHub.", Items: []qodoReview{}}
	}
	if len(next) == 0 {
		return qodoReviewSet{Availability: reviewsAvailable, UnrecognizedCommentCount: unrecognized, Items: reviews}
	}
	return qodoReviewSet{Availability: reviewsUnavailable, Reason: fmt.Sprintf("This pull request has more than %[1]d comments, and Ghostline reads only the first %[1]d, so no Qodo reviews are shown rather than a partial list. Open the pull request on GitHub for its reviews.", maxQodoCommentPages*100), Items: []qodoReview{}}
}
