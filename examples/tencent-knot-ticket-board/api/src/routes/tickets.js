'use strict';

const express = require('express');
const db = require('../db');
const state = require('../domain/state');
const { Errors } = require('../domain/errors');

function ticketsRouter() {
  const router = express.Router();

  // A1：创建工单
  router.post('/', async (req, res, next) => {
    const check = state.validateCreate(req.body);
    if (!check.ok) return next(Errors.validation(check.error.message, check.error.field));
    try {
      const created = await db.createTicket(check.value);
      return res.status(201).json({ id: created.id, createdAt: state.formatDate(created.createdAt) });
    } catch (err) {
      return next(err);
    }
  });

  // A2：列表 / 筛选 / 分页
  router.get('/', async (req, res, next) => {
    const check = state.validateListQuery(req.query);
    if (!check.ok) return next(Errors.validation(check.error.message, check.error.field));
    try {
      const result = await db.listTickets(check.value);
      const items = result.items.map(state.serializeTicket);
      return res.status(200).json({
        total: result.total,
        items,
        page: result.page,
        pageSize: result.pageSize,
      });
    } catch (err) {
      return next(err);
    }
  });

  // A3：详情（id 非法或不存在 → 404）
  router.get('/:id', async (req, res, next) => {
    const id = state.parseId(req.params.id);
    if (id === null) return next(Errors.notFound());
    try {
      const row = await db.getTicketById(id);
      if (!row) return next(Errors.notFound());
      return res.status(200).json(state.serializeTicket(row));
    } catch (err) {
      return next(err);
    }
  });

  // A4：状态流转
  const changeStatus = async (req, res, next) => {
    const id = state.parseId(req.params.id);
    if (id === null) return next(Errors.notFound());

    const bodyCheck = state.validateTransitionBody(req.body);
    if (!bodyCheck.ok) {
      return next(Errors.validation(bodyCheck.error.message, bodyCheck.error.field));
    }
    const target = bodyCheck.value.status;

    try {
      const result = await db.transitionTicket(id, target, state.transition);
      if (result.kind === 'NOT_FOUND') return next(Errors.notFound());
      if (result.kind === 'BAD_REQUEST') {
        return next(Errors.validation('status 非法', 'status'));
      }
      if (result.kind === 'CONFLICT') {
        return next(Errors.illegalTransition(result.current, result.target));
      }
      return res.status(200).json(state.serializeTicket(result.ticket));
    } catch (err) {
      return next(err);
    }
  };
  router.post('/:id/transition', changeStatus);
  router.patch('/:id/status', changeStatus);

  return router;
}

module.exports = { ticketsRouter };
