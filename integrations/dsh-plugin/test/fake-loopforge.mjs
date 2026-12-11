import { createServer } from 'node:http'

const STATUS = Symbol('status')
/** A non-200 answer from the fake. */
export const reply = (status, body) => ({ [STATUS]: true, status, body })

/**
 * A LoopForge stand-in answering the routes the plugin uses, with payload
 * shapes measured against a live LoopForge (interface contract v1.1).
 * `routes` maps "METHOD /path" to handlers; unknown routes answer 404.
 */
export async function fakeLoopForge(routes, { token = 'afp_test' } = {}) {
  const calls = []
  const server = createServer(async (request, response) => {
    const url = new URL(request.url, 'http://fake')
    let body = ''
    for await (const chunk of request) body += chunk
    const call = { method: request.method, path: url.pathname, query: Object.fromEntries(url.searchParams), headers: request.headers, body: body ? ((request.headers['content-type'] ?? '').includes('json') ? JSON.parse(body) : body) : undefined }
    calls.push(call)
    if (request.headers.authorization !== `Bearer ${token}`) {
      response.writeHead(401, { 'content-type': 'application/json' }).end(JSON.stringify({ error: 'unauthorized' }))
      return
    }
    const key = Object.keys(routes).find(pattern => {
      const [method, path] = pattern.split(' ')
      return method === request.method && new RegExp(`^${path.replace(/\{[^}]+\}/gu, '[^/]+')}$`, 'u').test(url.pathname)
    })
    if (!key) {
      response.writeHead(404, { 'content-type': 'application/json' }).end(JSON.stringify({ error: 'not found' }))
      return
    }
    const result = await routes[key](call, response)
    if (response.writableEnded) return
    if (result === undefined) {
      response.writeHead(404, { 'content-type': 'application/json' }).end(JSON.stringify({ error: 'not found' }))
      return
    }
    const [status, payload] = result?.[STATUS] ? [result.status, result.body] : [200, result]
    response.writeHead(status, { 'content-type': 'application/json' }).end(JSON.stringify(payload))
  })
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()
  return { url: `http://127.0.0.1:${port}`, calls, close: () => new Promise(resolve => server.close(resolve)) }
}

/** Writes an SSE stream of generation frames, the way LoopForge sends them. */
export function sse(response, frames, { delayMs = 5 } = {}) {
  response.writeHead(200, { 'content-type': 'text/event-stream' })
  return (async () => {
    for (const frame of frames) {
      response.write(`event: generation\ndata: ${JSON.stringify(frame)}\n\n`)
      await new Promise(resolve => setTimeout(resolve, delayMs))
    }
    response.end()
  })()
}

export const settingsFor = (url, extra = {}) => ({
  baseUrl: url, studioUrl: url, token: 'afp_test', tokenRef: 'LOOPFORGE_TOKEN', runnerId: '', projectId: '', approvalMode: '',
  timeoutMs: 2000, chatTimeoutMs: 5000, ...extra,
})
