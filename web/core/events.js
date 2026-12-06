// Drift: counts taps by name (internal/uievents), so the team can see which
// ways in and which buttons people use. Only the event name and a count
// leave the page: nothing about who, nothing typed. Counts go out once a
// minute, and when the tab is hidden or closed, in one small request.

const FLUSH_MS = 60000;
let counts = {};
let timer = 0;

// countTap counts one use of name. The names are the server's list
// (internal/uievents Names); an unknown one is dropped there.
export function countTap(name) {
  counts[name] = (counts[name] || 0) + 1;
  timer ||= setTimeout(flushTaps, FLUSH_MS);
}

function flushTaps() {
  clearTimeout(timer);
  timer = 0;
  if (!Object.keys(counts).length || !navigator.sendBeacon) return;
  navigator.sendBeacon('/events', new Blob([JSON.stringify({ events: counts })], { type: 'application/json' }));
  counts = {};
}

// A hidden tab may never come back (phones close them quietly), so what
// was counted goes now.
document.addEventListener('visibilitychange', () => { if (document.hidden) flushTaps(); });
addEventListener('pagehide', flushTaps);
