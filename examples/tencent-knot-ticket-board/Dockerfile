# 多阶段构建：前端构建产物由同一进程同源托管（契约 §7 / §9）
# 用法：docker build -t knot-ticket-board .

# ---------- stage 1: 构建前端 ----------
FROM node:22-bookworm-slim AS frontend-build
WORKDIR /app/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# ---------- stage 2: 安装服务端生产依赖 ----------
FROM node:22-bookworm-slim AS server-deps
WORKDIR /app/server
COPY server/package.json server/package-lock.json ./
RUN npm ci --omit=dev

# ---------- stage 3: 运行时 ----------
FROM node:22-bookworm-slim
ENV NODE_ENV=production \
    PORT=8080 \
    STATIC_DIR=/app/public \
    AUTO_MIGRATE=true

WORKDIR /app/server
COPY --from=server-deps /app/server/node_modules ./node_modules
COPY server/package.json ./
COPY server/src ./src
COPY server/db ./db
COPY server/scripts ./scripts
COPY --from=frontend-build /app/frontend/dist /app/public

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=3s --start-period=25s --retries=5 \
  CMD node -e "fetch('http://127.0.0.1:'+(process.env.PORT||8080)+'/api/health').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"

CMD ["node", "src/server.js"]
