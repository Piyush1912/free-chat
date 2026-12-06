// Builds self-contained mockups: base.css and the icon set are inlined into
// each page, so the files in docs/design/mockups open on their own.
import { readFileSync, readdirSync, writeFileSync } from 'node:fs';

const here = new URL('.', import.meta.url).pathname;
const out = new URL('../', import.meta.url).pathname;
const css = readFileSync(here + 'base.css', 'utf8');

// Thin-stroke icons, 24 grid, drawn with currentColor at 1.5px.
const ICONS = {
  check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
  x: '<path d="M6 6l12 12M18 6L6 18"/>',
  chevron: '<path d="M7 10l5 5 5-5"/>',
  back: '<path d="M15 5l-7 7 7 7"/>',
  more: '<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>',
  send: '<path d="M5 12h13M13 6l6 6-6 6"/>',
  image: '<rect x="3.5" y="4.5" width="17" height="15" rx="3"/><circle cx="9" cy="10" r="1.6"/><path d="M4 17l5-4.5 4 3.5 3-2.5 4 3.5"/>',
  mic: '<rect x="9" y="3.5" width="6" height="11" rx="3"/><path d="M5.5 11a6.5 6.5 0 0013 0M12 17.5V21"/>',
  room: '<path d="M4 6.5h16M4 12h16M4 17.5h10"/>',
  people: '<circle cx="9" cy="8.5" r="3.2"/><path d="M3.5 19c.6-3.2 2.8-5 5.5-5s4.9 1.8 5.5 5"/><circle cx="17" cy="9.5" r="2.4"/><path d="M16 14.2c2.5.1 4 1.7 4.5 4.3"/>',
  chat: '<path d="M4.5 6.5a2 2 0 012-2h11a2 2 0 012 2v8a2 2 0 01-2 2H10l-4.5 3.5v-3.5h0a2 2 0 01-1-1.7z"/>',
  knock: '<path d="M7 20V9.5a1.5 1.5 0 013 0V12m0-4.5a1.5 1.5 0 013 0V12m0-3.5a1.5 1.5 0 013 0V12m0-1.5a1.5 1.5 0 013 0V15a5 5 0 01-5 5h-2.5A4.5 4.5 0 017 15.5"/>',
  lock: '<rect x="5" y="10.5" width="14" height="10" rx="2.5"/><path d="M8 10.5V8a4 4 0 018 0v2.5"/>',
  eye: '<path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"/><circle cx="12" cy="12" r="3"/>',
  eyeoff: '<path d="M4 4l16 16M10 6c.6-.1 1.3-.2 2-.2 6 0 9.5 6.2 9.5 6.2a17 17 0 01-2.7 3.4M6.6 7.4A16 16 0 002.5 12S6 18.5 12 18.5c1.6 0 3-.4 4.2-1"/>',
  shield: '<path d="M12 3.5l7 2.8v5.4c0 4.3-3 7.7-7 8.8-4-1.1-7-4.5-7-8.8V6.3z"/>',
  alert: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5v5.5M12 16.2v.1"/>',
  door: '<path d="M13 4.5H6.5v15H13M10 12h10M16.5 8.5L20 12l-3.5 3.5"/>',
  flag: '<path d="M6 21V4.5M6 5h10.5l-2 4 2 4H6"/>',
  block: '<circle cx="12" cy="12" r="8.5"/><path d="M6 6l12 12"/>',
  pin: '<path d="M12 21s6.5-5.8 6.5-11a6.5 6.5 0 00-13 0c0 5.2 6.5 11 6.5 11z"/><circle cx="12" cy="10" r="2.3"/>',
  user: '<circle cx="12" cy="8.5" r="3.5"/><path d="M5 20c.8-3.8 3.6-6 7-6s6.2 2.2 7 6"/>',
  wifi: '<path d="M3 9.5a13 13 0 0118 0M6.5 13a8 8 0 0111 0M10 16.5a3 3 0 014 0"/><path d="M4 4l16 16"/>',
  clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>',
  arrowdown: '<path d="M12 5v14M6 13l6 6 6-6"/>',
};
const icon = (name, cls = '') => `<svg class="i ${cls}" viewBox="0 0 24 24" aria-hidden="true">${ICONS[name]}</svg>`;

const fill = (html) => html
  .replace(/\{\{i:(\w+)(?: (\w+))?\}\}/g, (_, n, c) => icon(n, c))
  .replace(/\{\{f:(\w+)\}\}/g, (_, n) => `faces/${n}.svg`);

for (const file of readdirSync(here + 'pages')) {
  const src = readFileSync(here + 'pages/' + file, 'utf8');
  const [, title] = src.match(/^<!--\s*(.+?)\s*-->/);
  const body = fill(src.replace(/^<!--.*?-->\n/, ''));
  const style = (src.match(/<style>([\s\S]*?)<\/style>/) || [, ''])[1];
  const page = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<title>${title}</title>
<style>
${css}
${style}
</style>
</head>
${body.replace(/<style>[\s\S]*?<\/style>\n?/, '')}
</html>
`;
  writeFileSync(out + file, page);
  console.log('wrote', file);
}
