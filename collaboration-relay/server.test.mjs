import assert from "node:assert/strict";
import { afterEach, beforeEach, describe, it } from "node:test";
import { WebSocket } from "ws";
import { createRelayServer } from "./server.mjs";

const ORIGIN = "https://app.example";
const OTHER_ORIGIN = "https://evil.example";
const ROOM_A = "a".repeat(32);
const ROOM_B = "b".repeat(32);

let server;
let base;
const sockets = [];

beforeEach(async () => {
  server = createRelayServer({ allowedOrigins: [ORIGIN] });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  base = `ws://127.0.0.1:${server.address().port}`;
});

afterEach(async () => {
  for (const ws of sockets.splice(0)) ws.terminate();
  await new Promise((resolve) => server.close(resolve));
});

// Opens a socket and collects every event in order so none are missed.
function open(path, origin = ORIGIN, extraHeaders = {}) {
  const ws = new WebSocket(`${base}${path}`, { headers: origin ? { Origin: origin, ...extraHeaders } : extraHeaders });
  sockets.push(ws);
  const log = { messages: [], closed: null, waiters: [] };
  ws.on("message", (data, isBinary) => {
    log.messages.push({ data, isBinary });
    log.waiters.splice(0).forEach((w) => w());
  });
  ws.on("close", (code, reason) => {
    log.closed = { code, reason: reason.toString() };
    log.waiters.splice(0).forEach((w) => w());
  });
  const opened = new Promise((resolve, reject) => {
    ws.once("open", () => resolve(true));
    ws.once("unexpected-response", (_req, res) => {
      res.resume();
      resolve(res.statusCode);
    });
    ws.once("error", reject);
  });
  return { ws, log, opened };
}

async function until(log, predicate) {
  const deadline = Date.now() + 2000;
  while (!predicate()) {
    if (Date.now() > deadline) throw new Error("timeout");
    await new Promise((resolve) => {
      log.waiters.push(resolve);
      setTimeout(resolve, 50);
    });
  }
}

const text = (m) => (m.isBinary ? null : m.data.toString());
const settle = (ms = 100) => new Promise((resolve) => setTimeout(resolve, ms));

async function host(room = ROOM_A) {
  const h = open(`/rooms/${room}/host`);
  assert.equal(await h.opened, true);
  await until(h.log, () => h.log.messages.length >= 1);
  assert.equal(text(h.log.messages[0]), '{"type":"ready"}');
  return h;
}

async function guest(room = ROOM_A) {
  const g = open(`/rooms/${room}/guest`);
  assert.equal(await g.opened, true);
  await until(g.log, () => g.log.messages.length >= 1);
  assert.equal(text(g.log.messages[0]), '{"type":"ready"}');
  return g;
}

describe("relay", () => {
  it("serves /healthz", async () => {
    const res = await fetch(`http://127.0.0.1:${server.address().port}/healthz`);
    assert.equal(res.status, 200);
  });

  it("rejects missing, foreign and near-miss origins", async () => {
    for (const origin of [null, OTHER_ORIGIN, `${ORIGIN}/`, ORIGIN.toUpperCase()]) {
      const c = open(`/rooms/${ROOM_A}/host`, origin);
      assert.equal(await c.opened, 403, String(origin));
    }
    // A rejected attempt must not have created a room.
    const g = open(`/rooms/${ROOM_A}/guest`);
    assert.equal(await g.opened, 404);
  });

  it("rejects malformed paths, duplicate hosts and unknown rooms", async () => {
    assert.equal(await open("/rooms/ABC/host").opened, 404);
    assert.equal(await open(`/rooms/${"A".repeat(32)}/host`).opened, 404);
    assert.equal(await open(`/rooms/${ROOM_A}/other`).opened, 404);
    assert.equal(await open(`/rooms/${ROOM_A}/guest`).opened, 404);
    await host();
    assert.equal(await open(`/rooms/${ROOM_A}/host`).opened, 409);
  });

  it("notifies only the host when a late guest joins", async () => {
    const h = await host();
    const g1 = await guest();
    await until(h.log, () => h.log.messages.length >= 2);
    assert.equal(text(h.log.messages[1]), '{"type":"peer-joined"}');
    const g2 = await guest();
    await until(h.log, () => h.log.messages.length >= 3);
    assert.equal(text(h.log.messages[2]), '{"type":"peer-joined"}');
    await settle();
    assert.equal(g1.log.messages.length, 1);
    assert.equal(g2.log.messages.length, 1);
  });

  it("relays binary frames to others, never echoing to the sender", async () => {
    const h = await host();
    const g1 = await guest();
    const g2 = await guest();
    const payload = Buffer.from([0, 1, 2, 3, 255]);
    g1.ws.send(payload);
    await until(g2.log, () => g2.log.messages.length >= 2);
    await until(h.log, () => h.log.messages.length >= 4);
    for (const peer of [h, g2]) {
      const m = peer.log.messages.at(-1);
      assert.equal(m.isBinary, true);
      assert.deepEqual(Buffer.from(m.data), payload);
    }
    await settle();
    assert.equal(g1.log.messages.length, 1); // only "ready"
    h.ws.send(payload);
    await until(g1.log, () => g1.log.messages.length >= 2);
    assert.equal(h.log.messages.length, 4);
  });

  it("does not leak traffic across rooms", async () => {
    const hA = await host(ROOM_A);
    const hB = await host(ROOM_B);
    const gA = await guest(ROOM_A);
    const gB = await guest(ROOM_B);
    gA.ws.send(Buffer.from("secret"));
    await until(hA.log, () => hA.log.messages.length >= 3);
    await settle();
    assert.equal(hB.log.messages.length, 2); // ready + peer-joined
    assert.equal(gB.log.messages.length, 1);
  });

  it("closes a client that sends text frames", async () => {
    const h = await host();
    h.ws.send("hello");
    await until(h.log, () => h.log.closed);
    assert.equal(h.log.closed.code, 1003);
  });

  it("closes the connection on oversize messages", async () => {
    await new Promise((resolve) => server.close(resolve));
    server = createRelayServer({ allowedOrigins: [ORIGIN], maxMessageBytes: 16 });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    base = `ws://127.0.0.1:${server.address().port}`;
    const h = await host();
    h.ws.send(Buffer.alloc(32));
    await until(h.log, () => h.log.closed);
    assert.equal(h.log.closed.code, 1009);
  });

  it("closes guests with 4001 when the host leaves, and the room is gone", async () => {
    const h = await host();
    const g = await guest();
    h.ws.close();
    await until(g.log, () => g.log.closed);
    assert.deepEqual(g.log.closed, { code: 4001, reason: "Room ended" });
    assert.equal(await open(`/rooms/${ROOM_A}/guest`).opened, 404);
    // Room id can be reused by a new host afterwards.
    await host();
  });

  it("limits frame bursts from a peer", async () => {
    await new Promise((resolve) => server.close(resolve));
    server = createRelayServer({ allowedOrigins: [ORIGIN], maxFramesPerSecond: 2 });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    base = `ws://127.0.0.1:${server.address().port}`;
    const h = await host();
    for (let i = 0; i < 3; i++) h.ws.send(Buffer.from([i]));
    await until(h.log, () => h.log.closed);
    assert.equal(h.log.closed.code, 1008);
  });

  it("enforces room and connection limits", async () => {
    await new Promise((resolve) => server.close(resolve));
    server = createRelayServer({ allowedOrigins: [ORIGIN], maxRooms: 1, maxPeersPerRoom: 2 });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    base = `ws://127.0.0.1:${server.address().port}`;
    await host(ROOM_A);
    assert.equal(await open(`/rooms/${ROOM_B}/host`).opened, 503);
    await guest(ROOM_A);
    assert.equal(await open(`/rooms/${ROOM_A}/guest`).opened, 503);
  });

  it("limits rooms per address and ignores address headers from untrusted clients", async () => {
    await new Promise((resolve) => server.close(resolve));
    server = createRelayServer({ allowedOrigins: [ORIGIN], maxRoomsPerAddress: 1 });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    base = `ws://127.0.0.1:${server.address().port}`;
    await host(ROOM_A);
    assert.equal(await open(`/rooms/${ROOM_B}/host`, ORIGIN, { "X-Real-IP": "192.0.2.1" }).opened, 503);
  });
});
