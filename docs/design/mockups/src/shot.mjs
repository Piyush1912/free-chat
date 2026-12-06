// Screenshots one mockup: node shot.mjs <page.html> <out.png> <width> <height> <fullPage 0|1>.
// Uses the Playwright copy that tools/e2e already installs.
const { chromium } = await import(new URL('../../../../tools/e2e/node_modules/playwright-core/index.mjs', import.meta.url));
const [,, file, out, w, h, full] = process.argv;
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: +w, height: +h }, deviceScaleFactor: 1 });
await p.goto(new URL(file, 'file://' + process.cwd() + '/').href); await p.waitForTimeout(300);
await p.screenshot({ path: out, fullPage: full === '1' });
await b.close();
