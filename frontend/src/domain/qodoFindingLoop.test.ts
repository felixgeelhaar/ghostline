import { describe, expect, it } from 'vitest'
import { findingReviewLoop } from './qodoFindingLoop'
import { QodoStructuredReviewSchema, type QodoManagedFinding, type QodoStructuredReview } from './qodoReviewSession'

const shaA = 'a'.repeat(40)
const shaB = 'b'.repeat(40)
const shaC = 'c'.repeat(40)

function reviewWith(finding: QodoManagedFinding, reviewRuns: QodoStructuredReview['reviewRuns']): QodoStructuredReview {
  return QodoStructuredReviewSchema.parse({ availability: 'available', source: 'Qodo', reviewSession: null, findings: [finding], reviewRuns })
}

describe('a Qodo finding review loop', () => {
  it('lists runs Qodo recorded after the finding run started, in start order, without linking them to the finding', () => {
    const finding = { id: 'f-1', title: 'Guard replay', attributionStatus: 'pending', gitSha: shaA, reviewRunId: 'run-1' }
    const review = reviewWith(finding, [
      { id: 'run-3', status: 'completed', commitSha: shaC, startedAt: '2026-11-12T11:00:00Z' },
      { id: 'run-1', status: 'completed', commitSha: shaA, startedAt: '2026-11-12T09:00:00Z' },
      { id: 'run-0', status: 'completed', commitSha: shaA, startedAt: '2026-11-12T08:00:00Z' },
      { id: 'run-2', status: 'failed', commitSha: shaB, startedAt: '2026-11-12T10:00:00Z' },
    ])

    const loop = findingReviewLoop(review.findings[0]!, review, shaC)

    expect(loop.raised).toEqual({ revision: shaA, freshness: 'stale', runId: 'run-1', run: review.reviewRuns[1] })
    expect(loop.laterRuns.map((run) => run.id)).toEqual(['run-2', 'run-3'])
    expect(loop.laterRunsClaim).toBe('listed')
    expect(loop.headRun?.id).toBe('run-3')
  })

  it('does not place runs in time when the finding run has no start time', () => {
    const finding = { id: 'f-1', title: 'Guard replay', attributionStatus: 'pending', gitSha: shaA, reviewRunId: 'run-1' }
    const review = reviewWith(finding, [
      { id: 'run-1', status: 'completed', commitSha: shaA },
      { id: 'run-2', status: 'completed', commitSha: shaB, startedAt: '2026-11-12T10:00:00Z' },
    ])

    const loop = findingReviewLoop(review.findings[0]!, review, shaB)

    expect(loop.laterRuns).toEqual([])
    expect(loop.laterRunsClaim).toBe('linked-run-time-missing')
  })

  it('does not place runs in time when Qodo linked no run to the finding', () => {
    const finding = { id: 'f-1', title: 'Guard replay', attributionStatus: 'pending', gitSha: shaA }
    const review = reviewWith(finding, [{ id: 'run-2', status: 'completed', commitSha: shaB, startedAt: '2026-11-12T10:00:00Z' }])

    const loop = findingReviewLoop(review.findings[0]!, review, shaB)

    expect(loop.raised).toEqual({ revision: shaA, freshness: 'stale', runId: undefined, run: undefined })
    expect(loop.laterRuns).toEqual([])
    expect(loop.laterRunsClaim).toBe('no-linked-run')
  })

  it('counts later candidate runs without a start time instead of ordering them', () => {
    const finding = { id: 'f-1', title: 'Guard replay', attributionStatus: 'pending', gitSha: shaA, reviewRunId: 'run-1' }
    const review = reviewWith(finding, [
      { id: 'run-1', status: 'completed', commitSha: shaA, startedAt: '2026-11-12T09:00:00Z' },
      { id: 'run-x', status: 'completed', commitSha: shaB },
      { id: 'run-y', status: 'completed', commitSha: shaB, startedAt: 'yesterday' },
    ])

    const loop = findingReviewLoop(review.findings[0]!, review, shaB)

    expect(loop.laterRuns).toEqual([])
    expect(loop.unplacedRunCount).toBe(2)
    expect(loop.laterRunsClaim).toBe('none-later-among-timed')
  })

  it('claims no later run only when every other run could be placed', () => {
    const finding = { id: 'f-1', title: 'Guard replay', attributionStatus: 'pending', gitSha: shaA, reviewRunId: 'run-1' }
    const review = reviewWith(finding, [
      { id: 'run-1', status: 'completed', commitSha: shaA, startedAt: '2026-11-12T09:00:00Z' },
      { id: 'run-0', status: 'completed', commitSha: shaA, startedAt: '2026-11-12T08:00:00Z' },
    ])

    expect(findingReviewLoop(review.findings[0]!, review, shaB).laterRunsClaim).toBe('none-later')
  })

  it('keeps a recorded run link whose run details Qodo did not return', () => {
    const finding = { id: 'f-1', title: 'Guard replay', attributionStatus: 'pending', gitSha: shaA, reviewRunId: 'run-gone' }
    const review = reviewWith(finding, [{ id: 'run-2', status: 'completed', commitSha: shaB, startedAt: '2026-11-12T10:00:00Z' }])

    const loop = findingReviewLoop(review.findings[0]!, review, shaB)

    expect(loop.raised.runId).toBe('run-gone')
    expect(loop.laterRuns).toEqual([])
    expect(loop.laterRunsClaim).toBe('linked-run-details-missing')
  })

  it('keeps the link when the finding run itself completed on the head', () => {
    const finding = { id: 'f-1', title: 'Guard replay', attributionStatus: 'pending', gitSha: shaA, reviewRunId: 'run-h' }
    const review = reviewWith(finding, [
      { id: 'run-other', status: 'completed', commitSha: shaB, startedAt: '2026-11-12T08:00:00Z' },
      { id: 'run-h', status: 'completed', commitSha: shaB, startedAt: '2026-11-12T09:00:00Z' },
    ])

    const loop = findingReviewLoop(review.findings[0]!, review, shaB)

    expect(loop.headRun?.id).toBe('run-h')
    expect(loop.headRunIsLinked).toBe(true)
    expect(loop.nextAction).toContain('Qodo linked this finding to run run-h, which completed on the head, and still reports it open')
    expect(loop.nextAction).not.toContain('did not link')
  })

  it('never takes the run revision as the finding revision', () => {
    const finding = { id: 'f-1', title: 'Guard replay', attributionStatus: 'pending', reviewRunId: 'run-1' }
    const review = reviewWith(finding, [{ id: 'run-1', status: 'completed', commitSha: shaB, startedAt: '2026-11-12T09:00:00Z' }])

    const loop = findingReviewLoop(review.findings[0]!, review, shaB)

    expect(loop.raised.revision).toBeUndefined()
    expect(loop.raised.freshness).toBe('missing')
    expect(loop.nextAction).toContain('Confirm which revision')
  })

  it('only names a head run that Qodo reports completed on the imported head', () => {
    const finding = { id: 'f-1', title: 'Guard replay', attributionStatus: 'pending', gitSha: shaA, reviewRunId: 'run-1' }
    const review = reviewWith(finding, [
      { id: 'run-1', status: 'completed', commitSha: shaA, startedAt: '2026-11-12T09:00:00Z' },
      { id: 'run-2', status: 'running', commitSha: shaB, startedAt: '2026-11-12T10:00:00Z' },
    ])

    expect(findingReviewLoop(review.findings[0]!, review, shaB).headRun).toBeUndefined()
    expect(findingReviewLoop(review.findings[0]!, review, shaB).headComparable).toBe(true)
    expect(findingReviewLoop(review.findings[0]!, review, 'not-a-sha')).toMatchObject({ headRun: undefined, headComparable: false })
  })

  it.each([
    { name: 'open on the head', finding: { attributionStatus: 'pending', gitSha: shaB }, runs: [], statusClass: 'open', next: 'Fix it in code or dismiss it in Qodo with a reason, then ask Qodo to review the new head.' },
    { name: 'open on an older revision with no completed head run', finding: { attributionStatus: 'not_implemented', gitSha: shaA }, runs: [], statusClass: 'open', next: 'Check whether it still applies at the head b' },
    { name: 'open on an older revision after a completed head run', finding: { attributionStatus: 'partial_implementation', gitSha: shaA }, runs: [{ id: 'run-h', status: 'completed', commitSha: shaB }], statusClass: 'open', next: 'Qodo completed run run-h on the head, but did not link that run to this finding' },
    { name: 'implemented', finding: { attributionStatus: 'implemented', gitSha: shaA }, runs: [], statusClass: 'implemented', next: 'Qodo marks it implemented. That is Qodo’s attribution, not a verified fix' },
    { name: 'dismissed with a reason', finding: { attributionStatus: 'dismissed', gitSha: shaA, resolutionReason: 'false positive' }, runs: [], statusClass: 'dismissed', next: 'Qodo marks it dismissed: “false positive”.' },
    { name: 'outdated', finding: { attributionStatus: 'outdated', gitSha: shaA }, runs: [], statusClass: 'closed', next: 'Qodo marks it outdated.' },
    { name: 'unclassified', finding: { attributionStatus: 'mystery', gitSha: shaB }, runs: [], statusClass: 'unclassified', next: 'Qodo returned no recognized status' },
    { name: 'unspecified', finding: { gitSha: shaB }, runs: [], statusClass: 'unclassified', next: 'Qodo returned no recognized status' },
  ])('names the next action for a finding that is $name', ({ finding, runs, statusClass, next }) => {
    const review = reviewWith({ id: 'f-1', title: 'Guard replay', ...finding }, runs)

    const loop = findingReviewLoop(review.findings[0]!, review, shaB)

    expect(loop.statusClass).toBe(statusClass)
    expect(loop.nextAction).toContain(next)
  })
})
