// Drift: checks a line before it is sent, so a person hears "no" at once
// and keeps their words, instead of waiting for the server to refuse.
// The server makes every one of these checks too (internal/chat/safety.go,
// internal/filter/personal.go); a bot never runs this code. These are only
// the plain cases: anything subtler is left for the server.

import { toast } from '../core/dom.js';
import { state } from '../core/state.js';
import { t } from '../core/words.js';

// LINK finds the plain shapes of a web address: a scheme, "www.", a host
// with a common ending ("pics.com", "t.me/x") or one spelled out
// ("pics dot com").
const LINK = new RegExp([
  String.raw`://`,
  String.raw`\bwww\.`,
  String.raw`\b[a-z0-9-]+\.(?:com|net|org|io|ly|gg|xyz|app|dev|link|site|online|club|live|top|info|biz|tv|ru|shop|store|vip)\b`,
  String.raw`\b(?:t|wa|m)\.me\b`,
  String.raw`\b[a-z0-9-]+\s*[([]?dot[)\]]?\s*(?:com|net|org|io|in|me|co)\b`,
].join('|'), 'i');

// REPEAT_LIMIT and REPEAT_MS match the server's repeat rule: a fourth
// copy in a row within two minutes is spam.
const REPEAT_LIMIT = 3;
const REPEAT_MS = 2 * 60 * 1000;

// DEFAULT_PACE is used until hello says the server's burst limit.
const DEFAULT_PACE = { lines: 5, seconds: 5 };

const sentAt = []; // when recent lines went out, oldest first
let lastLine = { key: '', count: 0, at: 0 };

// lineKey is what makes two lines the same: words in lower case, without
// punctuation or digits (the server's lineShape).
const lineKey = (to, text) => `${to}:${text.toLowerCase().replace(/[^\p{L}\s]+/gu, ' ').split(/\s+/).filter(Boolean).join(' ')}`;

// refusalFor is why text to destination `to` must not go out now, or null.
function refusalFor(to, text, now) {
  if (LINK.test(text)) return t('noLinks');
  const pace = state.pace || DEFAULT_PACE;
  while (sentAt.length && now - sentAt[0] >= pace.seconds * 1000) sentAt.shift();
  if (sentAt.length >= pace.lines) return t('slowDown');
  const key = lineKey(to, text);
  if (key === lastLine.key && now - lastLine.at < REPEAT_MS && lastLine.count >= REPEAT_LIMIT) return t('sameLine');
  return null;
}

// noteSent records a line that went out, for the pace and repeat checks.
function noteSent(to, text, now) {
  sentAt.push(now);
  const key = lineKey(to, text);
  const same = key === lastLine.key && now - lastLine.at < REPEAT_MS;
  lastLine = { key, count: same ? lastLine.count + 1 : 1, at: now };
}

// guarded wraps a composer's onText (see submitText): a line that would be
// refused shows why and stays in the box; any other goes to onText.
export function guarded(to, onText) {
  return (text) => {
    const now = Date.now();
    const why = refusalFor(to, text, now);
    if (why) {
      toast(why, true, 'send-guard');
      return false;
    }
    const sent = onText(text);
    if (sent !== false) noteSent(to, text, now);
    return sent;
  };
}
