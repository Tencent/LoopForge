// Headless --json publishes committed messages. The live frame feed also
// carries provider reasoning while the attempt is still running.
export function apply(ctx) {
  let sessionId;
  let block;
  let text = '';
  let lastWrite = -Infinity;
  function flush() {
    if (!text) return;
    process.stdout.write(JSON.stringify({ type: 'thinking_delta', sessionId, block, text }) + '\n');
    text = '';
    lastWrite = Date.now();
  }

  ctx.on('agent/assistant-stream', ({ agent, frame }) => {
    if (agent.session.header.origin === 'subagent') return;
    if (frame.type !== 'chunk' || frame.chunk.type !== 'reasoning-delta') {
      flush();
      return;
    }
    const key = frame.attemptId + '/' + frame.chunk.index;
    if (key !== block) {
      flush();
      sessionId = agent.id;
      block = key;
      lastWrite = -Infinity;
    }
    text += frame.chunk.text;
    // Send the first delta immediately and coalesce fast tokens into updates.
    if (Date.now() - lastWrite >= 80) flush();
  });
}
