// Authenticator codes for the staff tests: the same RFC 6238 maths an app
// runs (internal/twostep/totp.go), so the suite can sign in as staff.

import { createHmac } from 'node:crypto';

const ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';

function base32ToBytes(text) {
  let bits = 0;
  let value = 0;
  const out = [];
  for (const ch of text.replace(/\s/g, '').toUpperCase()) {
    value = (value << 5) | ALPHABET.indexOf(ch);
    bits += 5;
    if (bits >= 8) {
      out.push((value >>> (bits - 8)) & 0xff);
      bits -= 8;
    }
  }
  return Buffer.from(out);
}

const stepNow = () => Math.floor(Date.now() / 30000);

export function codeAt(secret, step) {
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(step));
  const sum = createHmac('sha1', base32ToBytes(secret)).update(msg).digest();
  const offset = sum[sum.length - 1] & 0x0f;
  return String((sum.readUInt32BE(offset) & 0x7fffffff) % 1e6).padStart(6, '0');
}

// createAuthenticator hands out codes the way a person reads them off the
// app, but never one the server already took: each code works once, and
// the server accepts one step ahead, so a second code within the same 30
// seconds is the next step's, and a third waits for time to move on.
export function createAuthenticator(secret) {
  let used = 0;
  return {
    secret,
    async nextCode() {
      while (Math.max(used + 1, stepNow()) > stepNow() + 1) await new Promise((r) => setTimeout(r, 500));
      used = Math.max(used + 1, stepNow());
      return codeAt(secret, used);
    },
  };
}
