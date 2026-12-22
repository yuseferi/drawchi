// Zero-knowledge relay for drawchi live collaboration.
//
// The relay only forwards opaque binary frames between peers of one room. It
// never stores, decodes, or logs payloads, and it never logs request paths.
// Rooms are created by a host and live exactly as long as the host connection.

import http from "node:http";
import { isIP } from "node:net";
import { pathToFileURL } from "node:url";
import { WebSocketServer } from "ws";

export const ROOM_ENDED_CODE = 4001;
export const ROOM_ENDED_REASON = "Room ended";

const ROOM_PATH = /^\/rooms\/([0-9a-f]{32})\/(host|guest)$/;
const READY = JSON.stringify({ type: "ready" });
const PEER_JOINED = JSON.stringify({ type: "peer-joined" });

export const DEFAULTS = Object.freeze({
  maxMessageBytes: 5 * 1024 * 1024,
  maxConnections: 256,
  maxRooms: 64,
  maxPeersPerRoom: 8, // host + guests
  maxConnectionsPerAddress: 32,
  maxRoomsPerAddress: 8,
  maxBufferedBytes: 16 * 1024 * 1024, // per-peer outbound backlog before the peer is dropped
  maxFramesPerSecond: 80,
  maxBytesPerSecond: 12 * 1024 * 1024,
  heartbeatMs: 30_000,
  idleMs: 60 * 60 * 1000, // no application frame from a peer for this long
  lifetimeMs: 12 * 60 * 60 * 1000,
});

/** Parse a comma-separated origin list into a normalized array. */
export function parseOrigins(value) {
  return String(value ?? "")
    .split(",")
    .map((origin) => origin.trim())
    .filter(Boolean);
}

function reject(socket, status, text) {
  if (socket.destroyed) return;
  socket.once("error", () => {});
  socket.end(
    `HTTP/1.1 ${status} ${text}\r\nConnection: close\r\nContent-Length: 0\r\n\r\n`,
  );
}

/**
 * Create (but do not start) the relay HTTP server.
 *
 * @param {object} options
 * @param {Iterable<string>} options.allowedOrigins exact Origin header values; empty rejects everyone
 * @param {number} [options.maxMessageBytes]
 * @param {number} [options.maxConnections]
 * @param {number} [options.maxRooms]
 * @param {number} [options.maxPeersPerRoom]
 * @param {number} [options.maxConnectionsPerAddress]
 * @param {number} [options.maxRoomsPerAddress]
 * @param {string} [options.trustedProxyAddress] optionally trust X-Real-IP from this exact socket address
 * @param {number} [options.maxBufferedBytes]
 * @param {number} [options.maxFramesPerSecond]
 * @param {number} [options.maxBytesPerSecond]
 * @param {number} [options.heartbeatMs]
 * @param {number} [options.idleMs]
 * @param {number} [options.lifetimeMs]
 * @returns {http.Server} server; `close()` also terminates all websocket peers
 */
export function createRelayServer(options = {}) {
  const config = { ...DEFAULTS };
  for (const key of Object.keys(DEFAULTS)) {
    if (options[key] !== undefined) config[key] = options[key];
  }
  const allowedOrigins = new Set(options.allowedOrigins ?? []);
  const trustedProxyAddress = options.trustedProxyAddress;

  /** @type {Map<string, {host: import("ws").WebSocket, guests: Set<import("ws").WebSocket>}>} */
  const rooms = new Map();
  const peers = new Set();

  const wss = new WebSocketServer({
    noServer: true,
    maxPayload: config.maxMessageBytes,
    perMessageDeflate: false,
  });

  const server = http.createServer((req, res) => {
    if (req.method === "GET" && req.url === "/healthz") {
      res.writeHead(200, {
        "Content-Type": "text/plain; charset=utf-8",
        "Cache-Control": "no-store",
      });
      res.end("ok\n");
      return;
    }
    res.writeHead(404, { "Content-Length": "0" });
    res.end();
  });
  // Bound sockets that have not completed their HTTP upgrade as well as admitted peers.
  server.maxConnections = config.maxConnections + 32;
  server.headersTimeout = 10_000;
  server.requestTimeout = 10_000;

  server.on("upgrade", (req, socket, head) => {
    socket.once("error", () => {});
    const origin = req.headers.origin;
    if (!origin || !allowedOrigins.has(origin)) return reject(socket, 403, "Forbidden");
    if (req.method !== "GET") return reject(socket, 405, "Method Not Allowed");

    let pathname;
    try {
      pathname = new URL(req.url ?? "", "http://relay.invalid").pathname;
    } catch {
      return reject(socket, 400, "Bad Request");
    }
    const match = ROOM_PATH.exec(pathname);
    if (!match) return reject(socket, 404, "Not Found");
    const [, roomId, role] = match;
    const forwarded = req.headers["x-real-ip"];
    const address = trustedProxyAddress && socket.remoteAddress === trustedProxyAddress && typeof forwarded === "string" && isIP(forwarded)
      ? forwarded : socket.remoteAddress;
    const addressPeers = [...peers].filter(peer => peer.address === address);

    if (peers.size >= config.maxConnections || addressPeers.length >= config.maxConnectionsPerAddress) return reject(socket, 503, "Service Unavailable");

    if (role === "host") {
      if (rooms.has(roomId)) return reject(socket, 409, "Conflict");
      if (rooms.size >= config.maxRooms || addressPeers.filter(peer => peer.role === "host").length >= config.maxRoomsPerAddress) return reject(socket, 503, "Service Unavailable");
    } else {
      const room = rooms.get(roomId);
      if (!room) return reject(socket, 404, "Not Found");
      if (1 + room.guests.size >= config.maxPeersPerRoom) {
        return reject(socket, 503, "Service Unavailable");
      }
    }

    wss.handleUpgrade(req, socket, head, (ws) => {
      admit(ws, roomId, role, address);
    });
  });

  function admit(ws, roomId, role, address) {
    // Re-validate: state may have changed while the handshake completed.
    let room = rooms.get(roomId);
    if (role === "host") {
      if (room) return ws.close(1013, "Try again later");
      room = { host: ws, guests: new Set() };
      rooms.set(roomId, room);
    } else {
      if (!room || 1 + room.guests.size >= config.maxPeersPerRoom) {
        return ws.close(1013, "Try again later");
      }
      room.guests.add(ws);
    }

    peers.add(ws);
    ws.address = address;
    ws.role = role;
    ws.isAlive = true;
    ws.startedAt = ws.lastFrameAt = Date.now();
    let windowStart = ws.startedAt;
    let frames = 0;
    let bytes = 0;
    ws.on("error", () => ws.terminate());
    ws.on("pong", () => {
      ws.isAlive = true;
    });

    ws.on("message", (data, isBinary) => {
      if (!isBinary) return ws.close(1003, "Binary frames only");
      if (ws.readyState !== ws.OPEN) return;
      const now = Date.now();
      if (now - windowStart >= 1000) {
        windowStart = now;
        frames = 0;
        bytes = 0;
      }
      frames++;
      bytes += data.length;
      if (frames > config.maxFramesPerSecond || bytes > config.maxBytesPerSecond) return ws.close(1008, "Room traffic limit exceeded");
      ws.lastFrameAt = now;
      for (const peer of [room.host, ...room.guests]) {
        if (peer === ws || peer.readyState !== peer.OPEN) continue;
        if (peer.bufferedAmount + data.length > config.maxBufferedBytes) {
          peer.close(1013, "Backpressure");
          continue;
        }
        peer.send(data, { binary: true }, (err) => {
          if (err) peer.terminate();
        });
      }
    });

    ws.on("close", () => {
      peers.delete(ws);
      if (role === "host") {
        if (rooms.get(roomId) === room) rooms.delete(roomId);
        for (const guest of room.guests) {
          guest.close(ROOM_ENDED_CODE, ROOM_ENDED_REASON);
        }
        room.guests.clear();
      } else {
        room.guests.delete(ws);
      }
    });

    ws.send(READY);
    if (role === "guest" && room.host.readyState === room.host.OPEN) {
      room.host.send(PEER_JOINED);
    }
  }

  const sweep = setInterval(() => {
    const now = Date.now();
    for (const ws of peers) {
      if (!ws.isAlive || now - ws.lastFrameAt > config.idleMs || now - ws.startedAt > config.lifetimeMs) {
        ws.terminate();
        continue;
      }
      ws.isAlive = false;
      ws.ping();
    }
  }, config.heartbeatMs);
  sweep.unref();

  const originalClose = server.close.bind(server);
  server.close = (callback) => {
    clearInterval(sweep);
    for (const ws of peers) ws.terminate();
    wss.close();
    server.closeAllConnections?.();
    return originalClose(callback);
  };

  return server;
}

/** Build server options from environment variables. */
export function configFromEnv(env = process.env) {
  return {
    port: Number.parseInt(env.PORT ?? "8787", 10),
    host: env.HOST || "localhost",
    allowedOrigins: parseOrigins(env.ALLOWED_ORIGINS),
    trustedProxyAddress: env.TRUSTED_PROXY_ADDRESS,
  };
}

function main() {
  const { port, host, allowedOrigins, trustedProxyAddress } = configFromEnv();
  if (allowedOrigins.length === 0) {
    process.stderr.write("ALLOWED_ORIGINS is empty: every connection will be rejected\n");
  }
  const server = createRelayServer({ allowedOrigins, trustedProxyAddress });
  server.listen(port, host, () => {
    process.stdout.write(`drawchi relay listening on ${host}:${server.address().port}\n`);
  });
  const shutdown = () => server.close(() => process.exit(0));
  process.on("SIGINT", shutdown);
  process.on("SIGTERM", shutdown);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main();
}
