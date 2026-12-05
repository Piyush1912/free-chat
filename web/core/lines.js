// Drift: room lines in their short form (internal/chat/protocol.go,
// roomLineFrame). Every member gets every line, so the server sends an
// array, ["c", id, room_id, sender_id, name, content, image, filtered],
// and lineFromCompact turns it back into the chat frame the rest of the
// app reads.

// Ids are milliseconds since the start of 2026 above a 12-bit sequence
// (internal/id), so a line's time is in its id and is not sent. Ids stay
// below 2^53 until about 2095, so plain numbers hold them exactly.
const ID_EPOCH_MS = Date.UTC(2026, 0, 1);
const SEQ_SPAN = 4096;

// idTime is the Unix second an id was made in.
export const idTime = (id) => Math.floor((ID_EPOCH_MS + Math.floor(id / SEQ_SPAN)) / 1000);

export const isCompactLine = (frame) => Array.isArray(frame) && frame[0] === 'c';

export function lineFromCompact([, id, roomId, senderId, name, content, image, filtered]) {
  const line = { type: 'chat', id, room_id: roomId, sender_id: senderId, name, ts: idTime(id) };
  if (content) line.content = content;
  if (image) line.image = image;
  if (filtered) line.filtered = true;
  return line;
}
