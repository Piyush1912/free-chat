// Drift: proof-of-work solver (internal/pow). Finds a nonce whose SHA-256
// of `challenge + ":" + nonce` starts with `difficulty` zero bits. It runs
// in a worker while the person fills in the entry form, so nobody waits.
//
// SHA-256 is written out here because crypto.subtle.digest is async and
// costs more per call than the hash itself at these sizes. Only the nonce
// changes between tries, so the fixed start of the message is hashed once
// and each try hashes just the last block or two, with nothing allocated:
// the first version built a new string and buffer per try and managed about
// 44,000 tries a second.

const K = new Uint32Array([
  0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
  0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
  0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
  0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
  0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
  0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
  0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
  0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
]);
const IV = [0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19];
const MAX_NONCE_DIGITS = 16; // the server accepts up to 32; 16 digits is never reached
const W = new Uint32Array(64);

// compress mixes the 64-byte block at bytes[off..off+64) into state.
function compress(state, bytes, off) {
  for (let i = 0; i < 16; i++) {
    const j = off + i * 4;
    W[i] = (bytes[j] << 24) | (bytes[j + 1] << 16) | (bytes[j + 2] << 8) | bytes[j + 3];
  }
  for (let i = 16; i < 64; i++) {
    const x = W[i - 15], y = W[i - 2];
    const s0 = ((x >>> 7) | (x << 25)) ^ ((x >>> 18) | (x << 14)) ^ (x >>> 3);
    const s1 = ((y >>> 17) | (y << 15)) ^ ((y >>> 19) | (y << 13)) ^ (y >>> 10);
    W[i] = (W[i - 16] + s0 + W[i - 7] + s1) | 0;
  }
  let a = state[0], b = state[1], c = state[2], d = state[3];
  let e = state[4], f = state[5], g = state[6], h = state[7];
  for (let i = 0; i < 64; i++) {
    const S1 = ((e >>> 6) | (e << 26)) ^ ((e >>> 11) | (e << 21)) ^ ((e >>> 25) | (e << 7));
    const t1 = (h + S1 + ((e & f) ^ (~e & g)) + K[i] + W[i]) | 0;
    const S0 = ((a >>> 2) | (a << 30)) ^ ((a >>> 13) | (a << 19)) ^ ((a >>> 22) | (a << 10));
    const t2 = (S0 + ((a & b) ^ (a & c) ^ (b & c))) | 0;
    h = g; g = f; f = e; e = (d + t1) | 0; d = c; c = b; b = a; a = (t1 + t2) | 0;
  }
  state[0] += a; state[1] += b; state[2] += c; state[3] += d;
  state[4] += e; state[5] += f; state[6] += g; state[7] += h;
}

// createHasher returns firstWord(nonceDigits, nonceLen): the first 32 bits
// of SHA-256(prefix + nonce), which is all the difficulty check needs. The
// prefix's whole blocks are hashed here, once.
function createHasher(prefix) {
  const whole = prefix.length - (prefix.length % 64);
  const head = Uint32Array.from(IV);
  for (let off = 0; off < whole; off += 64) compress(head, prefix, off);

  const rest = prefix.length - whole;
  const tail = new Uint8Array(128); // rest + nonce + padding fits in two blocks
  tail.set(prefix.subarray(whole));
  const state = new Uint32Array(8);

  return (digits, nonceLen) => {
    const used = rest + nonceLen;
    const blocks = used + 9 <= 64 ? 1 : 2;
    const end = blocks * 64;
    tail.set(digits.subarray(0, nonceLen), rest);
    tail[used] = 0x80;
    tail.fill(0, used + 1, end - 4);
    const bits = (prefix.length + nonceLen) * 8; // under 2^32: the message is short
    tail[end - 4] = bits >>> 24; tail[end - 3] = bits >>> 16; tail[end - 2] = bits >>> 8; tail[end - 1] = bits;
    state.set(head);
    compress(state, tail, 0);
    if (blocks === 2) compress(state, tail, 64);
    return state[0];
  };
}

// nextNonce adds one to the decimal number in digits[0..len) in place and
// returns its new length.
function nextNonce(digits, len) {
  for (let i = len - 1; i >= 0; i--) {
    if (digits[i] !== 0x39) { digits[i]++; return len; }
    digits[i] = 0x30;
  }
  digits.copyWithin(1, 0, len);
  digits[0] = 0x31;
  return len + 1;
}

const ascii = (s) => Uint8Array.from(s, (ch) => ch.charCodeAt(0));

// solve tries nonces 0, 1, 2... until one has `difficulty` leading zeros.
function solve(challenge, difficulty) {
  const limit = 2 ** (32 - difficulty); // the first word must be below this
  const firstWord = createHasher(ascii(`${challenge}:`));
  const digits = new Uint8Array(MAX_NONCE_DIGITS + 1);
  digits[0] = 0x30;
  for (let len = 1; ; len = nextNonce(digits, len)) {
    if (firstWord(digits, len) < limit) return String.fromCharCode(...digits.subarray(0, len));
  }
}

self.onmessage = (e) => {
  const { challenge, difficulty } = e.data;
  self.postMessage({ challenge, nonce: solve(challenge, difficulty) });
};
