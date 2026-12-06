// Drift: reports this page's JavaScript errors to the server, so a bug
// that breaks the page for some people shows on the control panel
// (internal/clienterrors). Only the error and where it was thrown go out,
// never what anyone typed. Each kind once per page load, five at most.

const MAX_REPORTS = 5;
const sent = new Set();

// reportError sends one error. sendBeacon still delivers while the page
// is closing, and never holds up anything on screen.
export function reportError(message, source) {
  const key = `${message} ${source}`;
  if (!message || sent.has(key) || sent.size >= MAX_REPORTS || !navigator.sendBeacon) return;
  sent.add(key);
  navigator.sendBeacon('/client-errors', new Blob([JSON.stringify({ message, source })], { type: 'application/json' }));
}

// sourceOf is where an error was thrown, as "file line:column".
const sourceOf = (file, line, col) => (file ? `${file} ${line || 0}:${col || 0}` : '');

addEventListener('error', (e) => {
  // A failed image or script load is an error event with no message:
  // those are network trouble, not a bug in the page.
  if (!e.message) return;
  reportError(String(e.message), sourceOf(e.filename, e.lineno, e.colno));
});

addEventListener('unhandledrejection', (e) => {
  const why = e.reason;
  // A refused request (api.js) has a status: the server said no, the page
  // is working as designed.
  if (why && typeof why === 'object' && 'status' in why) return;
  const where = String(why?.stack || '').split('\n').find((l) => l.includes('/'))?.match(/(\/[^\s)]+):(\d+):(\d+)/);
  reportError(`Unhandled: ${why?.message || String(why)}`, where ? sourceOf(where[1], where[2], where[3]) : '');
});
