# Built from the root of the repository:
#   docker build -f services/mddb-viewer/Dockerfile -t mddb-viewer .
# The services keep their places under /app, because the viewer imports the
# imaging logic and the API client from ../mddb-panel/src.

# Development stage
FROM node:26.15-alpine3.25 AS development

WORKDIR /app/services/mddb-viewer

# Install the exact locked dependency graph without executing package lifecycle scripts.
COPY services/mddb-viewer/package*.json ./
RUN npm ci --ignore-scripts

COPY services/mddb-panel/src/ ../mddb-panel/src/
COPY services/mddb-viewer/ .

EXPOSE 3200

# Start dev server with hot reload
CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0"]

# Builder stage
FROM node:26.15-alpine3.25 AS builder

WORKDIR /app/services/mddb-viewer

COPY services/mddb-viewer/package*.json ./
RUN npm ci --ignore-scripts

COPY services/mddb-panel/src/ ../mddb-panel/src/
COPY services/mddb-viewer/ .

RUN npm run build

# Production image
FROM node:26.15-alpine3.25 AS production

WORKDIR /app

# The server and its production dependencies (express, http-proxy-middleware).
COPY services/mddb-viewer/package*.json services/mddb-viewer/server.js services/mddb-viewer/viewer-config.js ./
RUN npm ci --omit=dev --ignore-scripts

COPY --from=builder /app/services/mddb-viewer/dist ./dist

EXPOSE 3200

# The proxy binds a non-privileged port, so no root is needed.
USER node

# Liveness probe: IPv6 first, then IPv4; both are loopback inside the container.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["node", "-e", "const net=require('net');const check=(host,next)=>{const socket=net.connect(process.env.PORT||3200,host,()=>{socket.end();process.exit(0)});socket.setTimeout(3000);socket.once('error',next);socket.once('timeout',()=>{socket.destroy();next()})};check('::1',()=>check('127.0.0.1',()=>process.exit(1)))"]

# Start production server with reverse proxy
CMD ["node", "server.js"]
