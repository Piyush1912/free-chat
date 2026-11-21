// Drift: the sign-up proof of work (internal/pow), solved in a worker
// while the person fills in the entry form, so it is ready by the time
// they press the button.

// createProofs keeps one solved challenge ready. warm starts solving;
// take waits for the answer and hands it over once (the server accepts
// each challenge once), or null when the server has the check off.
export function createProofs(workerURL = '/pow-worker.js') {
  let pending = null;

  const solve = (c) => new Promise((resolve, reject) => {
    const worker = new Worker(workerURL);
    worker.onmessage = (e) => { worker.terminate(); resolve(e.data); };
    worker.onerror = () => { worker.terminate(); reject(new Error('Could not check you are human. Reload and try again.')); };
    worker.postMessage(c);
  });

  // No answer at all (fetch throws "Failed to fetch") and a refusal read
  // the same to people: the check could not start.
  const unreachable = () => new Error('Could not reach Drift. Check your connection.');
  const start = () => {
    pending = fetch('/auth/challenge', { cache: 'no-store', credentials: 'omit' })
      .catch(() => Promise.reject(unreachable()))
      .then((r) => (r.ok ? r.json() : Promise.reject(unreachable())))
      .then(async (c) => ({
        proof: c.challenge ? await solve(c) : null,
        expires: c.challenge ? c.expires * 1000 : Infinity,
      }));
    pending.catch(() => { pending = null; });
    return pending;
  };

  return {
    warm() { if (!pending) start(); },
    async take() {
      let got = await (pending || start());
      // A challenge about to expire would be refused; solve a fresh one.
      if (Date.now() > got.expires - 30_000) got = await start();
      pending = null;
      return got.proof;
    },
  };
}
