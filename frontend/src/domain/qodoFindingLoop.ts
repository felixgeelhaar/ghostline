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

// What the loop may claim about later runs. Runs are placed after the finding
// only when Qodo linked a run, returned its details, and gave it a start time;
// "none" is claimed only when every other run could be placed in time.
export type LaterRunsClaim =
  | 'listed'
  | 'none-later'
  | 'none-later-among-timed'
  | 'no-linked-run'
  | 'linked-run-details-missing'
  | 'linked-run-time-missing'

export type FindingReviewLoop = {
  raised: { revision?: string; freshness: FindingRevisionFreshness; runId?: string; run?: QodoReviewRun }
  // Runs Qodo recorded that started after the finding's linked run. Qodo did
  // not link them to this finding, so they are context, not repair evidence.
  laterRuns: QodoReviewRun[]
  laterRunsClaim: LaterRunsClaim
  // Runs other than the linked one whose start time is absent or unreadable.
  unplacedRunCount: number
  // Whether the imported head is a full SHA that runs can be compared with.
  headComparable: boolean
  // A run Qodo reports completed on the imported head, if any; the linked run
  // when it is one, so its link to the finding is kept.
  headRun?: QodoReviewRun
  headRunIsLinked: boolean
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

function completedOnHead(run: QodoReviewRun, headSha: string): boolean {
  return run.status?.trim().toLowerCase() === 'completed' && run.commitSha?.toLowerCase() === headSha.toLowerCase()
}

function completedHeadRun(review: QodoStructuredReview, linkedRun: QodoReviewRun | undefined, headSha: string): QodoReviewRun | undefined {
  if (!fullSha.test(headSha)) return undefined
  if (linkedRun && completedOnHead(linkedRun, headSha)) return linkedRun
  return review.reviewRuns.find((run) => completedOnHead(run, headSha))
}

function laterRunsFor(finding: QodoManagedFinding, linkedRun: QodoReviewRun | undefined, review: QodoStructuredReview): Pick<FindingReviewLoop, 'laterRuns' | 'laterRunsClaim' | 'unplacedRunCount'> {
  const others = review.reviewRuns.filter((run) => run !== linkedRun)
  const unplacedRunCount = others.filter((run) => startTime(run) === undefined).length
  if (!linkedRun) {
    const laterRunsClaim = finding.reviewRunId ? 'linked-run-details-missing' : 'no-linked-run'
    return { laterRuns: [], laterRunsClaim, unplacedRunCount }
  }
  const linkedStart = startTime(linkedRun)
  if (linkedStart === undefined) return { laterRuns: [], laterRunsClaim: 'linked-run-time-missing', unplacedRunCount }
  const laterRuns = others
    .filter((run) => (startTime(run) ?? -Infinity) > linkedStart)
    .sort((left, right) => startTime(left)! - startTime(right)!)
  const laterRunsClaim = laterRuns.length > 0 ? 'listed' : unplacedRunCount > 0 ? 'none-later-among-timed' : 'none-later'
  return { laterRuns, laterRunsClaim, unplacedRunCount }
}

function short(sha: string): string {
  return sha.slice(0, 7)
}

function openNextAction(finding: QodoManagedFinding, freshness: FindingRevisionFreshness, headSha: string, headRun: QodoReviewRun | undefined, headRunIsLinked: boolean): string {
  if (freshness === 'missing') return 'Confirm which revision Qodo raised this finding on, using its Qodo source, before acting on it.'
  if (freshness === 'unknown') return 'Ghostline cannot compare this finding with the pull request head. Confirm the head revision, then check whether the finding still applies.'
  if (freshness === 'current') return 'Fix it in code or dismiss it in Qodo with a reason, then ask Qodo to review the new head.'
  if (headRun && headRunIsLinked) return `Qodo linked this finding to run ${headRun.id}, which completed on the head, and still reports it open, though it raised the finding on ${short(finding.gitSha!)}. Check it at the head ${short(headSha)}, then fix it or dismiss it in Qodo with a reason.`
  if (headRun) return `Qodo completed run ${headRun.id} on the head, but did not link that run to this finding, so its open status does not show that run re-checked it. Check whether it still applies at the head ${short(headSha)}, then fix it or dismiss it in Qodo with a reason.`
  return `Qodo raised it on ${short(finding.gitSha!)}. Check whether it still applies at the head ${short(headSha)}, then ask Qodo to review the head.`
}

function nextActionFor(finding: QodoManagedFinding, statusClass: FindingStatusClass, status: string, freshness: FindingRevisionFreshness, headSha: string, headRun: QodoReviewRun | undefined, headRunIsLinked: boolean): string {
  const reason = finding.resolutionReason?.trim()
  switch (statusClass) {
    case 'open':
      return openNextAction(finding, freshness, headSha, headRun, headRunIsLinked)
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
  const headRun = completedHeadRun(review, run, headSha)
  const headRunIsLinked = headRun !== undefined && headRun === run
  const status = findingLifecycleStatus(finding)
  const statusClass = findingStatusClass(finding)
  return {
    raised: { revision: finding.gitSha, freshness, runId: finding.reviewRunId, run },
    ...laterRunsFor(finding, run, review),
    headComparable: fullSha.test(headSha),
    headRun,
    headRunIsLinked,
    status,
    statusClass,
    nextAction: nextActionFor(finding, statusClass, status, freshness, headSha, headRun, headRunIsLinked),
  }
}
