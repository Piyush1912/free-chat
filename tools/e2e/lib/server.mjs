// A Drift server of the suite's own: built from this checkout, started on
// a free port, and stopped at the end. It reads .env like any dev server
// and shares its database. BEHIND_PROXY lets each test person come from
// its own made-up address, so sign-up limits do not get in the way.

import { spawn, execFileSync } from 'node:child_process';
import { createWriteStream } from 'node:fs';
import { createServer } from 'node:net';
import { setTimeout as sleep } from 'node:timers/promises';

const READY_TIMEOUT_MS = 30000;

// buildServer compiles cmd/server into binPath.
export function buildServer(repoDir, binPath) {
  execFileSync('go', ['build', '-o', binPath, './cmd/server'], { cwd: repoDir, stdio: 'inherit' });
}

// freePort asks the OS for a port nobody is listening on.
export function freePort() {
  return new Promise((resolve, reject) => {
    const srv = createServer();
    srv.unref();
    srv.on('error', reject);
    srv.listen(0, '127.0.0.1', () => {
      const { port } = srv.address();
      srv.close(() => resolve(port));
    });
  });
}

// SUITE_ENV are the settings this run needs on top of .env. godotenv never
// overrides a variable that is already set, so these win, even when empty.
// METRICS_ADDR and PPROF_ADDR are emptied so a dev server already on those
// ports is left alone. LETTER_DELAY is the shortest the server allows.
// REJOIN_GRACE is short so a chat with someone who left ends within the
// tests' 8 second wait, not after the default 45 seconds.
// EXTRA_EMAIL_DOMAINS lets test accounts use @e2e.example.test.
// CALM_SIGNUPS is high: the suite's own burst of sign-ups is no surge.
// ADMIN_* make a fresh admin for this run (the server creates it at start),
// so the staff tests run against the real server, two-step and all. A new
// email each run: a run that stops half way never leaves the next one an
// admin whose two-step secret nobody knows.
const adminDigits = String(Math.floor(Math.random() * 1e8)).padStart(8, '0');
export const SUITE_ADMIN = {
  email: `e2e-admin-${adminDigits}@e2e.example.test`,
  password: `pw-admin-${adminDigits}-${Math.random().toString(36).slice(2, 10)}`,
  name: `e2e_admin_${adminDigits}`,
};
const SUITE_ENV = {
  BEHIND_PROXY: 'true', METRICS_ADDR: '', PPROF_ADDR: '', LETTER_DELAY: '60', REJOIN_GRACE: '4',
  EXTRA_EMAIL_DOMAINS: 'e2e.example.test', CALM_SIGNUPS: '100000',
  ADMIN_EMAIL: SUITE_ADMIN.email, ADMIN_PASSWORD: SUITE_ADMIN.password, ADMIN_NAME: SUITE_ADMIN.name, STAFF_TWO_STEP: 'true',
};

// startServer runs binPath from repoDir and resolves once it answers.
export async function startServer({ repoDir, binPath, port, logPath }) {
  const log = createWriteStream(logPath);
  const child = spawn(binPath, [], {
    cwd: repoDir,
    env: { ...process.env, ...SUITE_ENV, SERVER_PORT: String(port) },
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  child.stdout.pipe(log);
  child.stderr.pipe(log);
  let exited = null;
  child.on('exit', (code) => { exited = code; });

  const base = `http://127.0.0.1:${port}`;
  const deadline = Date.now() + READY_TIMEOUT_MS;
  while (Date.now() < deadline) {
    if (exited !== null) throw new Error(`server exited with code ${exited}; see ${logPath}`);
    try {
      const res = await fetch(`${base}/robots.txt`);
      if (res.ok) return { base, stop: () => stopServer(child) };
    } catch { /* not listening yet */ }
    await sleep(200);
  }
  child.kill('SIGKILL');
  throw new Error(`server did not answer within ${READY_TIMEOUT_MS} ms; see ${logPath}`);
}

async function stopServer(child) {
  if (child.exitCode !== null) return;
  child.kill('SIGTERM');
  for (let i = 0; i < 50 && child.exitCode === null; i++) await sleep(100);
  if (child.exitCode === null) child.kill('SIGKILL');
}
