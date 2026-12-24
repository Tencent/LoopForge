// Target review gets a complete inventory separately from its paged patch.
// Legacy recorded diffs have no inventory and do not detect renames.

// The section after @@ is copied from the file, so it can end with \r.
const REVIEW_DIFF_HUNK = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@ ?([^\n]*?)\r?$/;
// When the whole diff has at most REVIEW_DIFF_OPEN_TOTAL lines every file is
// expanded. Larger diffs expand the first files that stay within the limits.
const REVIEW_DIFF_OPEN_FILES = 10;
const REVIEW_DIFF_OPEN_LINES = 300;
const REVIEW_DIFF_OPEN_TOTAL = 1500;
const REVIEW_DIFF_ESCAPES = {n: 10, t: 9, r: 13, b: 8, f: 12, v: 11, a: 7, '"': 34, '\\': 92};
// Word highlighting compares a run of removed lines with the added lines that
// follow it. The LCS table is capped per run and per diff so a large rewrite
// keeps plain whole-line colors instead of stalling the dialog.
const REVIEW_DIFF_WORD_CELLS = 250000;
const REVIEW_DIFF_WORD_BUDGET = 4000000;
// Keep embedded carriage returns distinct from ordinary whitespace.
const REVIEW_DIFF_TOKEN = /\r|[\u3400-\u9fff\uf900-\ufaff]|[A-Za-z0-9_$]+|[^\S\r]+|[^\sA-Za-z0-9_$\u3400-\u9fff\uf900-\ufaff]/gu;

// Git quotes paths with special or non-ASCII bytes ("a/\346\226\207.md").
function reviewDiffUnquote(raw) {
  const text = String(raw || '').trim();
  if (text.length < 2 || !text.startsWith('"') || !text.endsWith('"')) return text;
  const encoder = new TextEncoder();
  const bytes = [];
  const body = text.slice(1, -1);
  for (let i = 0; i < body.length; i++) {
    const ch = body[i];
    if (ch !== '\\') {
      for (const byte of encoder.encode(ch)) bytes.push(byte);
      continue;
    }
    const next = body[i + 1];
    if (/[0-7]/.test(next || '')) {
      const oct = body.slice(i + 1, i + 4).match(/^[0-7]{1,3}/)[0];
      bytes.push(parseInt(oct, 8));
      i += oct.length;
    } else if (next !== undefined) {
      bytes.push(Object.hasOwn(REVIEW_DIFF_ESCAPES, next) ? REVIEW_DIFF_ESCAPES[next] : next.charCodeAt(0));
      i++;
    }
  }
  return new TextDecoder().decode(new Uint8Array(bytes));
}

function reviewDiffPath(raw) {
  const path = reviewDiffUnquote(raw);
  if (path === '/dev/null') return '';
  return path.replace(/^[ab]\//, '');
}

// parseReviewDiff splits a unified diff into files and hunks. It returns null
// when the text does not look like `git diff` output. Hunk line counts decide
// where a hunk ends, so a removed line that reads "-- x" is not a file header.
// The --- and +++ lines carry the exact path; the diff --git line is only a
// fallback because a path with spaces cannot always be split from it.
function parseReviewDiff(text) {
  // git separates lines with \n; a \r left in a line belongs to the file content.
  const lines = String(text || '').split('\n');
  const files = [];
  let file = null;
  let hunk = null;
  let oldLeft = 0;
  let newLeft = 0;
  let oldNo = 0;
  let newNo = 0;
  for (const line of lines) {
    if (hunk && line.startsWith('\\')) {
      const previous = hunk.lines.at(-1);
      if (previous) previous.noNewline = true;
      hunk.lines.push({kind: 'meta', oldNo: '', newNo: '', text: line.slice(2)});
      continue;
    }
    if (hunk && (oldLeft > 0 || newLeft > 0)) {
      const sign = line[0];
      if (sign === '+' || sign === '-' || sign === ' ' || line === '') {
        const content = line.slice(1);
        if (sign === '+') {
          hunk.lines.push({kind: 'add', oldNo: '', newNo: newNo++, text: content});
          file.additions++;
          newLeft--;
        } else if (sign === '-') {
          hunk.lines.push({kind: 'del', oldNo: oldNo++, newNo: '', text: content});
          file.deletions++;
          oldLeft--;
        } else {
          hunk.lines.push({kind: 'context', oldNo: oldNo++, newNo: newNo++, text: content});
          oldLeft--;
          newLeft--;
        }
        continue;
      }
    }
    if (line.startsWith('diff --git ')) {
      const rest = line.slice(11);
      const quoted = rest.match(/^("(?:[^"\\]|\\.)*"|\S+) ("(?:[^"\\]|\\.)*"|\S+)$/);
      const plain = rest.match(/^a\/(.+) b\/(.+)$/);
      const path = quoted ? reviewDiffPath(quoted[2]) || reviewDiffPath(quoted[1]) : plain ? plain[2] : '';
      file = {path, status: 'M', binary: false, oldMode: '', newMode: '', additions: 0, deletions: 0, hunks: []};
      files.push(file);
      hunk = null;
      continue;
    }
    if (!file) continue;
    const match = line.match(REVIEW_DIFF_HUNK);
    if (match) {
      oldNo = Number(match[1]);
      newNo = Number(match[3]);
      oldLeft = match[2] === undefined ? 1 : Number(match[2]);
      newLeft = match[4] === undefined ? 1 : Number(match[4]);
      hunk = {header: line.replace(/\r$/, ''), oldStart: oldNo, newStart: newNo, section: match[5] || '', lines: []};
      file.hunks.push(hunk);
      continue;
    }
    if (hunk) continue;
    if (line.startsWith('new file mode ')) file.status = 'A';
    else if (line.startsWith('rename to ')) file.path = reviewDiffUnquote(line.slice(10));
    else if (line.startsWith('deleted file mode ')) file.status = 'D';
    else if (line.startsWith('old mode ')) file.oldMode = line.slice(9).trim();
    else if (line.startsWith('new mode ')) file.newMode = line.slice(9).trim();
    else if (line.startsWith('Binary files ') || line === 'GIT binary patch') file.binary = true;
    else if (line.startsWith('--- ')) { const path = reviewDiffPath(line.slice(4)); if (path) file.path = path; }
    else if (line.startsWith('+++ ')) { const path = reviewDiffPath(line.slice(4)); if (path) file.path = path; }
  }
  return files.length ? files : null;
}

function reviewDiffStatusHTML(status) {
  const label = {A: lfT('新增', 'Added'), D: lfT('删除', 'Deleted'), R: lfT('重命名', 'Renamed'), T: lfT('类型变更', 'Type change')}[status];
  return label ? `<span class="review-diff-status is-${status}">${escapeHTML(label)}</span>` : '';
}

function reviewDiffCountsHTML(additions, deletions) {
  return `<span class="review-diff-counts"><i class="is-add">+${additions}</i><i class="is-del">−${deletions}</i></span>`;
}

function reviewDiffNoteHTML(text) {
  return `<p class="review-diff-note">${escapeHTML(text)}</p>`;
}

function reviewDiffModeText(file) {
  return file.oldMode && file.newMode ? lfT(`文件权限 ${file.oldMode} → ${file.newMode}`, `File mode ${file.oldMode} → ${file.newMode}`) : '';
}

function reviewDiffWordHTML(kind, token) {
  if (token === '\r') return `<${kind} class="review-diff-word is-cr" title="${escapeHTML(lfT('行尾回车符（CR）', 'Carriage return (CR)'))}"></${kind}>`;
  return `<${kind} class="review-diff-word">${escapeHTML(token)}</${kind}>`;
}

// reviewDiffWords marks the changed words of removed lines and the added lines
// right after them. It returns null when the run is too large or mostly
// rewritten (under 30% shared text), which keeps whole-line colors.
function reviewDiffWords(delTexts, addTexts, budget) {
  const NL = '\n';
  const tokens = texts => texts.flatMap((text, i) => i ? [NL, ...(text.match(REVIEW_DIFF_TOKEN) || [])] : (text.match(REVIEW_DIFF_TOKEN) || []));
  const a = tokens(delTexts);
  const b = tokens(addTexts);
  // Shared leading and trailing tokens need no table; most edited lines differ
  // only in the middle.
  let head = 0;
  while (head < a.length && head < b.length && a[head] === b[head]) head++;
  let tail = 0;
  while (tail < a.length - head && tail < b.length - head && a[a.length - 1 - tail] === b[b.length - 1 - tail]) tail++;
  const n = a.length - head - tail;
  const m = b.length - head - tail;
  const cells = (n + 1) * (m + 1);
  if (cells > REVIEW_DIFF_WORD_CELLS || cells > budget.left) return null;
  budget.left -= cells;
  // Compare integer ids in one flat table instead of strings in nested arrays.
  const ids = new Map();
  const id = token => { let value = ids.get(token); if (value === undefined) ids.set(token, value = ids.size); return value; };
  const x = Int32Array.from(a.slice(head, head + n), id);
  const y = Int32Array.from(b.slice(head, head + m), id);
  const width = m + 1;
  const dp = new Uint32Array(cells);
  for (let i = n - 1; i >= 0; i--) {
    const row = i * width;
    const next = row + width;
    for (let j = m - 1; j >= 0; j--) {
      dp[row + j] = x[i] === y[j] ? dp[next + j + 1] + 1 : Math.max(dp[next + j], dp[row + j + 1]);
    }
  }
  const ops = a.slice(0, head).map(token => ['eq', token]);
  let i = 0;
  let j = 0;
  while (i < n && j < m) {
    if (x[i] === y[j]) { ops.push(['eq', a[head + i]]); i++; j++; }
    else if (dp[(i + 1) * width + j] >= dp[i * width + j + 1]) ops.push(['del', a[head + i++]]);
    else ops.push(['add', b[head + j++]]);
  }
  while (i < n) ops.push(['del', a[head + i++]]);
  while (j < m) ops.push(['add', b[head + j++]]);
  for (const token of a.slice(a.length - tail)) ops.push(['eq', token]);
  const size = kind => ops.reduce((sum, [op, token]) => sum + (op === kind && token !== NL ? token.trim().length : 0), 0);
  const same = size('eq');
  if (same < 0.3 * Math.max(same + size('del'), same + size('add'))) return null;
  // Each line is a list of segments; neighbouring tokens with the same op are
  // merged so a changed phrase is one highlight. A carriage return stays apart.
  const del = [[]];
  const add = [[]];
  const push = (side, op, token) => {
    const line = side[side.length - 1];
    const last = line[line.length - 1];
    if (last && last.op === op && token !== '\r' && last.text !== '\r') last.text += token;
    else line.push({op, text: token});
  };
  for (const [op, token] of ops) {
    if (token === NL) {
      if (op !== 'add') del.push([]);
      if (op !== 'del') add.push([]);
      continue;
    }
    if (op !== 'add') push(del, op, token);
    if (op !== 'del') push(add, op, token);
  }
  if (del.length !== delTexts.length || add.length !== addTexts.length) return null;
  // Line endings have already been removed from the word comparison.
  const html = (segments, tag) => segments.map(({op, text}) => op !== 'eq' ? reviewDiffWordHTML(tag, text) : text === '\r' ? '' : escapeHTML(text)).join('');
  return {del: del.map(line => html(line, 'del')), add: add.map(line => html(line, 'ins'))};
}

function reviewDiffCode(line) {
  return line.noNewline ? line.text : line.text.replace(/\r$/, '');
}

// Compare only adjacent replacement blocks. A standalone insertion or deletion
// gives no evidence of a conversion. Never infer an LF from an unterminated line.
function reviewDiffEndings(dels, adds, changes) {
  const ending = line => line.noNewline ? '' : line.text.endsWith('\r') ? 'CRLF' : 'LF';
  const record = (before, after) => {
    if (before && after && before !== after) changes.add(`${before} → ${after}`);
  };
  if (dels.length === adds.length) {
    dels.forEach((line, i) => record(ending(line), ending(adds[i])));
  } else {
    // With unequal counts there is no reliable line pairing in a mixed block.
    const uniform = lines => {
      const first = ending(lines[0]);
      return lines.every(line => ending(line) === first) ? first : '';
    };
    record(uniform(dels), uniform(adds));
  }
}

// reviewDiffMarkWords sets line.html on removed/added lines that were paired.
// "\ No newline at end of file" may sit between the two runs.
function reviewDiffMarkWords(hunk, budget, changes) {
  const lines = hunk.lines;
  let k = 0;
  while (k < lines.length) {
    if (lines[k].kind !== 'del') { k++; continue; }
    const dels = [];
    const adds = [];
    while (k < lines.length && (lines[k].kind === 'del' || lines[k].kind === 'meta')) {
      if (lines[k].kind === 'del') dels.push(lines[k]);
      k++;
    }
    while (k < lines.length && (lines[k].kind === 'add' || lines[k].kind === 'meta')) {
      if (lines[k].kind === 'add') adds.push(lines[k]);
      k++;
    }
    if (!adds.length) continue;
    reviewDiffEndings(dels, adds, changes);
    const words = reviewDiffWords(dels.map(reviewDiffCode), adds.map(reviewDiffCode), budget);
    if (!words) continue;
    dels.forEach((line, index) => { line.html = words.del[index]; });
    adds.forEach((line, index) => { line.html = words.add[index]; });
  }
}

function reviewDiffHunksHTML(file) {
  return file.hunks.map(hunk => {
    const start = hunk.newStart || hunk.oldStart;
    const head = `<div class="review-diff-hunk" title="${escapeHTML(hunk.header)}"><span>${escapeHTML(lfT(`第 ${start} 行起`, `From line ${start}`))}</span>${hunk.section ? `<code>${escapeHTML(hunk.section)}</code>` : ''}</div>`;
    const rows = hunk.lines.map(line => {
      const sign = line.kind === 'add' ? '+' : line.kind === 'del' ? '−' : '';
      const code = line.html ?? escapeHTML(reviewDiffCode(line));
      return `<div class="review-diff-line is-${line.kind}"><span class="review-diff-no">${line.oldNo}</span><span class="review-diff-no">${line.newNo}</span><span class="review-diff-sign" aria-hidden="true">${sign}</span><code>${code || ' '}</code></div>`;
    }).join('');
    return head + rows;
  }).join('');
}

function reviewDiffFileBodyHTML(file) {
  if (file.binary) return reviewDiffNoteHTML(lfT('二进制文件，不显示内容。', 'Binary file; content is not shown.'));
  if (file.missing) return reviewDiffNoteHTML(lfT('此文件的差异正文尚未载入。', 'Patch content for this file is not loaded.'));
  const mode = reviewDiffModeText(file);
  const rest = file.partial ? reviewDiffNoteHTML(lfT('后面的内容超出预览上限，未显示。', 'The rest is past the preview size limit and is not shown.')) : '';
  if (file.hunks.length) return (mode ? reviewDiffNoteHTML(mode) : '') + reviewDiffHunksHTML(file) + rest;
  if (rest) return rest;
  if (mode) return reviewDiffNoteHTML(mode);
  if (file.status === 'A') return reviewDiffNoteHTML(lfT('新增的空文件。', 'New empty file.'));
  if (file.status === 'D') return reviewDiffNoteHTML(lfT('删除的空文件。', 'Deleted empty file.'));
  return reviewDiffNoteHTML(lfT('没有文本内容改动。', 'No text changes.'));
}

// reviewDiffHTML renders one repository's diff, or '' when it cannot be parsed.
// A truncated diff ends partway through its last file, so that file and the
// totals are marked as incomplete.
function reviewDiffHTML(text, {truncated = false, inventory} = {}) {
  let files = parseReviewDiff(text) || [];
  if (truncated && files.length) files.at(-1).partial = true;
  if (inventory) {
    const patches = new Map(files.map(file => [file.path, file]));
    files = inventory.map(item => {
      const patch = patches.get(item.path);
      return {...(patch || {hunks: [], missing: true}), status: item.status,
        path: item.from ? item.from + ' → ' + item.path : item.path,
        binary: item.binary, additions: item.added, deletions: item.deleted};
    });
  }
  if (!files.length) return '';
  const sizes = files.map(file => file.hunks.reduce((sum, hunk) => sum + hunk.lines.length, 0));
  const openAll = files.length === 1 || sizes.reduce((sum, size) => sum + size, 0) <= REVIEW_DIFF_OPEN_TOTAL;
  const additions = files.reduce((sum, file) => sum + file.additions, 0);
  const deletions = files.reduce((sum, file) => sum + file.deletions, 0);
  let shown = 0;
  const budget = {left: REVIEW_DIFF_WORD_BUDGET};
  const cards = files.map((file, index) => {
    const size = sizes[index];
    const open = !file.missing && (openAll || (index < REVIEW_DIFF_OPEN_FILES && size <= REVIEW_DIFF_OPEN_LINES && shown + size <= REVIEW_DIFF_OPEN_TOTAL));
    if (open) shown += size;
    const changes = new Set();
    for (const hunk of file.hunks) reviewDiffMarkWords(hunk, budget, changes);
    const endings = changes.size && !file.partial
      ? `<span class="review-diff-status" title="${escapeHTML(lfT('改动行的换行格式', 'Line endings in changed lines'))}">${changes.size === 1 ? [...changes][0] : 'LF ↔ CRLF'}</span>`
      : '';
    const counts = file.hunks.length || file.additions || file.deletions ? reviewDiffCountsHTML(file.additions, file.deletions) : '';
    return `<details class="review-diff-file"${open ? ' open' : ''}>
      <summary><svg class="agent-icon harness-icon review-diff-chevron" data-icon="chevron-right" width="13" height="13" aria-hidden="true" focusable="false"></svg>${reviewDiffStatusHTML(file.status)}<code class="review-diff-path" title="${escapeHTML(file.path)}">${escapeHTML(file.path)}</code>${endings}${counts}</summary>
      <div class="review-diff-body">${reviewDiffFileBodyHTML(file)}</div>
    </details>`;
  }).join('');
  const summary = truncated && !inventory
    ? lfT(`已显示 ${files.length} 个文件（不完整）`, `${files.length} file${files.length === 1 ? '' : 's'} shown (incomplete)`)
    : lfT(`${files.length} 个文件`, `${files.length} file${files.length === 1 ? '' : 's'}`);
  // Copy is already localized with lfT. Code, paths and hunk headers must not
  // be rewritten by the English-mode translation layer (web/i18n.js).
  return `<div class="review-diff" data-i18n-skip><div class="review-diff-summary"><span>${escapeHTML(summary)}</span>${reviewDiffCountsHTML(additions, deletions)}</div>${cards}</div>`;
}
