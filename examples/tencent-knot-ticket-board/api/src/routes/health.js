'use strict';

const express = require('express');
const db = require('../db');
const { Errors } = require('../domain/errors');

function healthRouter() {
  const router = express.Router();

  // A5：浅探活，不查库，body 精确为 {"status":"ok"}（AC-8）
  router.get('/health', (req, res) => {
    res.status(200).json({ status: 'ok' });
  });

  // A5b：就绪检查（设计新增），查库 SUCCESS → 200，异常 → 503
  router.get('/ready', async (req, res, next) => {
    try {
      await db.ping();
      res.status(200).json({ status: 'ready' });
    } catch (err) {
      next(err.code === 'DEPENDENCY_UNAVAILABLE' ? err : Errors.dependencyUnavailable());
    }
  });

  return router;
}

module.exports = { healthRouter };
