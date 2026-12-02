'use strict';

const express = require('express');
const { corsMiddleware } = require('./middleware/cors');
const { errorMiddleware, notFoundMiddleware } = require('./middleware/error');
const { ticketsRouter } = require('./routes/tickets');
const { healthRouter } = require('./routes/health');

// createApp() 工厂：导出给 supertest，避免测试时监听端口。
function createApp(config) {
  const app = express();
  app.disable('x-powered-by');

  app.use(corsMiddleware(config.cors.allowedOrigin));
  app.use(express.json({ limit: '256kb' }));

  app.use('/api', healthRouter());
  app.use('/api/tickets', ticketsRouter());

  if (process.env.TICKET_WEB_ROOT) {
    app.use(express.static(process.env.TICKET_WEB_ROOT));
  }
  app.use(notFoundMiddleware);
  app.use(errorMiddleware);
  return app;
}

module.exports = { createApp };
