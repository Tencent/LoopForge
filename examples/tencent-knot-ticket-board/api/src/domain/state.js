'use strict';

// 纯函数：状态机 + 校验（design.md §1.4）。无 DB 依赖，便于单测。

const STATUSES = ['待处理', '处理中', '已解决'];
const PRIORITIES = ['低', '中', '高'];

// 只允许向前推进一级；'已解决' 不在表中 = 终态。
const NEXT = {
  '待处理': '处理中',
  '处理中': '已解决',
};

function cpLength(str) {
  // 按 Unicode 码点计数：Array.from 而非 str.length（后者按 UTF-16 码元，emoji 算 2）。
  return Array.from(str).length;
}

// 校验结果统一形状：{ ok: true, value } | { ok: false, error: { field, message } }
function ok(value) {
  return { ok: true, value };
}
function fail(field, message) {
  return { ok: false, error: { field, message } };
}

function isPlainObject(v) {
  return v !== null && typeof v === 'object' && !Array.isArray(v);
}

function validateStringField(raw, field, min, max) {
  if (typeof raw !== 'string') return fail(field, `${field} 必须是字符串`);
  const trimmed = raw.trim();
  const len = cpLength(trimmed);
  if (len < min) return fail(field, `${field} 不能为空`);
  if (len > max) return fail(field, `${field} 长度不能超过 ${max} 字`);
  return ok(trimmed);
}

// FR-1 创建工单校验
function validateCreate(body) {
  if (!isPlainObject(body)) return fail('body', '请求体必须是 JSON 对象');

  const title = validateStringField(body.title, 'title', 1, 80);
  if (!title.ok) return title;

  const description = validateStringField(body.description, 'description', 1, 2000);
  if (!description.ok) return description;

  const submitter = validateStringField(body.submitter, 'submitter', 1, 40);
  if (!submitter.ok) return submitter;

  let priority = '中'; // 缺省 '中'（O-4 / AC-12）
  if (body.priority !== undefined) {
    if (typeof body.priority !== 'string' || !PRIORITIES.includes(body.priority)) {
      return fail('priority', 'priority 非法');
    }
    priority = body.priority;
  }

  return ok({
    title: title.value,
    description: description.value,
    priority,
    submitter: submitter.value,
    status: '待处理', // 创建初始状态（O-4）
  });
}

function parsePositiveInt(raw, field, min, max, defaultValue) {
  if (raw === undefined || raw === '') return ok(defaultValue);
  const s = String(raw);
  if (!/^\d+$/.test(s)) return fail(field, `${field} 必须是整数`);
  const n = Number(s);
  if (!Number.isSafeInteger(n) || n < min || n > max) {
    return fail(field, `${field} 必须在 ${min} 到 ${max} 之间`);
  }
  return ok(n);
}

// FR-2 列表查询参数校验（R2：非法值一律 400，不静默夹取）
function validateListQuery(query) {
  const q = query || {};

  let status;
  if (q.status !== undefined) {
    if (typeof q.status !== 'string' || !STATUSES.includes(q.status)) {
      return fail('status', 'status 非法');
    }
    status = q.status;
  }

  let priority;
  if (q.priority !== undefined) {
    if (typeof q.priority !== 'string' || !PRIORITIES.includes(q.priority)) {
      return fail('priority', 'priority 非法');
    }
    priority = q.priority;
  }

  const page = parsePositiveInt(q.page, 'page', 1, Number.MAX_SAFE_INTEGER, 1);
  if (!page.ok) return page;

  const pageSize = parsePositiveInt(q.pageSize, 'pageSize', 1, 100, 20);
  if (!pageSize.ok) return pageSize;

  return ok({ status, priority, page: page.value, pageSize: pageSize.value });
}

// A4 流转请求体校验：目标值须为三态之一，否则 400
function validateTransitionBody(body) {
  if (!isPlainObject(body)) return fail('body', '请求体必须是 JSON 对象');
  if (typeof body.status !== 'string' || !STATUSES.includes(body.status)) {
    return fail('status', 'status 非法');
  }
  return ok({ status: body.status });
}

// 路径 id 须为 ^\d+$ 且 > 0；否则返回 null（按不存在处理 → 404）
function parseId(raw) {
  const s = String(raw);
  if (!/^\d+$/.test(s)) return null;
  const n = Number(s);
  if (!Number.isSafeInteger(n) || n <= 0) return null;
  return n;
}

// 状态机（FR-4 / requirement.md §4.1）
function transition(current, target) {
  if (!STATUSES.includes(target)) return { kind: 'BAD_REQUEST' }; // 非法目标值 → 400
  if (NEXT[current] === target) return { kind: 'OK', next: target }; // 合法 → 200
  return { kind: 'CONFLICT' }; // 跨级/回退/同级/终态 → 409
}

// DATETIME / Date → RFC3339 UTC 秒精度（O-7）：YYYY-MM-DDTHH:mm:ssZ
function formatDate(value) {
  if (value === null || value === undefined) return null;
  if (value instanceof Date) {
    return value.toISOString().replace(/\.\d{3}Z$/, 'Z');
  }
  // mysql2 dateStrings=true 时形如 '2026-03-01 10:00:00.000' 或 '2026-03-01 10:00:00'
  const s = String(value).trim().replace(' ', 'T').replace(/\.\d+$/, '');
  return s.endsWith('Z') ? s : `${s}Z`;
}

// DB 行 → 对外工单对象（字段统一、时间统一）
function serializeTicket(row) {
  return {
    id: Number(row.id),
    title: row.title,
    description: row.description,
    priority: row.priority,
    status: row.status,
    submitter: row.submitter,
    createdAt: formatDate(row.created_at),
  };
}

module.exports = {
  STATUSES,
  PRIORITIES,
  NEXT,
  cpLength,
  validateCreate,
  validateListQuery,
  validateTransitionBody,
  parseId,
  transition,
  formatDate,
  serializeTicket,
};
