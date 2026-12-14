// Playwright and the panel both discover Chromium through /json/version.
// Keep MCP tool discovery cheap. Only a CDP client needs a browser process.
import { spawn } from 'node:child_process';
import { readFile, rm } from 'node:fs/promises';
import { createServer } from 'node:http';
import { setTimeout as delay } from 'node:timers/promises';

const portFile = '/tmp/agentflow-browser/DevToolsActivePort';
let pending;

async function launch() {
  await rm(portFile, { force: true });
  const child = spawn('chromium', process.argv.slice(2), { stdio: 'ignore' });
  const current = pending;
  const reset = () => { if (pending === current) pending = undefined; };
  child.once('exit', reset);
  child.once('error', reset);
  // Chromium chooses a free loopback port. Return its real websocket URL so
  // screenshots and input travel directly between the client and Chromium.
  const deadline = Date.now() + 15000;
  while (Date.now() < deadline && child.exitCode === null && !child.signalCode && child.pid) {
    try {
      const [port] = (await readFile(portFile, 'utf8')).split('\n');
      if (/^\d+$/.test(port)) {
        const response = await fetch('http://127.0.0.1:' + port + '/json/version', {
          signal: AbortSignal.timeout(1000),
        });
        if (response.ok) return await response.json();
      }
    } catch { /* Chromium is still starting. */ }
    await delay(100);
  }
  if (child.pid && child.exitCode === null && !child.signalCode) child.kill();
  throw new Error('Chromium failed to start');
}

createServer(async (req, res) => {
  if (req.method !== 'GET' || !/^\/json\/version\/?$/.test(req.url)) {
    res.writeHead(404).end();
    return;
  }
  const current = pending ??= launch();
  try {
    const info = await current;
    res.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify(info));
  } catch (error) {
    if (pending === current) pending = undefined;
    console.error(error.message);
    res.writeHead(503).end('Chromium unavailable');
  }
}).listen(Number(process.env.AGENTFLOW_BROWSER_CDP_PORT || 9222), '127.0.0.1');
