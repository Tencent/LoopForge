// Headless --json publishes committed messages. The live frame feed also
// carries provider reasoning while the attempt is still running.
export function apply(ctx) {
  let sessionId;
  let block;
  let attemptId;
  let text = '';
  let lastWrite = -Infinity;
  let timer;
  function flush() {
    clearTimeout(timer);
    timer = undefined;
    if (!text) return;
    process.stdout.write(JSON.stringify({ type: 'thinking_delta', sessionId, block, text }) + '\n');
    text = '';
    lastWrite = Date.now();
  }

  ctx.on('agent/assistant-stream', ({ agent, frame }) => {
    if (agent.session.header.origin === 'subagent') return;
    if (frame.type === 'end' && frame.attemptId === attemptId && agent.id === sessionId) {
      // The live feed is append-only. Identify fragments of a request that
      // never became an assistant message before another request can start.
      if (frame.outcome.kind === 'abandoned' || frame.outcome.eventType === 'assistant/attempt') {
        text += '\n\n[此尝试未完成，以上思考未用于最终回复。]\n\n';
      }
      flush();
      attemptId = undefined;
      block = undefined;
      return;
    }
    if (frame.type !== 'chunk' || frame.chunk.type !== 'reasoning-delta') {
      flush();
      return;
    }
    const key = frame.attemptId + '/' + frame.chunk.index;
    if (key !== block) {
      flush();
      sessionId = agent.id;
      attemptId = frame.attemptId;
      block = key;
      lastWrite = -Infinity;
    }
    text += frame.chunk.text;
    // Send the first delta immediately and coalesce fast tokens into updates.
    const remaining = 80 - (Date.now() - lastWrite);
    if (remaining <= 0) flush();
    else if (timer === undefined) timer = setTimeout(flush, remaining);
  });
}
