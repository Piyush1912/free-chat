// Screenshots every mockup at 375x812 and 1280x800 and checks each one:
// no horizontal scroll, no visible element sticking out past the right edge.
// Boards (pages with .board) are shot full length; app screens at viewport size.
// Frames marked data-shot are also saved one by one into ../thumbs for the
// flow board.
//
//   node shot.mjs [page.html ...]
import { readdirSync, mkdirSync } from 'node:fs';

const { chromium } = await import(new URL('../../../../tools/e2e/node_modules/playwright-core/index.mjs', import.meta.url));
const dir = new URL('../', import.meta.url).pathname;
const thumbs = dir + 'thumbs/';
mkdirSync(thumbs, { recursive: true });
const SIZES = [[375, 812], [1280, 800]];
const pages = process.argv.slice(2).length ? process.argv.slice(2)
  : readdirSync(dir).filter((f) => f.endsWith('.html') && f !== 'flows.html');
pages.push(...(process.argv.slice(2).length ? [] : ['flows.html']));

const browser = await chromium.launch();

// shootThumbs saves small 1x pictures for the flow board: the whole phone
// screen for app pages, each [data-shot] frame for boards.
async function shootThumbs(file, name, isBoard) {
  const page = await browser.newPage({ viewport: { width: 375, height: 812 }, deviceScaleFactor: 1 });
  await page.goto('file://' + dir + file);
  await page.evaluate(() => document.fonts.ready);
  if (!isBoard) await page.screenshot({ path: `${thumbs}${name}.png` });
  for (const frame of await page.$$('[data-shot]')) {
    const id = await frame.getAttribute('data-shot');
    await (await frame.$('.frame__body')).screenshot({ path: `${thumbs}${id}.png` });
  }
  await page.close();
}
let problems = 0;
for (const file of pages) {
  const name = file.replace(/\.html$/, '');
  for (const [w, h] of SIZES) {
    const page = await browser.newPage({ viewport: { width: w, height: h }, deviceScaleFactor: w < 500 ? 2 : 1 });
    await page.goto('file://' + dir + file);
    await page.evaluate(() => document.fonts.ready);
    await page.waitForTimeout(150);
    const report = await page.evaluate(() => {
      const doc = document.documentElement;
      const out = [];
      if (doc.scrollWidth > doc.clientWidth) out.push(`page scrolls sideways: ${doc.scrollWidth} > ${doc.clientWidth}`);
      for (const el of document.querySelectorAll('body *')) {
        const r = el.getBoundingClientRect();
        if (!r.width || getComputedStyle(el).visibility === 'hidden') continue;
        if (el.closest('.scroll, .board__frames')) continue;
        if (r.right > doc.clientWidth + 1) out.push(`${el.tagName.toLowerCase()}.${[...el.classList].join('.')} right edge ${Math.round(r.right)}`);
      }
      return { out: out.slice(0, 5), board: !!document.querySelector('.board') };
    });
    for (const p of report.out) { problems++; console.log(`${file} @${w}: ${p}`); }
    await page.screenshot({ path: `${dir}${name}-${w}.png`, fullPage: report.board });
    await page.close();
    if (w === 375 && file !== 'flows.html') await shootThumbs(file, name, report.board);
  }
  console.log('shot', name);
}
await browser.close();
console.log(problems ? `${problems} problems` : 'no problems found');
process.exitCode = problems ? 1 : 0;
