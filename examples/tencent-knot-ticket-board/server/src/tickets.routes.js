// A1–A6 路由。A5 / A6 必须指向同一个 handler（契约 A6 实现约束）。
import { Router } from 'express';
import {
  classifyTransition,
  parseId,
  parseListQuery,
  validateCreate,
  validateTransitionBody,
  STATUS_VALUES,
} from './validate.js';
import {
  backwardTransition,
  jumpTransition,
  notFoundTicket,
  sameStatus,
  terminalTransition,
} from './errors.js';

export function createTicketRouter(repo) {
  const router = Router();

  // A1 · 健康检查：不查数据库，响应体恰好 {"status":"ok"}
  router.get('/health', (_req, res) => {
    res.status(200).json({ status: 'ok' });
  });

  // A2 · 列表（筛选 + 倒序 + 分页）
  router.get('/tickets', async (req, res, next) => {
    try {
      const { status, priority, page, pageSize } = parseListQuery(req.query);
      const { total, items } = await repo.list({ status, priority, page, pageSize });
      res.status(200).json({ total, items });
    } catch (err) {
      next(err);
    }
  });

  // A3 · 创建：201 + 完整对象
  router.post('/tickets', async (req, res, next) => {
    try {
      const input = validateCreate(req.body);
      const ticket = await repo.create(input);
      res.status(201).json(ticket);
    } catch (err) {
      next(err);
    }
  });

  // A4 · 详情
  router.get('/tickets/:id', async (req, res, next) => {
    try {
      const id = parseId(req.params.id);
      const ticket = await repo.findById(id);
      if (!ticket) throw notFoundTicket();
      res.status(200).json(ticket);
    } catch (err) {
      next(err);
    }
  });

  /**
   * 状态流转 handler —— A5(POST .../transition) 与 A6(PATCH .../status) 共用这一份实现。
   * 判定顺序冻结（契约 A5）：
   *   ① 请求体校验 400 → ② 对象缺失 404 → ③ 同状态 409 → ④ 终态 409 → ⑤ 非前进一级 409 → ⑥ 条件更新 200
   */
  const transitionHandler = async (req, res, next) => {
    try {
      const target = validateTransitionBody(req.body);
      if (!STATUS_VALUES.includes(target)) throw validateTransitionBody({ status: undefined });

      const id = parseId(req.params.id);
      const current = await repo.findById(id);
      if (!current) throw notFoundTicket();

      const verdict = classifyTransition(current.status, target);
      if (verdict === 'SAME_STATUS') throw sameStatus(current.status);
      if (verdict === 'TERMINAL') throw terminalTransition();
      if (verdict === 'JUMP') throw jumpTransition(current.status, target);
      if (verdict === 'BACKWARD') throw backwardTransition(current.status, target);

      // 条件更新：并发下同一工单只允许一次 200，其余退化为 409
      const affected = await repo.transition(id, target, current.status);
      if (affected === 0) {
        // 条件更新命中 0 行：状态已被并发请求改变 → 按最新状态重新分类，
        // 保证 code/message 与契约 §4/§5 的错误码表逐字一致（不能一律报 SAME_STATUS）
        const latest = await repo.findById(id);
        if (!latest) throw notFoundTicket();
        const latestVerdict = classifyTransition(latest.status, target);
        if (latestVerdict === 'TERMINAL') throw terminalTransition();
        if (latestVerdict === 'JUMP') throw jumpTransition(latest.status, target);
        if (latestVerdict === 'BACKWARD') throw backwardTransition(latest.status, target);
        // SAME_STATUS，或已被他人推进到目标态（latestVerdict === null）
        throw sameStatus(latest.status);
      }

      const updated = await repo.findById(id);
      if (!updated) throw notFoundTicket();
      res.status(200).json(updated);
    } catch (err) {
      next(err);
    }
  };

  router.post('/tickets/:id/transition', transitionHandler); // A5
  router.patch('/tickets/:id/status', transitionHandler); // A6 兼容别名，同一 handler

  return router;
}
