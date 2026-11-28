// Drift: times as people read them. Pure functions of a unix time (seconds)
// and, where it matters, the current time in milliseconds.

export const DAY_MS = 86400000;

function minutesSince(unix) {
  if (!unix) return 0;
  return Math.max(0, Math.floor((Date.now() / 1000 - unix) / 60));
}

// hereFor is how long someone has been online, for the pill on their card.
export function hereFor(unix) {
  const m = minutesSince(unix);
  return m < 1 ? 'just in' : m < 60 ? `here ${m}m` : `here ${Math.floor(m / 60)}h`;
}

// One formatter for every timestamp: toLocaleTimeString builds a new one
// per call, and every feed line and bubble shows a time.
const CLOCK = new Intl.DateTimeFormat([], { hour: '2-digit', minute: '2-digit' });

export function clock(unix) {
  return CLOCK.format(unix * 1000);
}

// isSameDay compares calendar days in the viewer's time zone, not 24-hour spans.
export const isSameDay = (aMs, bMs) => new Date(aMs).toDateString() === new Date(bMs).toDateString();

// isWithinDays: unix (seconds) is less than days old at nowMs.
export const isWithinDays = (unix, days, nowMs) => nowMs - unix * 1000 < days * DAY_MS;

// dayLabel says when, the way people do: earlier today, yesterday, or the day.
export function dayLabel(unix, now = Date.now()) {
  if (isSameDay(unix * 1000, now)) return 'earlier today';
  if (isSameDay(unix * 1000, now - DAY_MS)) return 'yesterday';
  return `on ${new Date(unix * 1000).toLocaleDateString([], { weekday: 'long', month: 'short', day: 'numeric' })}`;
}
