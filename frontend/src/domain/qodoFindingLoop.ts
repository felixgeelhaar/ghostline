import {
  findingLifecycleStatus,
  findingRevisionFreshness,
  findingStatusClass,
  reviewRunForFinding,
  type FindingRevisionFreshness,
  type FindingStatusClass,
  type QodoManagedFinding,
  type QodoStructuredReview,
} from './qodoReviewSession'

type QodoReviewRun = QodoStructuredReview['reviewRuns'][number]

// Why laterRuns is (or is not) filled: runs are placed after the finding only
// when Qodo linked a run to the finding and that run carries a start time.
export type LaterRunsBasis = 'ordered' | 'no-linked-run' | 'linked-run-time-missing'

export type FindingReviewLoop = {
  raised: { revision?: string; freshness: FindingRevisionFreshness; runId?: string; run?: QodoReviewRun }
  // Runs Qodo recorded that started after the finding's linked run. Qodo did
  // not link them to this finding, so they are context, not repair evidence.
  laterRuns: QodoReviewRun[]
  laterRunsBasis: LaterRunsBasis
  // Runs other than the linked one whose start time is absent or unreadable.
  unplacedRunCount: number
  // Whether the imported head is a full SHA that runs can be compared with.
  headComparable: boolean
  // A run Qodo reports completed on the imported head, if any.
  headRun?: QodoReviewRun
  status: string
  statusClass: FindingStatusClass
  nextAction: string
}

const fullSha = /^[0-9a-f]{40}$/i

function startTime(run: QodoReviewRun): number | undefined {
  if (!run.startedAt) return undefined
  const time = Date.parse(run.startedAt)
  return Number.isNaN(time) ? undefined : time
}

function completedHeadRun(review: QodoStructuredReview, headSha: string): QodoReviewRun | undefined {
  if (!fullSha.test(headSha)) return undefined
  return review.reviewRuns.find((run) => run.status?.trim().toLowerCase() === 'completed' && run.commitSha?.toLowerCase() === headSha.toLowerCase())
}

function laterRunsFor(linkedRun: QodoReviewRun | undefined, review: QodoStructuredReview): Pick<FindingReviewLoop, 'laterRuns' | 'laterRunsBasis' | 'unplacedRunCount'> {
  const others = review.reviewRuns.filter((run) => run !== linkedRun)
  const unplacedRunCount = others.filter((run) => startTime(run) === undefined).length
  if (!linkedRun) return { laterRuns: [], laterRunsBasis: 'no-linked-run', unplacedRunCount }
  const linkedStart = startTime(linkedRun)
  if (linkedStart === undefined) return { laterRuns: [], laterRunsBasis: 'linked-run-time-missing', unplacedRunCount }
  const laterRuns = others
    .filter((run) => (startTime(run) ?? -Infinity) > linkedStart)
    .sort((left, right) => startTime(left)! - startTime(right)!)
  return { laterRuns, laterRunsBasis: 'ordered', unplacedRunCount }
}

function short(sha: string): string {
  return sha.slice(0, 7)
}

function openNextAction(finding: QodoManagedFinding, freshness: FindingRevisionFreshness, headSha: string, headRun: QodoReviewRun | undefined): string {
  if (freshness === 'missing') return 'Confirm which revision Qodo raised this finding on, using its Qodo source, before acting on it.'
  if (freshness === 'unknown') return 'Ghostline cannot compare this finding with the pull request head. Confirm the head revision, then check whether the finding still applies.'
  if (freshness === 'current') return 'Fix it in code or dismiss it in Qodo with a reason, then ask Qodo to review the new head.'
  if (headRun) return `Qodo completed run ${headRun.id} on the head, but did not link that run to this finding, so its open status does not show that run re-checked it. Check whether it still applies at the head ${short(headSha)}, then fix it or dismiss it in Qodo with a reason.`
  return `Qodo raised it on ${short(finding.gitSha!)}. Check whether it still applies at the head ${short(headSha)}, then ask Qodo to review the head.`
}

function nextActionFor(finding: QodoManagedFinding, statusClass: FindingStatusClass, status: string, freshness: FindingRevisionFreshness, headSha: string, headRun: QodoReviewRun | undefined): string {
  const reason = finding.resolutionReason?.trim()
  switch (statusClass) {
    case 'open':
      return openNextAction(finding, freshness, headSha, headRun)
    case 'implemented':
      return 'Qodo marks it implemented. That is Qodo’s attribution, not a verified fix: read the change at the cited location before relying on it.'
    case 'dismissed':
      return `Qodo marks it dismissed${reason ? `: “${reason}”` : ' without a recorded reason'}. Confirm the dismissal is acceptable.`
    case 'closed':
      return `Qodo marks it ${status.replaceAll('_', ' ')}.${reason ? ` Its reason: “${reason}”.` : ''} Nothing to act on unless you disagree with Qodo.`
    case 'unclassified':
      return 'Qodo returned no recognized status for this finding. Open it in Qodo and decide whether it is open, fixed or dismissed.'
  }
}

// Builds the review loop for one finding from Qodo's own data: where Qodo
// raised it, which runs Qodo recorded afterwards, and what Qodo reports now.
// It never infers a repair from commit or run order (AGENTS.md rule 1).
export function findingReviewLoop(finding: QodoManagedFinding, review: QodoStructuredReview, headSha: string): FindingReviewLoop {
  const run = reviewRunForFinding(finding, review)
  const freshness = findingRevisionFreshness(finding, headSha)
  const headRun = completedHeadRun(review, headSha)
  const status = findingLifecycleStatus(finding)
  const statusClass = findingStatusClass(finding)
  return {
    raised: { revision: finding.gitSha, freshness, runId: finding.reviewRunId, run },
    ...laterRunsFor(run, review),
    headComparable: fullSha.test(headSha),
    headRun,
    status,
    statusClass,
    nextAction: nextActionFor(finding, statusClass, status, freshness, headSha, headRun),
  }
}
