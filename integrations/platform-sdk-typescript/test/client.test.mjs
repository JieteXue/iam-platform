import assert from 'node:assert/strict'
import { createServer } from 'node:http'
import { after, before, test } from 'node:test'
import { IamApiError, IamClient, ClientCredentialsTokenSource } from '../dist/index.js'

let server
let baseURL
let tokenCalls = 0
let checkCalls = 0

before(async () => {
  server = createServer((req, res) => {
    let body = ''
    req.on('data', (chunk) => (body += chunk))
    req.on('end', () => {
      if (req.url === '/token') {
        tokenCalls += 1
        res.setHeader('Content-Type', 'application/json')
        res.end(JSON.stringify({ access_token: 'token-ts', expires_in: 300 }))
        return
      }
      if (req.url === '/api/v1/authorization/check') {
        checkCalls += 1
        assert.equal(req.headers.authorization, 'Bearer token-ts')
        const input = JSON.parse(body)
        assert.equal(input.platform, 'teaching')
        res.setHeader('Content-Type', 'application/json')
        res.end(
          JSON.stringify({
            allowed: true,
            decision_id: 'd-ts',
            user_id: input.user_id,
            platform: input.platform,
            resource_type: '',
            resource_id: '',
            action: input.action,
            reason: 'matched',
            policy_version: 1,
            sources: [{ type: 'GROUP', binding_id: 'b', group_name: '研发人员', role_code: 'admin', role_name: '管理员', scope_type: 'GLOBAL' }],
          }),
        )
        return
      }
      if (req.url === '/api/v1/authorization/check-batch') {
        res.setHeader('Content-Type', 'application/json')
        res.end(JSON.stringify({ items: [] }))
        return
      }
      res.statusCode = 404
      res.end('not found')
    })
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  baseURL = `http://127.0.0.1:${server.address().port}`
})

after(() => server.close())

test('check with client credentials and token cache', async () => {
  const client = new IamClient({
    baseUrl: baseURL,
    tokenSource: new ClientCredentialsTokenSource({
      tokenUrl: `${baseURL}/token`,
      clientId: 'platform-a-api',
      clientSecret: 'secret',
    }),
  })
  const first = await client.check({
    user_id: 'user-1',
    platform: 'teaching',
    resource: { type: '', id: '' },
    action: 'course.view',
  })
  assert.equal(first.allowed, true)
  assert.equal(first.sources[0].group_name, '研发人员')

  await client.check({ user_id: 'user-1', platform: 'teaching', resource: { type: '', id: '' }, action: 'course.view' })
  assert.equal(tokenCalls, 1, 'token should be cached')
  assert.equal(checkCalls, 2)
})

test('api error is surfaced', async () => {
  const client = new IamClient({
    baseUrl: baseURL,
    tokenSource: { getToken: async () => 'x' },
    fetchImpl: async () =>
      new Response(JSON.stringify({ error: { code: 'forbidden', message: 'nope' } }), { status: 403 }),
  })
  await assert.rejects(
    () => client.check({ user_id: 'u', platform: 'p', resource: { type: '', id: '' }, action: 'a' }),
    (err) => err instanceof IamApiError && err.code === 'forbidden',
  )
})
