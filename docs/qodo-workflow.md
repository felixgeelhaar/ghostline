# Qodo workflow in Ghostline

Ghostline uses Qodo Review as source-backed review feedback and the Qodo
Agentic Toolbox as coding-agent assistance. Neither replaces tests, GitHub's
revision history, Nox security findings, or Warden's local developer gates.

## Pull request review

The root `.pr_agent.toml` asks Qodo to publish a PR summary and code review on
published or updated pull requests. The summary includes a review-effort label.
Review comments include the available context and prior-round outcomes so a
repair loop is easier to inspect. The configuration leaves the selected
Precision preset's finding and display choices in control; it does not enable
automatic code changes or merges.

Link the issue or specification and its acceptance criteria in each PR. Qodo's
requirement and design checks need relevant source context to compare against;
Ghostline should not claim those checks ran unless Qodo's review shows them.

In GitHub, use `@qodo` in a PR comment to ask for an explanation or follow-up.
Treat the response as review discussion. Verify any proposed change against the
current diff and relevant checks before accepting it.

## Coding-agent workflow

After signing in and installing the Qodo Agentic Toolbox for Codex, use its
managed workflows at the relevant stages:

1. **Codebase Wisdom** before a change to understand dependencies, impact, and
   recent history.
2. **Get Rules** before implementation to retrieve the applicable Qodo Review
   Standards.
3. **Review** on local changes before opening the PR.
4. **Review Resolver** after Qodo posts PR findings. Scope the findings to the
   requested change, then report each as fixed, skipped with a reason, or
   reported without changes.
5. **Manage Standards** when project rules need to be created, corrected,
   retired, or re-scoped. Keep `AGENTS.md` as the repository-owned source and
   verify the imported rules are active in Qodo Review Standards.

Run Ghostline's tests, build, Warden gates, and Nox scan independently. Qodo
review feedback is not a correctness guarantee, and security findings remain
owned by Nox.

## Review quality gate

Use this gate for Qodo Reviewer results on staged and unstaged local changes
and for findings retrieved with Review Resolver on a pull request. Give the
review the ticket or specification, acceptance criteria, and implementation
decisions so each finding can be checked against the intended change.

- Investigate every reported bug, rule violation, and requirement gap against
  the affected code and requirements. Confirm a finding only when the cited
  behavior exists and conflicts with a requirement or project rule.
- Fix every confirmed High and Medium finding, including Medium Bugs. Add or
  update a focused test or another direct check for the reported behavior.
- Report every Low finding for the engineer's decision. Do not silently
  dismiss, suppress, or omit it.
- Back disagreements or uncertainty with source, reproduction, or test
  evidence and ask the engineer to decide. An unresolved confirmed High or
  Medium finding blocks completion.
- Run the checks required by the change and rerun Qodo after fixes. For a PR,
  confirm the completed review inspected the current head commit. A stale or
  incomplete review does not pass this gate.
- If another fix-and-review cycle makes no progress on confirmed High or
  Medium findings, stop and report the remaining findings, checks, and decision
  needed. Do not report the task as done.

The final report accounts for every finding, the fix or reason it remains,
verification evidence, the latest reviewed revision, and every Low finding
flagged for the engineer.

## Review evidence in Ghostline

For public pull requests, Ghostline reads Qodo's published GitHub issue
comments. Each imported review preserves the GitHub comment ID, author, source
URL, comment timestamp, and Qodo's explicit commit marker when present. Finding
titles, categories, lifecycle labels, severity/action labels, and descriptions
are extracted from the published review. A comment without a commit marker is
shown as unmarked context, not assigned to the current PR head.

Structured Qodo findings also retain their own revision marker. Ghostline
compares that SHA with the imported PR head and labels a mismatch even when
Qodo omits review-session metadata. Missing session or finding revision data
remains explicitly unknown.

When a comment marks a revision present in the imported PR, its card can also
list later commits from GitHub's PR commit list for inspection. They are later
revisions only; their position does not show that they are repair attempts or
that they address the review.

When the same finding title appears in separate Qodo comments and both adjacent
comments explicitly mark revisions that appear in the imported pull request's
commit list, Ghostline lists the commits between those revision anchors as
candidates to inspect. It links each source comment and revision, and can focus
the exact candidate SHA in the timeline. If an anchor is missing, outside the
imported commit list, unchanged, adjacent, or reversed in commit-list order,
Ghostline reports that state instead of inventing an interval. These candidates
are based only on GitHub PR commit-list order; they are not verified repair
attempts and do not establish causality. A repeated title is a signal to inspect,
not proof the same defect persisted. Deep Trace labels whether the matched comments
point to one of four explicit states: `SAME PR REVISION`, `DISTINCT PR
REVISIONS`, `MARKED REVISIONS OUTSIDE IMPORT`, or `NO REVIEW REVISION
MARKERS`. When comments are unmarked or include revisions outside the imported
commit list, the first three states append ` · INCOMPLETE COVERAGE`; the
no-marker state already makes the missing revision data explicit. These labels
describe available markers only; they do not say whether an agent attempted a
repair. A finding disappearing from a later Qodo
review is not proof it was fixed, and a Qodo outcome is not independent
verification. Inspect the linked comments and candidate patches, then use
relevant checks for the exact revision you intend to ship.

Published GitHub comments remain available without a Qodo credential. For a
Qodo workspace's structured findings and review runs, an engineer can supply a
personal Qodo API key for one request from an HTTPS Ghostline origin (or
localhost during development). Ghostline forwards it only to Qodo's fixed
Agentic Toolbox MCP endpoint, clears the input before waiting for the result,
and does not store it. Use this only on a Ghostline instance you trust. The
structured result preserves Qodo's finding/run identifiers, statuses, source,
revision references, locations, and citation evidence; it is shown separately
from published comments.
This one-request credential flow deliberately supersedes issue #41's earlier
server-configured-key gate: the endpoint is available without a server-side
Qodo secret, and a request can proceed only when its caller supplies a key.
Workspace access and current availability depend on the supplied key. A result
whose reviewed SHA differs from the imported PR head is explicitly labeled
stale. If Qodo omits evidence, Ghostline shows that gap rather than filling it
with an inferred relationship.

The structured review also includes an engineer next-action summary derived
only from Qodo's reported session and finding statuses. It distinguishes stale
or unknown revisions, unfinished sessions, open or unclassified findings, and
Qodo-reported outcomes. The summary directs engineers to the underlying source
evidence; `implemented` or `dismissed` statuses are not presented as
independent verification.

For structured findings, the card shows the effective lifecycle classification
alongside both Qodo source fields. A recognized Qodo lifecycle value in
`attributionStatus` takes precedence; if attribution contains a non-lifecycle
value, a recognized legacy `status` is used for classification. Qodo's open states are `pending`,
`partial_implementation`, `not_implemented`, and `focus_areas_edited`; its closed
states are `implemented`, `full_implementation`, `dismissed`,
`detected_after_merge`, and `outdated`. A legacy `status` is used only when Qodo
omitted the attribution status or it contains a non-lifecycle value. Unknown
values stay visible as unclassified. `actionLevel` describes review severity
and does not determine whether a finding is open.

A completed review is not shown as clear when a finding lacks its own revision,
even if the linked review run has a SHA. The run SHA identifies that run; it
does not establish which revision Qodo attached to the finding. The summary
keeps the finding's open/status state visible and asks the engineer to inspect
its source and linked run. Citation metadata is rendered as source-provided JSON
so location details are not silently dropped. A stale session summary does not
override an individual finding revision marker that matches the imported head.
Finding citations are clickable only when they point to the same GitHub
repository as the imported PR. If a response includes a malformed companion
block, Ghostline keeps valid structured data but warns that the result may be
incomplete and directs the engineer to refresh it. Conflicting aliases or
duplicate native IDs with different values are rejected rather than silently
choosing one.

Each structured finding also shows its review loop, built only from Qodo's
data. The loop lists the runs Qodo recorded that started after the run Qodo
linked to the finding, ordered by Qodo's start times. Qodo did not link those
runs to the finding, so they are labeled as context, not as a repair or a
re-review of it. A later run is never shown as having resolved the finding. When
Qodo linked no run, returned a run ID without that run's details, or gave the
linked run no start time, Ghostline does not place other runs before or after
the finding, and says which of these applies; runs without a readable start time
are counted, not ordered. The loop also says whether Qodo reports a completed
run on the imported head (it notes when that run is the one Qodo linked to the finding; a head run Qodo did not link is not treated as a re-check of it), shows Qodo's current status, and names one next action
for that finding: fix or dismiss an open finding on the head, check whether an
open finding raised on an older revision still applies, confirm a missing
finding revision, or read the cited change behind an `implemented` or
`dismissed` status.

The running UI's structured-review entry point is shown in the
[feature screenshot](feature-evidence/qodo-structured-review.jpg). It shows
the optional per-request credential control alongside the imported PR's
source-backed review context; it does not depict a fetched structured session.
The next-action presentation is shown in
[its focused screenshot](feature-evidence/qodo-attention-summary.jpg), captured
from a prepared replay labeled as sample data rather than a live Qodo response.
The status fallback and revision-evidence states are shown in the
[finding revision screenshot](feature-evidence/qodo-finding-revision-evidence.jpg):
it distinguishes the finding's old source revision from a linked run revision,
preserves both status fields, and marks a missing finding-specific revision.
Qodo's extended `location.code_snippet` is preserved and shown as a cited code
excerpt in the [finding code-context screenshot](feature-evidence/qodo-code-snippet.jpg).
Repeated source warnings remain separately readable in the
[warning-list screenshot](feature-evidence/qodo-warning-list.jpg), captured from
the running Ghostline UI with a prepared replay fixture. The banner identifies
the sample as replay data, not a live Qodo response.
When Qodo omits the session revision while the imported PR head is known, the
[unknown-session-revision screenshot](feature-evidence/qodo-session-revision-unknown.jpg)
shows that Ghostline names the missing Qodo revision and still surfaces an
individual finding's different recorded revision, without treating either as
proof of repair. It is a prepared replay, not live Qodo output.

## Features to evaluate in the Qodo workspace

The repository config cannot activate organization or workspace settings.
Review these in the Qodo portal after connecting the repository:

- Confirm `AGENTS.md` rules are imported and active in Review Standards.
- Keep reviews on published PRs and enable review on every push.
- Keep chat with Qodo enabled.
- Evaluate the Recall finding types (skill insights, specification gaps, and
  design gaps) while keeping automatic remediation disabled. Ghostline's
  current Precision preset intentionally prioritizes fewer, actionable
  comments, so change this only as an explicit workspace choice.
- Connect related repositories before relying on cross-repository findings.
- Try latest-dependency review on a dependency-change PR and inspect the
  revision and evidence Qodo reports.
- Treat PR Triage, analytics, and cross-repository Software Map as team-scale
  capabilities to evaluate when the repository set and review volume justify
  them; confirm plan and access requirements in the workspace.

In Ghostline, imported Qodo comments retain their source URL and inspected
revision when Qodo marks one. Their sequence does not prove a repair caused a
finding to disappear.
