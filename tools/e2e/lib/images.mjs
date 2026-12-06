// Test images made in memory, so the suite ships no binary files.

import { deflateSync } from 'node:zlib';

const CRC_TABLE = Array.from({ length: 256 }, (_, n) => {
  let c = n;
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  return c >>> 0;
});

function crc32(buf) {
  let c = 0xffffffff;
  for (const b of buf) c = CRC_TABLE[(c ^ b) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

function chunk(type, data) {
  const len = Buffer.alloc(4);
  len.writeUInt32BE(data.length);
  const body = Buffer.concat([Buffer.from(type, 'ascii'), data]);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(body));
  return Buffer.concat([len, body, crc]);
}

// pngImage is a size x size PNG in two colours, different per seed, so
// two uploads are never the same file.
export function pngImage(seed = 1, size = 64) {
  const header = Buffer.alloc(13);
  header.writeUInt32BE(size, 0);
  header.writeUInt32BE(size, 4);
  header[8] = 8; // bit depth
  header[9] = 2; // RGB
  const rows = [];
  for (let y = 0; y < size; y++) {
    const row = Buffer.alloc(1 + size * 3);
    for (let x = 0; x < size; x++) {
      const on = ((x >> 3) + (y >> 3) + seed) % 2;
      row.set(on ? [200, (seed * 37) % 256, 80] : [30, 40, (seed * 91) % 256], 1 + x * 3);
    }
    rows.push(row);
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', header),
    chunk('IDAT', deflateSync(Buffer.concat(rows))),
    chunk('IEND', Buffer.alloc(0)),
  ]);
}

// photoFile is a file for setInputFiles.
export const photoFile = (seed) => ({ name: `photo-${seed}.png`, mimeType: 'image/png', buffer: pngImage(seed) });

// notAnImage claims to be a PNG but is text; the server answers 415.
export const notAnImage = () => ({ name: 'notes.png', mimeType: 'image/png', buffer: Buffer.from('this is not a picture at all\n'.repeat(20)) });

// heicPhoto starts like an iPhone camera photo: an ISO media "ftyp" box
// with the heic brand. The server refuses HEIC with its own message.
export const heicPhoto = () => {
  const head = Buffer.alloc(24);
  head.writeUInt32BE(24, 0);
  head.write('ftypheic', 4, 'latin1');
  head.write('mif1heic', 16, 'latin1');
  return { name: 'IMG_0001.HEIC', mimeType: 'image/heic', buffer: Buffer.concat([head, Buffer.alloc(2000)]) };
};

// animatedGif is a 1 x 1 GIF with two frames, so the server keeps it
// animated.
export function animatedGif() {
  const frame = (pixelData) => [
    0x21, 0xf9, 0x04, 0x00, 0x0a, 0x00, 0x00, 0x00, // graphic control: 0.1 s
    0x2c, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, // image descriptor
    0x02, 0x02, ...pixelData, 0x00, // LZW: clear, one pixel, end
  ];
  const bytes = [
    ...Buffer.from('GIF89a'), 0x01, 0x00, 0x01, 0x00, 0x80, 0x00, 0x00,
    0x00, 0x00, 0x00, 0xff, 0xff, 0xff, // two colours
    0x21, 0xff, 0x0b, ...Buffer.from('NETSCAPE2.0'), 0x03, 0x01, 0x00, 0x00, 0x00,
    ...frame([0x44, 0x01]), ...frame([0x4c, 0x01]),
    0x3b,
  ];
  return { name: 'moving.gif', mimeType: 'image/gif', buffer: Buffer.from(bytes) };
}

// hugeImage is over the 10 MB upload limit.
export const hugeImage = () => ({ name: 'huge.png', mimeType: 'image/png', buffer: Buffer.concat([pngImage(3), Buffer.alloc(11 * 1024 * 1024)]) });
