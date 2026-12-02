// 纯函数校验层：码点长度、全空白、枚举、分页整数、id 解析、请求体形状。
// 不碰数据库、不碰 HTTP。契约 §1.3 / §3 A2–A5。

import { badRequest } from './errors.js';

export const STATUS_VALUES = ['待处理', '处理中', '已解决'];
export const PRIORITY_VALUES = ['低', '中', '高'];
export const DEFAULT_PRIORITY = '中';
export const DEFAULT_STATUS = '待处理';

/** 状态机：只允许前进一级，已解决为终态。 */
export const NEXT_STATUS = Object.freeze({
  待处理: '处理中',
  处理中: '已解决',
  已解决: null,
});

export const PAGE_SIZE_DEFAULT = 20;
export const PAGE_SIZE_MAX = 100;
export const MAX_SAFE_ID = 9007199254740991;

/** Unicode 码点计数：1 个 emoji 计 1（契约 §1.3）。 */
export function codepointLength(value) {
  return Array.from(value).length;
}

/** 仅由空白字符组成视为空（不 trim 存储，只用于判空）。 */
export function isBlank(value) {
  return /^\s*$/.test(value);
}

const FIELD_RULES = [
  { name: 'title', min: 1, max: 80 },
  { name: 'description', min: 1, max: 2000 },
];

function validateText(body, field, max) {
  const raw = body[field];
  if (raw === undefined || raw === null) {
    throw badRequest(field, `${field} 不能为空`);
  }
  if (typeof raw !== 'string') {
    throw badRequest(field, `${field} 不能为空`);
  }
  if (isBlank(raw)) {
    throw badRequest(field, `${field} 不能为空`);
  }
  const len = codepointLength(raw);
  if (len < 1 || len > max) {
    throw badRequest(field, `${field} 长度需为 1-${max}`);
  }
  return raw;
}

/**
 * 创建工单请求体校验。
 * 校验顺序冻结：title → description → priority → submitter，返回第一个失败字段。
 * @returns {{title:string, description:string, priority:string, submitter:string}}
 */
export function validateCreate(body) {
  if (body === null || typeof body !== 'object' || Array.isArray(body)) {
    throw badRequest('body', '请求体必须是 JSON 对象');
  }
  const title = validateText(body, 'title', 80);

  // description 与 title 规则相同，仅上限不同
  void FIELD_RULES;
  const description = validateText(body, 'description', 2000);

  let priority = body.priority;
  if (priority === undefined || priority === null || priority === '') {
    priority = DEFAULT_PRIORITY;
  } else if (typeof priority !== 'string' || !PRIORITY_VALUES.includes(priority)) {
    throw badRequest('priority', 'priority 只能是 低/中/高');
  }

  const submitter = validateText(body, 'submitter', 40);

  return { title, description, priority, submitter };
}

/**
 * 流转请求体校验：status 必填且必须是三个线上中文值之一。
 * @returns {string} 目标状态
 */
export function validateTransitionBody(body) {
  if (body === null || typeof body !== 'object' || Array.isArray(body)) {
    throw badRequest('body', '请求体必须是 JSON 对象');
  }
  const target = body.status;
  if (target === undefined || target === null || target === '') {
    throw badRequest('status', 'status 不能为空');
  }
  if (typeof target !== 'string' || !STATUS_VALUES.includes(target)) {
    throw badRequest('status', 'status 只能是 待处理/处理中/已解决');
  }
  return target;
}

/** 路径 id：/^\d+$/ 且 >0 且 <= 2^53-1，否则 400 field=id。 */
export function parseId(raw) {
  if (typeof raw !== 'string' || !/^\d+$/.test(raw)) {
    throw badRequest('id', 'id 必须是正整数');
  }
  const id = Number(raw);
  if (!Number.isSafeInteger(id) || id <= 0 || id > MAX_SAFE_ID) {
    throw badRequest('id', 'id 必须是正整数');
  }
  return id;
}

/** 分页整数：/^\d+$/，page >= 1；pageSize 1–100；越界一律 400，不收敛。 */
export function parsePositiveInt(raw, field, { max } = {}) {
  if (typeof raw !== 'string' || !/^\d+$/.test(raw)) {
    throw badRequest(field, `${field} 必须是不小于 1 的整数`);
  }
  const value = Number(raw);
  if (!Number.isSafeInteger(value) || value < 1) {
    throw badRequest(field, `${field} 必须是不小于 1 的整数`);
  }
  if (max !== undefined && value > max) {
    throw badRequest(field, `${field} 必须是 1-${max} 的整数`);
  }
  return value;
}

/**
 * 列表查询参数解析。
 * 空串等同未传；重复参数 → 400；未知参数忽略。
 * @returns {{status?:string, priority?:string, page:number, pageSize:number}}
 */
export function parseListQuery(query) {
  const pick = (name) => {
    const raw = query[name];
    if (Array.isArray(raw)) {
      throw badRequest(name, `${name} 不能重复传入`);
    }
    if (raw === undefined || raw === '') return undefined;
    return raw;
  };

  const status = pick('status');
  if (status !== undefined && !STATUS_VALUES.includes(status)) {
    throw badRequest('status', 'status 只能是 待处理/处理中/已解决');
  }
  const priority = pick('priority');
  if (priority !== undefined && !PRIORITY_VALUES.includes(priority)) {
    throw badRequest('priority', 'priority 只能是 低/中/高');
  }

  const rawPage = pick('page');
  const rawPageSize = pick('pageSize');
  const page = rawPage === undefined ? 1 : parsePositiveInt(rawPage, 'page');
  const pageSize =
    rawPageSize === undefined
      ? PAGE_SIZE_DEFAULT
      : parsePositiveInt(rawPageSize, 'pageSize', { max: PAGE_SIZE_MAX });

  return { status, priority, page, pageSize };
}

/**
 * 状态流转判定（纯函数，便于单测与并发说明）。
 * 判定顺序冻结：目标==当前 → 终态 → 非前进一级。
 * @returns {null | 'SAME_STATUS' | 'TERMINAL' | 'JUMP' | 'BACKWARD'}
 */
export function classifyTransition(current, target) {
  if (current === target) return 'SAME_STATUS';
  if (current === '已解决') return 'TERMINAL';
  const next = NEXT_STATUS[current];
  if (next === target) return null;
  const order = STATUS_VALUES.indexOf(target) > STATUS_VALUES.indexOf(current);
  return order ? 'JUMP' : 'BACKWARD';
}
