// Drift: the order the report queue is worked in. Harm to a child or an
// intimate image shared without consent comes first, whatever its age;
// within a level, the longest waiting first. Pure, so it is unit-tested
// (tools/e2e/unit/queue.test.mjs).

// SEVERITY ranks report reasons, most urgent first.
export const SEVERITY = ['underage', 'nudity', 'violence', 'hate', 'harassment', 'scam', 'spam', 'other'];

// LOOK_WITHIN_MS is the target for a first look at a report: past it, the
// card says how long it has waited, in red.
export const LOOK_WITHIN_MS = 60 * 60 * 1000;

const rank = (reason) => {
  const i = SEVERITY.indexOf(reason);
  return i < 0 ? SEVERITY.length : i;
};

// groupRank is the most urgent reason among a group's reports.
const groupRank = (group) => Math.min(...group.map((r) => rank(r.reason)));

// oldest is when the first report in a group came in, in ms.
export const oldest = (group) => Math.min(...group.map((r) => Date.parse(r.created_at)));

// queueOrder sorts groups (one per reported thing) for the desk.
export function queueOrder(groups) {
  return [...groups].sort((a, b) => groupRank(a) - groupRank(b) || oldest(a) - oldest(b));
}

// isOverdue says whether a group has waited past LOOK_WITHIN_MS at now.
export const isOverdue = (group, now) => now - oldest(group) > LOOK_WITHIN_MS;
