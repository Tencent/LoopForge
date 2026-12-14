// Citation extraction, copying and streaming must agree on which text is code.
// A fence closes only on an otherwise empty line with a matching, long enough run.
function visitLines(raw: string, visit?: (line: string, code: boolean) => void) {
  let fence = "";
  for (const line of raw.split("\n")) {
    const marker = /^ {0,3}(`{3,}|~{3,})/.exec(line);
    if (fence) {
      visit?.(line, true);
      if (marker?.[1].startsWith(fence) && !line.slice(marker[0].length).trim()) {
        fence = "";
      }
      continue;
    }
    if (marker && (marker[1][0] === "~" || !line.slice(marker[0].length).includes("`"))) {
      fence = marker[1];
    }
    visit?.(line, !!fence);
  }
  return !!fence;
}

// Index the next equal-length backtick run once, including on unfinished input.
// A shorter run inside a matched span is literal. Unmatched ticks stay in prose.
function visitInline(line: string, span?: (start: number, end: number) => void) {
  if (!line.includes("`")) return false;
  const ticks = Array.from(line.matchAll(/`+/g));
  const next = new Map<number, number>();
  const close = new Int32Array(ticks.length);
  for (let i = ticks.length - 1; i >= 0; i--) {
    const size = ticks[i][0].length;
    close[i] = next.get(size) ?? -1;
    next.set(size, i);
  }
  let open = false;
  for (let i = 0; i < ticks.length; i++) {
    const end = close[i];
    if (end < 0) {
      open = true;
      continue;
    }
    span?.(ticks[i].index, ticks[end].index + ticks[end][0].length);
    i = end;
  }
  return open;
}

export function endsInCode(raw: string) {
  return visitLines(raw) || visitInline(raw.slice(raw.lastIndexOf("\n") + 1));
}

// Without a transform, extract prose only. With one, keep code byte-for-byte.
export function mapProse(raw: string, transform?: (text: string) => string) {
  const lines: string[] = [];
  visitLines(raw, (line, code) => {
    if (code) {
      if (transform) lines.push(line);
      return;
    }
    let start = 0;
    let result = "";
    visitInline(line, (from, to) => {
      const text = line.slice(start, from);
      result += transform ? transform(text) + line.slice(from, to) : text + " ";
      start = to;
    });
    const tail = line.slice(start);
    lines.push(result + (transform ? transform(tail) : tail));
  });
  return lines.join("\n");
}
