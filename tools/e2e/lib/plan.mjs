// The coverage ids come from docs/test-plan.md, so the plan stays the one
// list: a move added there shows up here as "not covered" until a test
// walks it.

import { readFileSync } from 'node:fs';

// A table row that starts with an id: | REPORT-6 | sending | 5xx | failed | ... |
const ROW = /^\|\s*([A-Z]+-\d+)\s*\|\s*([^|]*?)\s*\|\s*([^|]*?)\s*\|\s*([^|]*?)\s*\|/;

// planMoves is every move in the plan, in order: { id, from, event, to }.
export function planMoves(planPath) {
  const moves = [];
  for (const line of readFileSync(planPath, 'utf8').split('\n')) {
    const m = ROW.exec(line);
    if (m) moves.push({ id: m[1], from: m[2], event: m[3], to: m[4] });
  }
  return moves;
}
