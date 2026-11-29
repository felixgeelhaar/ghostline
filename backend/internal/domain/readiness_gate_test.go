package domain

import (
	"strings"
	"testing"
)

// A caller's own merge gate can require a base branch and checks beyond what branch
// protection names; Ghostline evaluates them with the same rules (issue #93).
func TestEvaluateReadinessAppliesTheCallersGate(t *testing.T) {
	tests := []struct {
		name        string
		change      func(*ReadinessEvidence)
		want        ReadinessOutcome
		wantSubject string
		wantMessage string
	}{
		{name: "no gate adds nothing", change: func(*ReadinessEvidence) {}, want: ReadinessPass},
		{name: "gate base matches", change: func(e *ReadinessEvidence) { e.Gate.Base = "main" }, want: ReadinessPass},
		{name: "gate base differs from the default branch", change: func(e *ReadinessEvidence) {
			e.Gate.Base = "release"
		}, want: ReadinessIncomplete, wantSubject: "branch", wantMessage: "targets main, not release, the branch the caller's gate requires"},
		{name: "gate check that protection does not require is missing", change: func(e *ReadinessEvidence) {
			e.Gate.Checks = []string{"Security (nox)"}
		}, want: ReadinessIncomplete, wantSubject: "check:Security (nox)", wantMessage: "Security (nox): missing on the head."},
		{name: "gate check that protection does not require passed", change: func(e *ReadinessEvidence) {
			e.Gate.Checks = []string{"Security (nox)"}
			e.CheckRuns = append(e.CheckRuns, CheckRunEvidence{ID: 11, Name: "Security (nox)", AppID: actionsID, Status: "completed", Conclusion: "success"})
		}, want: ReadinessPass, wantSubject: "check:Security (nox)"},
		{name: "gate check that failed", change: func(e *ReadinessEvidence) {
			e.Gate.Checks = []string{"Security (nox)"}
			e.CheckRuns = append(e.CheckRuns, CheckRunEvidence{ID: 11, Name: "Security (nox)", AppID: actionsID, Status: "completed", Conclusion: "failure"})
		}, want: ReadinessFail, wantSubject: "check:Security (nox)", wantMessage: "Security (nox): failure."},
		{name: "protection unreadable and a gate check failed", change: func(e *ReadinessEvidence) {
			e.RequiredChecksKnown = false
			e.Gate.Checks = []string{"Security (nox)"}
			e.CheckRuns = append(e.CheckRuns, CheckRunEvidence{ID: 11, Name: "Security (nox)", AppID: actionsID, Status: "completed", Conclusion: "failure"})
		}, want: ReadinessFail, wantSubject: "check:Security (nox)", wantMessage: "Security (nox): failure."},
		{name: "protection unreadable and the gate checks passed", change: func(e *ReadinessEvidence) {
			e.RequiredChecksKnown = false
			e.Gate.Checks = []string{"Go checks"}
		}, want: ReadinessIncomplete, wantSubject: "required-checks", wantMessage: "could not read which checks main requires"},
		{name: "protection requires no checks but the gate does", change: func(e *ReadinessEvidence) {
			e.RequiredChecks = nil
			e.Gate.Checks = []string{"Go checks"}
		}, want: ReadinessPass, wantSubject: "check:Go checks"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := readyEvidence()
			tt.change(&e)
			got := EvaluateReadiness(e)
			if got.Verdict != tt.want {
				t.Fatalf("verdict = %s, want %s; reasons %+v", got.Verdict, tt.want, got.Reasons)
			}
			if tt.wantSubject == "" {
				return
			}
			for _, reason := range got.Reasons {
				if reason.Subject == tt.wantSubject {
					if !strings.Contains(reason.Message, tt.wantMessage) {
						t.Fatalf("%s message = %q, want it to contain %q", tt.wantSubject, reason.Message, tt.wantMessage)
					}
					return
				}
			}
			t.Fatalf("no %q reason in %+v", tt.wantSubject, got.Reasons)
		})
	}
}

// A gate check that branch protection already requires is evaluated once, under
// protection's app requirement.
func TestEvaluateReadinessDoesNotRepeatAProtectedGateCheck(t *testing.T) {
	e := readyEvidence()
	e.Gate.Checks = []string{"Go checks", "warden/gate", "Go checks"}
	// A same-named run from another app must not satisfy protection's Go checks.
	e.CheckRuns = []CheckRunEvidence{{ID: 10, Name: "Go checks", AppID: 999, Status: "completed", Conclusion: "success"}}
	got := EvaluateReadiness(e)
	seen := map[string]int{}
	for _, reason := range got.Reasons {
		seen[reason.Subject]++
	}
	if seen["check:Go checks"] != 1 || seen["check:warden/gate"] != 1 {
		t.Fatalf("reasons %+v, want one per check", got.Reasons)
	}
	if got.Verdict != ReadinessIncomplete {
		t.Fatalf("verdict = %s, want incomplete: only protection's app counts", got.Verdict)
	}
}
