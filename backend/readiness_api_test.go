package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// The GET form of /api/readiness is the contract for agents (issue #93). These tests
// pin its shape: schema version, head, verdict, reasons with sources, finding counts,
// and the error body for a malformed request.

type readinessContract struct {
	readinessBody
	SchemaVersion *int   `json:"schemaVersion"`
	BaseRef       string `json:"baseRef"`
}

func getReadiness(t *testing.T, router http.Handler, query string) (int, readinessContract) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/api/readiness?"+query, nil)
	request.Header.Set("Accept", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	var body readinessContract
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", recorder.Body.String(), err)
	}
	return recorder.Code, body
}

func readinessRouter(t *testing.T, fake *readinessGitHub) http.Handler {
	t.Helper()
	server := fake.serve(t)
	return newRouter(&githubClient{baseURL: server.URL, http: server.Client()})
}

func TestReadinessGETReturnsEachVerdict(t *testing.T) {
	mediumReview := `<h3>Code Review by Qodo</h3><details><summary><img src="https://img.shields.io/badge/Medium-634FD1" alt="Remediation recommended"> View medium (1)</summary><details><summary>1. Stale checks <code>🐞 Bug</code></summary></details></details><p>Nice, no open findings for this group</p><!-- https://github.com/acme/app/commit/` + readinessHead + ` -->`
	tests := []struct {
		name         string
		fake         *readinessGitHub
		wantVerdict  string
		wantFindings bool
	}{
		{name: "pass", fake: &readinessGitHub{}, wantVerdict: "pass", wantFindings: true},
		{name: "fail", fake: &readinessGitHub{qodoComments: qodoCommentsJSON(t, mediumReview)}, wantVerdict: "fail", wantFindings: true},
		{name: "incomplete", fake: &readinessGitHub{behindBy: 2}, wantVerdict: "incomplete", wantFindings: true},
		{name: "not-applicable", fake: &readinessGitHub{state: "closed", merged: true}, wantVerdict: "not-applicable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := getReadiness(t, readinessRouter(t, tt.fake), "repo=acme/app&pr=7")
			if code != http.StatusOK || body.Verdict != tt.wantVerdict {
				t.Fatalf("got %d %q, want 200 %s; body %+v", code, body.Verdict, tt.wantVerdict, body)
			}
			if body.SchemaVersion == nil || *body.SchemaVersion != readinessSchemaVersion {
				t.Fatalf("schemaVersion = %v, want %d", body.SchemaVersion, readinessSchemaVersion)
			}
			if body.Repository != "acme/app" || body.Number != 7 || body.HeadSHA != readinessHead || body.HeadURL != "https://github.com/acme/app/commit/"+readinessHead {
				t.Fatalf("identity = %+v", body.readinessBody)
			}
			if body.BaseRef != "main" {
				t.Fatalf("baseRef = %q, want main", body.BaseRef)
			}
			if len(body.Reasons) == 0 || body.NextAction == "" {
				t.Fatalf("reasons %+v next %q, want at least one reason and a next action", body.Reasons, body.NextAction)
			}
			if tt.wantFindings != (body.Findings != nil) {
				t.Fatalf("findings = %+v, want present %v", body.Findings, tt.wantFindings)
			}
		})
	}
}

// Every reason that cites evidence links to its GitHub source.
func TestReadinessGETLinksReasonsToTheirSources(t *testing.T) {
	_, body := getReadiness(t, readinessRouter(t, &readinessGitHub{behindBy: 1}), "repo=acme/app&pr=7")
	want := map[string]string{
		"branch":          "https://github.com/acme/app/compare/main..." + readinessHead,
		"check:Go checks": "https://github.com/acme/app/runs/10",
	}
	for subject, url := range want {
		found := false
		for _, reason := range body.Reasons {
			if reason.Subject == subject {
				found = true
				if reason.SourceURL != url {
					t.Fatalf("reason %q source = %q, want %q", subject, reason.SourceURL, url)
				}
			}
		}
		if !found {
			t.Fatalf("no %q reason in %+v", subject, body.Reasons)
		}
	}
}

// The POST form the UI uses carries the same schema version.
func TestReadinessPOSTCarriesTheSchemaVersion(t *testing.T) {
	server := (&readinessGitHub{}).serve(t)
	router := newRouter(&githubClient{baseURL: server.URL, http: server.Client()})
	request := httptest.NewRequest(http.MethodPost, "/api/readiness", strings.NewReader(`{"url":"https://github.com/acme/app/pull/7"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	var body readinessContract
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.SchemaVersion == nil || *body.SchemaVersion != readinessSchemaVersion {
		t.Fatalf("schemaVersion = %v, want %d", body.SchemaVersion, readinessSchemaVersion)
	}
}

func TestReadinessGETRejectsMalformedRequests(t *testing.T) {
	queries := map[string]string{
		"no parameters":          "",
		"no pull request":        "repo=acme/app",
		"no repository":          "pr=7",
		"owner only":             "repo=acme&pr=7",
		"extra path segment":     "repo=acme/app/pulls&pr=7",
		"dot-dot repository":     "repo=acme/..&pr=7",
		"dot repository":         "repo=acme/.&pr=7",
		"space in owner":         "repo=ac%20me/app&pr=7",
		"owner starts with dash": "repo=-acme/app&pr=7",
		"zero":                   "repo=acme/app&pr=0",
		"negative":               "repo=acme/app&pr=-7",
		"not a number":           "repo=acme/app&pr=seven",
		"leading plus":           "repo=acme/app&pr=%2B7",
		"overflow":               "repo=acme/app&pr=99999999999999999999",
		"repeated repository":    "repo=acme/app&repo=evil/app&pr=7",
		"repeated pull request":  "repo=acme/app&pr=7&pr=8",
		"unknown parameter":      "repo=acme/app&pr=7&url=https://github.com/evil/app/pull/1",
		"undecodable pair":       "repo=acme/app&pr=7&extra=%ZZ",
		"undecodable value":      "repo=acme/app&pr=7%ZZ",
		"semicolon separator":    "repo=acme/app;pr=7",
		"empty base":             "repo=acme/app&pr=7&base=",
		"repeated base":          "repo=acme/app&pr=7&base=main&base=release",
		"base with a space":      "repo=acme/app&pr=7&base=ma%20in",
		"base with dot-dot":      "repo=acme/app&pr=7&base=a..b",
		"empty check":            "repo=acme/app&pr=7&check=",
		"check with a newline":   "repo=acme/app&pr=7&check=Go%0Achecks",
		"check too long":         "repo=acme/app&pr=7&check=" + strings.Repeat("x", 101),
		"too many checks":        "repo=acme/app&pr=7" + strings.Repeat("&check=x", maxReadinessGateChecks+1),
	}
	for name, query := range queries {
		t.Run(name, func(t *testing.T) {
			fake := &readinessGitHub{}
			code, body := getReadiness(t, readinessRouter(t, fake), query)
			if code != http.StatusBadRequest || body.Error == "" {
				t.Fatalf("got %d %+v, want 400 with an error message", code, body)
			}
			if reads := fake.prReads.Load() + fake.repoReads.Load() + fake.evidenceReads.Load(); reads != 0 {
				t.Fatalf("made %d GitHub reads for a rejected request", reads)
			}
		})
	}
}

// The GET and POST forms draw on the same per-client allowance.
func TestReadinessGETSharesTheRateLimit(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	router := newRouterWithLimiter(&githubClient{baseURL: "http://127.0.0.1:1", http: http.DefaultClient}, newRateLimiter(1, time.Minute, clock.Now), clientIdentity{})
	post := httptest.NewRequest(http.MethodPost, "/api/readiness", strings.NewReader(`{"url":"https://example.com/x"}`))
	post.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, post)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("POST: %d, want 400 from the handler", recorder.Code)
	}
	code, body := getReadiness(t, router, "repo=acme/app&pr=7")
	if code != http.StatusTooManyRequests || body.Error == "" {
		t.Fatalf("GET after the allowance is used: %d %+v, want 429 with an error", code, body)
	}
}

// The endpoint only reads from GitHub.
func TestReadinessGETOnlyReadsFromGitHub(t *testing.T) {
	var mu sync.Mutex
	var methods []string
	fake := &readinessGitHub{}
	inner := fake.serve(t)
	recorder := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		methods = append(methods, r.Method)
		mu.Unlock()
		proxy, err := http.NewRequestWithContext(r.Context(), r.Method, inner.URL+r.URL.RequestURI(), r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		response, err := inner.Client().Do(proxy)
		if err != nil {
			t.Error(err)
			return
		}
		defer response.Body.Close()
		w.WriteHeader(response.StatusCode)
		_, _ = io.Copy(w, response.Body)
	}))
	t.Cleanup(recorder.Close)
	router := newRouter(&githubClient{baseURL: recorder.URL, http: recorder.Client()})
	if code, body := getReadiness(t, router, "repo=acme/app&pr=7"); code != http.StatusOK {
		t.Fatalf("got %d %+v", code, body)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(methods) == 0 {
		t.Fatal("no GitHub requests recorded")
	}
	for _, method := range methods {
		if method != http.MethodGet {
			t.Fatalf("GitHub request methods = %v, want only GET", methods)
		}
	}
}

// A browser marks a request that a link on another site started as cross-site.
func TestReadinessGETRefusesCrossSiteRequests(t *testing.T) {
	fake := &readinessGitHub{}
	request := httptest.NewRequest(http.MethodGet, "/api/readiness?repo=acme/app&pr=7", nil)
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	request.Header.Set("Accept", "application/json")
	recorder := httptest.NewRecorder()
	readinessRouter(t, fake).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), `"error"`) {
		t.Fatalf("got %d %s, want 403 with an error", recorder.Code, recorder.Body.String())
	}
	if reads := fake.prReads.Load() + fake.repoReads.Load(); reads != 0 {
		t.Fatalf("made %d GitHub reads for a cross-site request", reads)
	}
}

// A link on another site starts a navigation that asks for HTML. Only a client that
// asks for JSON, which such a navigation cannot do, gets GitHub read on its behalf,
// even in a browser that sends no Fetch Metadata.
func TestReadinessGETRequiresAJSONClient(t *testing.T) {
	for name, accept := range map[string]string{
		"no Accept":        "",
		"navigation":       "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		"any type":         "*/*",
		"image subrequest": "image/avif,image/webp,*/*",
		"JSON refused":     "application/json;q=0, text/html",
		"JSON refused 0.0": "text/html, application/json; q=0.000",
	} {
		t.Run(name, func(t *testing.T) {
			fake := &readinessGitHub{}
			request := httptest.NewRequest(http.MethodGet, "/api/readiness?repo=acme/app&pr=7", nil)
			if accept != "" {
				request.Header.Set("Accept", accept)
			}
			recorder := httptest.NewRecorder()
			readinessRouter(t, fake).ServeHTTP(recorder, request)
			if recorder.Code != http.StatusNotAcceptable || !strings.Contains(recorder.Body.String(), `"error"`) {
				t.Fatalf("got %d %s, want 406 with an error", recorder.Code, recorder.Body.String())
			}
			if reads := fake.prReads.Load() + fake.repoReads.Load(); reads != 0 {
				t.Fatalf("made %d GitHub reads for a request that did not ask for JSON", reads)
			}
		})
	}
	code, body := getReadiness(t, readinessRouter(t, &readinessGitHub{}), "repo=acme/app&pr=7")
	if code != http.StatusOK || body.Verdict != "pass" {
		t.Fatalf("JSON client: got %d %+v", code, body)
	}
}

// GitHub allows a one-character owner, as the POST form's URL parser does.
func TestReadinessGETAcceptsAOneCharacterOwner(t *testing.T) {
	query, err := parseReadinessQuery("repo=a/app&pr=7")
	if err != nil || query.owner != "a" || query.repo != "app" || query.number != 7 {
		t.Fatalf("got %+v %v, want a/app#7", query, err)
	}
}

// An agent states its own gate in the query; Ghostline evaluates it with the same rules
// as branch protection, so the agent only reads the verdict.
func TestReadinessGETEvaluatesTheCallersGate(t *testing.T) {
	tests := []struct {
		name        string
		query       string
		wantVerdict string
		wantSubject string
		wantOutcome string
	}{
		{name: "no gate", query: "repo=acme/app&pr=7", wantVerdict: "pass"},
		{name: "gate matches", query: "repo=acme/app&pr=7&base=main&check=Go+checks&check=warden%2Fgate", wantVerdict: "pass", wantSubject: "check:warden/gate", wantOutcome: "pass"},
		{name: "gate check protection does not require", query: "repo=acme/app&pr=7&base=main&check=Security+%28nox%29", wantVerdict: "incomplete", wantSubject: "check:Security (nox)", wantOutcome: "incomplete"},
		{name: "gate base differs", query: "repo=acme/app&pr=7&base=release", wantVerdict: "incomplete", wantSubject: "branch", wantOutcome: "incomplete"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := getReadiness(t, readinessRouter(t, &readinessGitHub{}), tt.query)
			if code != http.StatusOK || body.Verdict != tt.wantVerdict {
				t.Fatalf("got %d %q, want 200 %s; body %+v", code, body.Verdict, tt.wantVerdict, body)
			}
			if tt.wantSubject == "" {
				return
			}
			for _, reason := range body.Reasons {
				if reason.Subject == tt.wantSubject {
					if reason.Outcome != tt.wantOutcome {
						t.Fatalf("%s = %s, want %s", tt.wantSubject, reason.Outcome, tt.wantOutcome)
					}
					return
				}
			}
			t.Fatalf("no %q reason in %+v", tt.wantSubject, body.Reasons)
		})
	}
}
