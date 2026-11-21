// Pages anyone can open: the landing pages, terms and privacy, robots.txt,
// sitemap.xml, and the faces page. Any console error fails the test.

import { assert, seen, until } from '../lib/check.mjs';
import { test } from '../lib/suite.mjs';

const PAGES = [
  ['PUBLIC-2', '/chat-with-strangers'], ['PUBLIC-3', '/anonymous-chat'], ['PUBLIC-4', '/talk-to-strangers'],
  ['PUBLIC-5', '/random-chat'], ['PUBLIC-6', '/terms'], ['PUBLIC-7', '/privacy'],
];

export default [
  test('public: landing, terms and privacy pages load cleanly', PAGES.map(([id]) => id), async (t) => {
    const p = await t.person({ label: 'Rex', kind: 'visitor' });
    for (const [, path] of PAGES) {
      t.step(path);
      const res = await p.page.goto(path);
      assert(res.status() === 200, `${path} answered ${res.status()}`);
      await seen(p.page, 'h1');
      assert((await p.page.title()).length > 10, `${path} has no real title`);
      const canonical = await p.page.locator('link[rel=canonical]').getAttribute('href');
      assert(canonical?.endsWith(path), `${path} canonical is ${canonical}`);
      assert(await p.page.locator('meta[name=description]').count() === 1, `${path} has no description`);
    }
  }),

  test('public: robots.txt and sitemap.xml', ['PUBLIC-8', 'PUBLIC-9'], async (t) => {
    const p = await t.person({ label: 'Sid', kind: 'visitor' });
    const robots = await (await p.page.request.get('/robots.txt')).text();
    for (const rule of ['Disallow: /admin', 'Disallow: /media/', 'Disallow: /ws', 'Disallow: /auth/']) assert(robots.includes(rule), `robots.txt lacks ${rule}`);
    // A sitemap needs full URLs, so the server makes one only when
    // PUBLIC_URL is set; robots.txt then names it.
    const res = await p.page.request.get('/sitemap.xml');
    if (res.status() === 404) {
      assert(!robots.includes('Sitemap:'), 'robots.txt names a sitemap the server does not serve');
      return;
    }
    const sitemap = await res.text();
    assert(robots.includes('Sitemap:'), 'robots.txt does not name the sitemap');
    for (const path of [...PAGES.map(([, x]) => x), '/faces']) assert(sitemap.includes(`${path}</loc>`), `sitemap.xml lacks ${path}`);
  }),

  test('public: the faces page', ['PUBLIC-10', 'PUBLIC-11', 'PUBLIC-12', 'PUBLIC-13', 'PUBLIC-14'], async (t) => {
    const p = await t.person({ label: 'Tia', kind: 'visitor' });
    await p.page.goto('/faces');
    const face = () => p.page.locator('#big-face').getAttribute('src');
    await until(async () => (await face())?.includes('night_owl'), 'the default face');
    await p.page.fill('#name', 'moon_walker');
    await until(async () => (await face())?.includes('moon_walker'), 'the face for a typed name');
    const before = await face();
    await p.page.locator('#gender .chip[data-v="male"]').click();
    await until(async () => (await face()) !== before && (await face()).includes('/male/'), 'the face for another gender');
    const wall = () => p.page.locator('#wall .tile span').allInnerTexts();
    const first = await wall();
    await p.page.click('#shuffle');
    await until(async () => (await wall()).join() !== first.join(), 'new names on the wall');
    await p.page.click('#enter-as');
    await seen(p.page, 'form.make-card');
    assert(await p.page.inputValue('form.make-card input[name=name]') === 'moon_walker', 'Use this name did not fill the name');
  }),
];
