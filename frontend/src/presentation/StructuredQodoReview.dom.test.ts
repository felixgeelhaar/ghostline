// @vitest-environment happy-dom
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { createApp, nextTick } from 'vue'
import { afterEach, describe, expect, it, onTestFinished } from 'vitest'
import StructuredQodoReview from './StructuredQodoReview.vue'
import type { QodoStructuredReview } from '../domain/qodoReviewSession'

const reviewedSha = 'a'.repeat(40)
const currentSha = 'b'.repeat(40)
const review: QodoStructuredReview = {
  availability: 'available',
  source: 'Qodo Agentic Toolbox · get-pr-review-findings',
  reviewSession: { status: 'completed', commitSha: reviewedSha },
  findings: [{ id: 'finding-17', title: 'Handle replay safely', status: 'implemented', gitSha: reviewedSha, reviewRunId: 'run-2', filePath: 'backend/replay.go', startLine: 19, side: 'RIGHT', evidence: { explanation: 'The reviewer cited this branch.', citations: [{ sourceType: 'code', source: 'https://github.com/acme/payments/blob/main/backend/replay.go#L19', text: 'apply(request)', context: 'inside the replay handler' }] } }],
  reviewRuns: [{ id: 'run-2', status: 'completed', commitSha: currentSha }],
}

let app: ReturnType<typeof createApp> | undefined
let host: HTMLDivElement | undefined

afterEach(() => {
  app?.unmount()
  app = undefined
  host?.remove()
  host = undefined
})

describe('structured Qodo review presentation', () => {
  it('does not create revision links from an invalid pull request URL', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review,
      pullRequestUrl: 'https://github.com.evil.test/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.querySelectorAll('a[href*="/commit/"]')).toHaveLength(0)
    expect(host.textContent).toContain('source link unavailable')
  })

  it('keeps Qodo statuses source-attributed and warns when reviewed revision is stale', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review,
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('OBSERVED · Qodo Agentic Toolbox · get-pr-review-findings')
    expect(host.textContent).toContain('DOES NOT MATCH PR HEAD')
    expect(host.textContent).toContain('Review session is stale.')
    expect(host.textContent).toContain('QODO FINDING finding-17 · QODO STATUS implemented')
    expect(host.textContent).toContain('QODO-LINKED REVIEW RUN run-2 · completed')
    expect(host.textContent).toContain('QODO EVIDENCE · The reviewer cited this branch.')
    expect(host.textContent).toContain('inside the replay handler')
    expect(host.textContent).toContain('does not independently verify that a finding was fixed')
    expect(host.querySelector<HTMLAnchorElement>('a[href*="/commit/"]')?.href).toBe(`https://github.com/acme/payments/commit/${reviewedSha}`)
    expect(host.querySelector<HTMLAnchorElement>('a[href*="/blob/main/"]')?.href).toBe('https://github.com/acme/payments/blob/main/backend/replay.go#L19')
    expect(host.querySelector('.qodo-attention')?.textContent).toContain('Review needs a refresh')
    expect(host.querySelector('.qodo-attention')?.textContent).toContain(reviewedSha.slice(0, 7))
    expect(host.querySelector('.qodo-attention')?.textContent).toContain(currentSha.slice(0, 7))
  })

  it('keeps recorded review-run statuses uppercase', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review,
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('COMPLETED · run-2')
  })

  it('shows review runs even when Qodo omitted their status', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: { ...review, reviewRuns: [{ id: 'run-no-status', commitSha: currentSha }] },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('STATUS NOT RETURNED · run-no-status')
  })

  it('treats a whitespace-only source status as missing in both run views', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        findings: [{ ...review.findings[0]!, reviewRunId: 'run-blank-status' }],
        reviewRuns: [{ id: 'run-blank-status', status: ' ', commitSha: currentSha }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('QODO-LINKED REVIEW RUN run-blank-status · STATUS NOT RETURNED')
    expect(host.textContent).toContain('STATUS NOT RETURNED · run-blank-status')
  })

  it('links only HTTPS citations from the imported GitHub repository', async () => {
    const javascriptSource = 'javascript:alert(1)'
    const httpSource = 'http://example.com/review'
    const httpsSource = 'https://github.com/acme/payments/blob/main/review.md'
    const otherRepoSource = 'https://github.com/other/repo/blob/main/review.md'
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        findings: [{
          ...review.findings[0]!,
          evidence: {
            citations: [
              { sourceType: 'code', source: javascriptSource },
              { sourceType: 'code', source: httpSource },
              { sourceType: 'code', source: httpsSource },
              { sourceType: 'code', source: otherRepoSource },
            ],
          },
        }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.querySelector(`a[href="${javascriptSource}"]`)).toBeNull()
    expect(host.querySelector(`a[href="${httpSource}"]`)).toBeNull()
    expect(host.querySelector(`a[href="${httpsSource}"]`)?.getAttribute('href')).toBe(httpsSource)
    expect(host.querySelector(`a[href="${otherRepoSource}"]`)).toBeNull()
    expect(host.textContent).toContain(javascriptSource)
    expect(host.textContent).toContain(httpSource)
    expect(host.textContent).toContain(otherRepoSource)
  })

  it('surfaces malformed companion blocks without replacing review guidance', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: { ...review, warnings: ['An additional response block could not be interpreted.'] },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('Qodo response may be incomplete')
    expect(host.textContent).toContain('An additional response block could not be interpreted.')
    expect(host.textContent).toContain('Retry the structured Qodo review')
    expect(host.querySelector('[role="alert"]')?.textContent).toContain('Partial Qodo response.')
  })

  it('summarizes Qodo reported open findings as the next inspection step', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{ id: 'finding-open', title: 'Validate idempotency', status: 'open', gitSha: currentSha }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    const summary = host.querySelector('.qodo-attention')
    expect(summary?.textContent).toContain('1 finding reported open')
    expect(summary?.textContent).toContain('Inspect the open findings below')
    expect(summary?.getAttribute('role')).toBe('status')
    expect(host.textContent).toContain('QODO FINDING finding-open · QODO STATUS open')
  })

  it('shows the Qodo attribution status when the legacy finding status is missing', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{ id: 'finding-pending', title: 'Validate retry key', attributionStatus: 'pending', gitSha: currentSha }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.querySelector('.qodo-attention')?.textContent).toContain('1 finding reported open')
    expect(host.textContent).toContain('QODO FINDING finding-pending · QODO STATUS pending')
    expect(host.textContent).not.toContain('REPORTED NO STATUS')
  })

  it('shows both raw statuses when attribution is not a lifecycle status', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{ id: 'finding-attributed', title: 'Guard retries', attributionStatus: 'attributed', status: 'implemented', gitSha: currentSha }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('QODO STATUS implemented · ATTRIBUTION attributed · LEGACY STATUS implemented')
    expect(host.querySelector('.qodo-attention')?.textContent).toContain('Qodo marks 1 finding implemented')
  })

  it('keeps open finding urgency visible when the review is stale', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: reviewedSha },
        findings: [
          { id: 'finding-open-1', title: 'Validate replay key', status: 'open', gitSha: reviewedSha },
          { id: 'finding-open-2', title: 'Bound retry count', status: 'open', gitSha: reviewedSha },
        ],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    const summary = host.querySelector('.qodo-attention')
    expect(summary?.textContent).toContain('Qodo reports 2 findings as open')
    expect(summary?.textContent).toContain('Inspect the 2 Qodo-reported open findings below')
    expect(summary?.textContent).toContain('current PR head')
    expect(host.textContent).toContain('Review session is stale.')
  })

  it('shows open finding urgency while Qodo is still reviewing the current head', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'running', commitSha: currentSha },
        findings: [{ id: 'finding-running', title: 'Validate retry key', status: 'open', gitSha: currentSha }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    const summary = host.querySelector('.qodo-attention')
    expect(summary?.textContent).toContain('Qodo review is still running')
    expect(summary?.textContent).toContain('Qodo reports 1 finding as open')
    expect(summary?.textContent).toContain('Inspect the 1 Qodo-reported open finding below')
    expect(summary?.textContent.toLowerCase()).toContain('wait for the qodo session to complete')
  })

  it('does not call a session stale when Qodo omitted its reviewed revision', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: { ...review, reviewSession: { status: 'completed' } },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('REVISION UNKNOWN')
    expect(host.textContent).toContain('Review freshness is unknown.')
    expect(host.textContent).toContain('Qodo did not return the reviewed commit SHA, so Ghostline cannot compare this session with the imported PR head.')
    expect(host.textContent).not.toContain('Ghostline cannot compare this session with a known pull request head revision.')
    expect(host.textContent).not.toContain('Review evidence is stale.')
  })

  it('explains unknown freshness when the imported pull request head is unavailable', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review,
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: '',
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('REVISION UNKNOWN')
    expect(host.textContent).toContain('Ghostline cannot compare this session with a known pull request head revision.')
    expect(host.textContent).not.toContain('Qodo did not return a reviewed commit SHA')
    expect(host.textContent).not.toContain('Review evidence is stale.')
  })

  it('keeps source findings visible when Qodo returned no session metadata', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: { ...review, reviewSession: null },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('No review session returned.')
    expect(host.textContent).toContain('QODO FINDING finding-17 · QODO STATUS implemented')
    expect(host.textContent).toContain('QODO-LINKED REVIEW RUN run-2 · completed')
  })

  it('warns when a finding revision is older even without session metadata', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: null,
        findings: [{ id: 'finding-old', title: 'Guard replay', status: 'open', gitSha: reviewedSha }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('Finding revision does not match the imported PR head.')
    expect(host.textContent).toContain(reviewedSha.slice(0, 7))
    expect(host.textContent).toContain(currentSha.slice(0, 7))
  })

  it('marks a closed finding with an old revision as requiring inspection', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{ id: 'finding-old-closed', title: 'Guard replay', status: 'implemented', gitSha: reviewedSha }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.querySelector('.qodo-attention')?.textContent).toContain('Finding revision needs review')
    expect(host.textContent).toContain('Finding revision does not match the imported PR head.')
  })

  it('shows the effective lifecycle beside conflicting source status fields', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{ id: 'finding-conflict', title: 'Guard replay', attributionStatus: 'pending', status: 'implemented', gitSha: currentSha }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('QODO STATUS pending · ATTRIBUTION pending · LEGACY STATUS implemented')
    expect(host.querySelector('.qodo-attention')?.textContent).toContain('1 finding reported open')
  })

  it('renders citation metadata that contains source-specific location evidence', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{
          id: 'finding-metadata', title: 'Guard replay', status: 'open', gitSha: currentSha,
          evidence: { citations: [{ sourceType: 'code', source: 'backend/replay.go', metadata: { line: 19, symbol: 'applyReplay' } }] },
        }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('CITATION METADATA · {"line":19,"symbol":"applyReplay"}')
  })

  it('separates a citation source type from its source and sizes evidence like the surrounding finding', async () => {
    // Vitest runs from the frontend package directory; load the real stylesheet.
    const style = document.createElement('style')
    style.textContent = readFileSync(join(process.cwd(), 'src/presentation/style.css'), 'utf8')
    document.head.append(style)
    onTestFinished(() => style.remove())
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{
          id: 'finding-citation', title: 'Guard replay', status: 'open', gitSha: currentSha, description: 'Replay is unguarded.',
          evidence: { explanation: 'The handler applies the request twice.', citations: [{ sourceType: 'pr_branch_file', source: 'backend/replay.go[19-21]', text: 'apply(request)' }] },
        }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    const evidence = host.querySelector<HTMLElement>('.qodo-finding-evidence')
    expect(evidence?.querySelector('li')?.textContent).toContain('pr_branch_file · backend/replay.go[19-21]')
    const description = host.querySelector<HTMLElement>('.finding-description')
    const explanation = evidence?.querySelector<HTMLElement>('p')
    expect(description && explanation).toBeTruthy()
    expect(getComputedStyle(explanation!).fontSize).toBe(getComputedStyle(description!).fontSize)
    const quote = evidence?.querySelector<HTMLElement>('blockquote')
    expect(getComputedStyle(quote!).whiteSpace).toBe('pre-wrap')
  })

  it('shows no source separator when Qodo returns a citation without a source', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{
          id: 'finding-no-source', title: 'Guard replay', status: 'open', gitSha: currentSha,
          evidence: { citations: [{ sourceType: 'pr_branch_file', context: 'inside the replay handler' }] },
        }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.querySelector('.qodo-finding-evidence li')?.textContent?.trim()).toBe('pr_branch_file · inside the replay handler')
  })

  it('renders the code excerpt Qodo attached to a finding', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{ id: 'finding-code', title: 'Guard replay', gitSha: currentSha, codeSnippet: 'if replayed {\n  return nil\n}' }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.querySelector('.qodo-code-snippet')?.textContent).toBe('if replayed {\n  return nil\n}')
  })

  it('describes an empty stale review response without calling it current', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: { ...review, reviewSession: { status: 'completed', commitSha: reviewedSha }, findings: [] },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('Qodo returned no findings in this response.')
    expect(host.textContent).toContain('This review session does not match the imported PR head.')
    expect(host.textContent).not.toContain('Qodo returned no current findings')
  })

  it('keeps an individually current finding distinct from its stale review session', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: reviewedSha },
        findings: [{ id: 'finding-current', title: 'Guard replay', status: 'open', gitSha: currentSha }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('Review session is stale.')
    expect(host.textContent).toContain('RAISED ON')
    expect(host.textContent).not.toContain('these findings do not describe the current head')
  })

  it('labels each finding revision as current, stale, missing, or unknown against the PR head', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [
          { id: 'finding-current', title: 'Guard replay', status: 'open', gitSha: currentSha },
          { id: 'finding-stale', title: 'Retry limit', status: 'open', gitSha: reviewedSha },
          { id: 'finding-missing', title: 'Log redaction', status: 'open', reviewRunId: 'run-2' },
        ],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    const labels = [...host.querySelectorAll('.qodo-managed-findings > li')].map((item) => item.querySelector('.finding-revision-state')?.textContent?.trim())
    expect(labels).toEqual([
      'FINDING REVISION MATCHES PR HEAD',
      'FINDING REVISION DOES NOT MATCH PR HEAD',
      'FINDING REVISION MISSING',
    ])
  })

  it('labels a finding revision as unknown when the imported PR head is unavailable', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        findings: [
          { id: 'finding-raised', title: 'Guard replay', status: 'open', gitSha: reviewedSha },
          { id: 'finding-missing', title: 'Log redaction', status: 'open' },
        ],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: '',
    })
    app.mount(host)
    await nextTick()

    const labels = [...host.querySelectorAll('.qodo-managed-findings > li')].map((item) => item.querySelector('.finding-revision-state')?.textContent?.trim())
    expect(labels).toEqual([
      'PR HEAD UNKNOWN · FINDING REVISION CANNOT BE COMPARED',
      'FINDING REVISION MISSING',
    ])
  })

  it('keeps missing finding revision visible when its linked run matches the PR head', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{ id: 'finding-no-sha-closed', title: 'Guard replay', status: 'implemented', reviewRunId: 'run-2' }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.querySelector('.qodo-attention')?.textContent).toContain('Finding revision missing')
    expect(host.querySelector('.qodo-attention')?.textContent).toContain('1 finding has no finding-specific revision')
    expect(host.textContent).toContain('QODO DID NOT RETURN A FINDING-SPECIFIC REVISION · LINKED RUN REVISION')
  })

  it('states when Qodo omitted a finding revision, even if a linked run has one', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{ id: 'finding-no-sha', title: 'Guard replay', status: 'open', reviewRunId: 'run-2' }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('QODO DID NOT RETURN A FINDING-SPECIFIC REVISION')
    expect(host.textContent).toContain(`QODO DID NOT RETURN A FINDING-SPECIFIC REVISION · LINKED RUN REVISION ${currentSha.slice(0, 7)}`)
  })

  it('states when neither a finding nor its linked run has a revision', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: null,
        findings: [{ id: 'finding-no-sha', title: 'Guard replay', status: 'open', reviewRunId: 'run-no-sha' }],
        reviewRuns: [{ id: 'run-no-sha', status: 'completed' }],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('QODO DID NOT RETURN A FINDING-SPECIFIC REVISION')
    expect(host.textContent).toContain('LINKED RUN REVISION NOT RETURNED')
  })

  it('preserves a finding linked run ID when the run details are missing', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        ...review,
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [{ id: 'finding-run-missing', title: 'Guard replay', status: 'open', reviewRunId: 'run-not-returned' }],
        reviewRuns: [],
      },
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    expect(host.textContent).toContain('QODO REPORTED LINKED REVIEW RUN run-not-returned · DETAILS NOT RETURNED')
    expect(host.textContent).not.toContain('NO REVIEW-RUN LINK RETURNED FOR THIS FINDING')
  })
})

describe('structured Qodo finding review loop', () => {
  it('shows the later runs Qodo recorded, whether the head was reviewed, and the next action per finding', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        availability: 'available',
        source: 'Qodo',
        reviewSession: { status: 'completed', commitSha: currentSha },
        findings: [
          { id: 'finding-open', title: 'Bound retries', attributionStatus: 'pending', gitSha: reviewedSha, reviewRunId: 'run-1' },
          { id: 'finding-done', title: 'Escape output', attributionStatus: 'implemented', gitSha: reviewedSha },
        ],
        reviewRuns: [
          { id: 'run-2', status: 'completed', commitSha: currentSha, startedAt: '2026-11-12T10:00:00Z' },
          { id: 'run-1', status: 'completed', commitSha: reviewedSha, startedAt: '2026-11-12T09:00:00Z' },
        ],
      } satisfies QodoStructuredReview,
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    const openLoop = host.querySelector('[aria-label="Qodo review loop for finding finding-open"]')?.textContent ?? ''
    expect(openLoop).toContain(`LATER QODO RUN run-2 · COMPLETED · REVISION ${currentSha.slice(0, 7)} · QODO DID NOT LINK IT TO THIS FINDING`)
    expect(openLoop).toContain('QODO COMPLETED RUN run-2 ON THE PR HEAD')
    expect(openLoop).toContain('NOW · QODO STATUS PENDING')
    expect(openLoop).toContain('NEXT Qodo completed run run-2 on the head, but did not link that run to this finding')

    const doneLoop = host.querySelector('[aria-label="Qodo review loop for finding finding-done"]')?.textContent ?? ''
    expect(doneLoop).toContain('NO LINKED RUN · LATER RUNS CANNOT BE PLACED')
    expect(doneLoop).toContain('not a verified fix')
  })
})

describe('structured Qodo finding review loop with unplaced runs', () => {
  it('does not claim no later run when a run without a start time could be later', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        availability: 'available', source: 'Qodo', reviewSession: null,
        findings: [{ id: 'finding-open', title: 'Bound retries', attributionStatus: 'pending', gitSha: reviewedSha, reviewRunId: 'run-1' }],
        reviewRuns: [
          { id: 'run-1', status: 'completed', commitSha: reviewedSha, startedAt: '2026-11-12T09:00:00Z' },
          { id: 'run-x', status: 'completed', commitSha: currentSha },
        ],
      } satisfies QodoStructuredReview,
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: currentSha,
    })
    app.mount(host)
    await nextTick()

    const loop = host.querySelector('[aria-label="Qodo review loop for finding finding-open"]')?.textContent ?? ''
    expect(loop).not.toContain('QODO RECORDED NO LATER RUN')
    expect(loop).toContain('NO LATER RUN WITH A START TIME')
    expect(loop).toContain('1 OTHER RUN WITHOUT A START TIME · NOT PLACED')
  })
})

describe('structured Qodo finding review loop without a comparable head', () => {
  it('does not claim the head has no completed run when the head is not a full SHA', async () => {
    host = document.createElement('div')
    document.body.append(host)
    app = createApp(StructuredQodoReview, {
      review: {
        availability: 'available', source: 'Qodo', reviewSession: null,
        findings: [{ id: 'finding-open', title: 'Bound retries', attributionStatus: 'pending', gitSha: reviewedSha }],
        reviewRuns: [],
      } satisfies QodoStructuredReview,
      pullRequestUrl: 'https://github.com/acme/payments/pull/42',
      headSha: 'abc1234',
    })
    app.mount(host)
    await nextTick()

    const loop = host.querySelector('[aria-label="Qodo review loop for finding finding-open"]')?.textContent ?? ''
    expect(loop).not.toContain('NO COMPLETED QODO RUN RECORDED ON THE PR HEAD')
    expect(loop).toContain('PR HEAD UNKNOWN · RUNS CANNOT BE COMPARED WITH IT')
  })
})
