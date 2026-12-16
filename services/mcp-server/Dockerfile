FROM node:22-bookworm-slim
WORKDIR /app
COPY package.json package-lock.json ./
COPY packages/policy packages/policy
COPY services/mcp-server services/mcp-server
RUN npm ci --omit=dev --workspace @agent-platform/mcp-server
USER node
ENV PORT=8084
EXPOSE 8084
CMD ["node", "--experimental-strip-types", "services/mcp-server/src/server.ts"]
