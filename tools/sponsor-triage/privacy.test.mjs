import { readFileSync } from 'node:fs'
import assert from 'node:assert/strict'

// Run with: node tools/sponsor-triage/privacy.test.mjs
const yaml = readFileSync(new URL('../../.github/workflows/sponsor-triage.yml', import.meta.url), 'utf8')
const script = yaml.split('          script: |\n')[1]
  .split('\n').map(line => line.slice(12)).join('\n')
const AsyncFunction = (async () => {}).constructor
const run = new AsyncFunction('context', 'process', 'core', 'getOctokit', 'github', 'fetch', script)

const sponsor = (privacyLevel, amount, type = 'User', login = 'fictional-user', oneTime = false) => ({
  privacyLevel, tier: { monthlyPriceInDollars: amount, isOneTime: oneTime },
  sponsorEntity: { __typename: type, login },
})
const privateUser = sponsor('PRIVATE', 1000)
const privateOrg = sponsor('PRIVATE', 1000, 'Organization', 'fictional-private-org')
const publicUser = sponsor('PUBLIC', 25)
const publicOrg = sponsor('PUBLIC', 500, 'Organization', 'fictional-public-org')
const oneTime = sponsor('PUBLIC', 1000, 'User', 'fictional-user', true)

async function simulate(nodes, dryRun = false, fail = '') {
  const log = [], writes = [], orgs = [], webhooks = []
  const core = { info: value => log.push(value), warning: value => log.push(value) }
  const context = {
    eventName: dryRun ? 'workflow_dispatch' : 'issues',
    repo: { owner: 'example', repo: 'example' },
    payload: { issue: { user: { login: 'fictional-user' }, number: 1, title: 'example issue', html_url: 'https://example.invalid/issue/1' } },
  }
  const sponsors = {
    graphql: async query => {
      assert.match(query, /includePrivate: false/)
      if (fail === 'graphql') throw Error('secret fictional-private-org $1000')
      return { viewer: { login: 'gav4you', sponsorshipsAsMaintainer: {
        nodes, pageInfo: { hasNextPage: false },
      } } }
    },
    rest: { orgs: { checkPublicMembershipForUser: async request => {
      orgs.push(request.org)
      if (fail === 'membership') throw Error('secret fictional-private-org $1000')
    } } },
  }
  const github = { rest: { issues: {
    createLabel: async request => writes.push(request.name),
    addLabels: async request => writes.push(...request.labels),
  } } }
  await run(context, { env: { SPONSORS_TOKEN: 'fake', DISCORD_WEBHOOK_URL: 'https://example.invalid', LOOKUP_LOGIN: 'fictional-user' } },
    core, () => sponsors, github, async (_url, input) => {
      webhooks.push(JSON.parse(input.body))
      return { ok: true }
    })
  return { log, writes, orgs, webhooks }
}

for (const dryRun of [false, true]) {
  const none = await simulate([], dryRun)
  assert.deepEqual(await simulate([privateUser], dryRun), none)
  assert.deepEqual(await simulate([privateOrg], dryRun), none)
  assert.deepEqual(await simulate([privateUser, privateOrg], dryRun), none)
  assert.deepEqual(await simulate([oneTime], dryRun), none)
  const publicOnly = await simulate([publicUser], dryRun)
  assert.deepEqual(await simulate([privateUser, publicUser, privateOrg], dryRun), publicOnly)
  assert.match(publicOnly.log.join(' '), /sponsor-priority/)
  assert.deepEqual(publicOnly.writes, dryRun ? [] : ['sponsor-priority', 'sponsor-priority'])
  assert.equal(publicOnly.webhooks.length, dryRun ? 0 : 1)
  const orgOnly = await simulate([publicOrg], dryRun)
  assert.deepEqual(await simulate([privateUser, privateOrg, publicOrg, publicUser], dryRun), orgOnly)
  assert.deepEqual(orgOnly.orgs, ['fictional-public-org'])
  assert.match(orgOnly.log.join(' '), /corporate-priority/)
}
for (const fail of ['graphql', 'membership']) {
  const result = await simulate([publicOrg, privateOrg], false, fail)
  assert.doesNotMatch(result.log.join(' '), /fictional-private-org|1000|secret/)
  assert.deepEqual(result.writes, [])
  assert.deepEqual(result.webhooks, [])
}
console.log('Sponsor triage privacy: synthetic cases passed.')
