import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createRoom, importRoomKey, openRoomMessage, roomFromHash, sealRoomMessage } from '../src/liveCollaboration.ts';

test('room messages authenticate the ciphertext, invite key and room ID', async () => {
  const room = createRoom();
  assert.deepEqual(roomFromHash(`#room=v1.${room.id}.${room.secret}`), room);
  assert.equal(roomFromHash(`#room=v1.${room.id}.bad`), null);
  const key = await importRoomKey(room);
  const message = { type: 'scene', elements: [{ id: 'private-drawing-label', type: 'rectangle', version: 1, versionNonce: 1 }], files: {} };
  const frame = await sealRoomMessage(room, key, message);
  assert.deepEqual(await openRoomMessage(room, key, frame), message);
  assert.notEqual(Buffer.compare(Buffer.from(frame), Buffer.from(await sealRoomMessage(room, key, message))), 0);
  assert.doesNotMatch(Buffer.from(frame).toString(), /private-drawing-label/);

  const other = createRoom();
  await assert.rejects(openRoomMessage(room, await importRoomKey(other), frame));
  await assert.rejects(openRoomMessage({ ...room, id: other.id }, key, frame));
  const corrupt = new Uint8Array(frame.slice(0));
  corrupt[corrupt.length - 1] ^= 1;
  await assert.rejects(openRoomMessage(room, key, corrupt.buffer));
});

test('room presence messages validate peer, name, and role', async () => {
  const room = createRoom();
  const key = await importRoomKey(room);
  const peer = '12345678-1234-1234-1234-123456789abc';
  const frame = await sealRoomMessage(room, key, { type: 'presence', peer, name: '  Amber Fox  ', role: 'host' });
  assert.deepEqual(await openRoomMessage(room, key, frame), { type: 'presence', peer, name: 'Amber Fox', role: 'host' });
  for (const bad of [
    { type: 'presence', peer: 'bad', name: 'Amber Fox', role: 'host' },
    { type: 'presence', peer, name: '   ', role: 'host' },
    { type: 'presence', peer, name: 'Amber Fox', role: 'owner' },
  ]) {
    await assert.rejects(openRoomMessage(room, key, await sealRoomMessage(room, key, bad)), /Invalid live room presence/);
  }
});

test('room messages reject uncapped frames and images that load from the network', async () => {
  const room = createRoom();
  const key = await importRoomKey(room);
  await assert.rejects(sealRoomMessage(room, key, { type: 'scene', elements: [], files: {}, background: 'x'.repeat(5 * 1024 * 1024) }), /too large/);
  const frame = await sealRoomMessage(room, key, {
    type: 'scene', elements: [], files: { img: { id: 'img', dataURL: 'https://example.com/image.png' } },
  });
  await assert.rejects(openRoomMessage(room, key, frame), /Invalid live room image/);
});
