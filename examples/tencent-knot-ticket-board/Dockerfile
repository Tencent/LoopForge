FROM node:22-bookworm-slim AS web
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM node:22-bookworm-slim AS api-deps
WORKDIR /src/api
COPY api/package*.json ./
RUN npm ci --omit=dev --no-audit --no-fund

FROM node:22-bookworm-slim
WORKDIR /app
ENV NODE_ENV=production TICKET_WEB_ROOT=/app/public
COPY --from=api-deps /src/api/node_modules ./node_modules
COPY api/package*.json ./
COPY api/src ./src
COPY api/db ./db
COPY --from=web /src/web/dist ./public
USER node
EXPOSE 3000
CMD ["node", "src/index.js"]
