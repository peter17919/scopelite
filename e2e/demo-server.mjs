// Tiny local target used to exercise scopelite's scanner and populate the demo UI.
// It is intentionally only reachable on loopback.
import http from 'node:http'

const server = http.createServer((req, res) => {
  const url = (req.url || '/').split('?')[0]
  res.setHeader('Server', 'nginx/1.25.0')
  res.setHeader('X-Powered-By', 'PHP/8.2')
  const send = (status, type, body) => {
    res.writeHead(status, { 'Content-Type': type })
    res.end(body)
  }
  if (url === '/') {
    return send(
      200,
      'text/html; charset=utf-8',
      '<!doctype html><html><head><title>Acme Intranet Portal</title></head><body><h1>Acme Intranet</h1><a href="/admin">Admin</a></body></html>',
    )
  }
  if (url === '/admin') {
    return send(200, 'text/html; charset=utf-8', '<html><head><title>Acme Admin Console</title></head><body>admin</body></html>')
  }
  if (url === '/.env') return send(403, 'text/plain', 'Forbidden')
  if (url === '/robots.txt') return send(200, 'text/plain', 'User-agent: *\nDisallow: /admin\n')
  if (url === '/health') return send(200, 'application/json', '{"status":"ok"}')
  if (url === '/login') return send(200, 'text/html; charset=utf-8', '<html><head><title>Acme Sign in</title></head><body>sign in</body></html>')
  return send(404, 'text/html; charset=utf-8', '<html><head><title>404 Not Found</title></head><body>not found</body></html>')
})
server.listen(8080, '127.0.0.1', () => console.log('demo target on http://127.0.0.1:8080'))
