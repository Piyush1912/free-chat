// Drift end-to-end suite. It builds and starts a server of its own, drives
// real browsers through every screen, and prints which moves of
// docs/test-plan.md passed, failed or are not covered yet.
//
// Usage: node tools/e2e/run.mjs [--bin PATH] [--no-build] [--only TEXT]
//            [--headed] [--log PATH] [--out FILE]

import { readdirSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { launchBrowser } from './lib/browser.mjs';
import { planMoves } from './lib/plan.mjs';
import { buildServer, freePort, startServer } from './lib/server.mjs';
import { createTestContext } from './lib/suite.mjs';
import { NOT_COVERED } from './lib/uncovered.mjs';

const HERE = dirname(fileURLToPath(import.meta.url));
const REPO = resolve(HERE, '../..');
const PLAN = join(REPO, 'docs/test-plan.md');

function parseArgs(argv) {
  const opts = { bin: join(tmpdir(), 'drift-e2e-server'), build: true, only: '', headed: false, log: join(tmpdir(), 'drift-e2e-server.log'), out: '' };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--bin') opts.bin = resolve(argv[++i]);
    else if (a === '--no-build') opts.build = false;
    else if (a === '--only') opts.only = argv[++i];
    else if (a === '--headed') opts.headed = true;
    else if (a === '--log') opts.log = resolve(argv[++i]);
    else if (a === '--out') opts.out = resolve(argv[++i]);
    else throw new Error(`unknown argument ${a}`);
  }
  return opts;
}

async function loadTests(only) {
  const dir = join(HERE, 'tests');
  const all = [];
  for (const file of readdirSync(dir).filter((f) => f.endsWith('.mjs')).sort()) {
    const mod = await import(pathToFileURL(join(dir, file)).href);
    for (const tc of mod.default) all.push({ ...tc, file });
  }
  return only ? all.filter((tc) => tc.name.includes(only) || tc.file.includes(only)) : all;
}

function withTimeout(promise, ms, what) {
  let timer;
  const timeout = new Promise((_, reject) => { timer = setTimeout(() => reject(new Error(`${what} took over ${ms} ms`)), ms); });
  return Promise.race([promise, timeout]).finally(() => clearTimeout(timer));
}

// runOne runs a test and returns its result. Console and page errors fail
// it even when every check passed.
async function runOne(tc, env) {
  const t = createTestContext(env);
  const started = Date.now();
  let failure = null;
  try {
    await withTimeout(tc.run(t), tc.timeout, tc.name);
  } catch (ex) {
    failure = ex.message.split('\n')[0];
  }
  const errors = t.errors();
  await t.closeAll();
  if (!failure && errors.length) failure = errors.slice(0, 3).join(' | ');
  return { name: tc.name, file: tc.file, covers: tc.covers, bug: tc.bug, ms: Date.now() - started, failure, lastStep: t.steps.at(-1) };
}

function statusOf(result) {
  if (!result.failure) return result.bug ? 'passed (known bug gone?)' : 'passed';
  return result.bug ? `failed (known bug ${result.bug})` : 'failed';
}

// coverage maps each plan id to what the run says about it. A failure in
// any test that covers an id wins over a pass.
function coverage(moves, results) {
  const byId = new Map(moves.map((m) => [m.id, null]));
  // Two rows with one id would let a test claim the wrong move.
  if (byId.size !== moves.length) {
    const twice = moves.map((m) => m.id).filter((id, i, all) => all.indexOf(id) !== i);
    throw new Error(`docs/test-plan.md has these ids twice: ${[...new Set(twice)].join(', ')}`);
  }
  for (const r of results) {
    for (const { id, via } of r.covers) {
      if (!byId.has(id)) throw new Error(`${r.name} covers ${id}, which is not in docs/test-plan.md`);
      const status = !r.failure ? (via ? `passed (${via})` : 'passed') : r.bug ? `failed (known bug ${r.bug})` : 'failed';
      const prev = byId.get(id);
      if (!prev || (status === 'failed' && !prev.status.startsWith('failed')) || (prev.status.startsWith('passed (') && status === 'passed')) {
        byId.set(id, { status, test: r.name });
      }
    }
  }
  return moves.map((m) => byId.get(m.id)
    ? { ...m, ...byId.get(m.id) }
    : { ...m, status: 'not covered', test: NOT_COVERED[m.id] || 'no test yet' });
}

function coverageTable(rows) {
  const lines = ['| id | move | status | test or reason |', '| --- | --- | --- | --- |'];
  for (const r of rows) lines.push(`| ${r.id} | ${r.from} -> ${r.event} -> ${r.to} | ${r.status} | ${r.test} |`);
  return lines.join('\n');
}

function countBy(rows) {
  const counts = {};
  for (const r of rows) {
    const key = r.status.startsWith('passed') ? 'passed' : r.status;
    counts[key] = (counts[key] || 0) + 1;
  }
  return counts;
}

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  const moves = planMoves(PLAN);
  const tests = await loadTests(opts.only);
  const started = Date.now();
  if (opts.build) buildServer(REPO, opts.bin);
  const port = await freePort();
  const server = await startServer({ repoDir: REPO, binPath: opts.bin, port, logPath: opts.log });
  const browser = await launchBrowser({ headed: opts.headed });
  console.log(`server ${server.base} (log ${opts.log}), ${tests.length} tests, ${moves.length} moves in the plan\n`);

  const results = [];
  const report = (r) => {
    results.push(r);
    const where = r.failure ? `\n      ${r.failure}${r.lastStep ? `\n      last step: ${r.lastStep}` : ''}` : '';
    console.log(`${r.failure ? 'FAIL' : 'ok  '} ${(r.ms / 1000).toFixed(1).padStart(5)} s  ${r.name}${r.bug ? ` [${r.bug}]` : ''}${where}`);
  };
  const env = { browser, base: server.base };
  try {
    // Tests run one at a time, in file order. A test that mostly waits
    // starts in its turn and runs beside the ones after it.
    const waiting = [];
    for (const tc of tests) {
      if (tc.background) waiting.push(runOne(tc, env).then(report));
      else report(await runOne(tc, env));
    }
    await Promise.all(waiting);
  } finally {
    await browser.close();
    await server.stop();
  }

  const rows = coverage(moves, results);
  const table = coverageTable(rows);
  console.log(`\nCoverage\n\n${table}\n`);
  const counts = countBy(rows);
  const testCounts = { passed: results.filter((r) => !r.failure).length, failed: results.filter((r) => r.failure && !r.bug).length, knownBugs: results.filter((r) => r.failure && r.bug).length };
  console.log(`moves: ${JSON.stringify(counts)}`);
  console.log(`tests: ${JSON.stringify(testCounts)}`);
  console.log(`time: ${((Date.now() - started) / 1000).toFixed(0)} s`);
  if (opts.out) writeFileSync(opts.out, `${results.map((r) => `${statusOf(r)}\t${(r.ms / 1000).toFixed(1)} s\t${r.name}${r.failure ? `\t${r.failure}` : ''}`).join('\n')}\n\n${table}\n`);
  process.exitCode = testCounts.failed ? 1 : 0;
}

await main();
