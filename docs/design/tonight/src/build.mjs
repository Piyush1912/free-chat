// Builds the Tonight mockups. base.css and the icons are inlined into each
// page, and screens are put together only from the component macros below,
// so every frame uses the same parts a Figma file would.
//
//   node build.mjs        writes ../*.html
//
// Macros in pages/*.html:
//   {{i:name}}                      icon (only back, close, send and a few status marks)
//   {{f:name}}                      face file path
//   {{m:name size [square]}}        Mask
//   {{pc:name action}}              Person card (knock|knocked|open|women|members|nobody)
//   {{top:page}}                    Top bar (tonight|lounge|chats|none)
//   {{tabs:page}}                   Tab bar (phone)
//   {{reach:value}}                 Reach bar, closed (anyone|women|men|members|nobody)
//   {{row:name|kind|preview|time|count|current}}  Chat row
import { readFileSync, readdirSync, writeFileSync } from 'node:fs';

const here = new URL('.', import.meta.url).pathname;
const out = new URL('../', import.meta.url).pathname;
const css = readFileSync(here + 'base.css', 'utf8');

// Thin-stroke icons, 24 grid, 1.5px, currentColor. Buttons carry words; icons
// appear alone only for back, close and send.
const ICONS = {
  back: '<path d="M15 5l-7 7 7 7"/>',
  close: '<path d="M6 6l12 12M18 6L6 18"/>',
  send: '<path d="M5 12h13M13 6l6 6-6 6"/>',
  check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
  lock: '<rect x="5" y="10.5" width="14" height="10" rx="2.5"/><path d="M8 10.5V8a4 4 0 018 0v2.5"/>',
  alert: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5v5.5M12 16.2v.1"/>',
  wifi: '<path d="M3 9.5a13 13 0 0118 0M6.5 13a8 8 0 0111 0M10 16.5a3 3 0 014 0"/><path d="M4 4l16 16"/>',
  clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>',
  eye: '<path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"/><circle cx="12" cy="12" r="3"/>',
  moon: '<path d="M19 14.5A7.5 7.5 0 019.5 5a7.5 7.5 0 109.5 9.5z"/>',
  play: '<path d="M8 5.5v13l10.5-6.5z"/>',
};
const icon = (name, size = '') => `<svg class="icon ${size ? 'icon--' + size : ''}" viewBox="0 0 24 24" aria-hidden="true">${ICONS[name]}</svg>`;

// The cast. Gender is the server's value; label is the word people see.
const GENDER_WORD = { female: 'Woman', male: 'Man', 'non-binary': 'Non-binary', femboy: 'Femboy', couple: 'Couple', other: 'Other', unset: '' };
const PEOPLE = {
  silk_and_ash: ['female', 29, 'Here for good conversation, maybe more.', 'flirt, night owls'],
  amara: ['female', 32, 'Night shift brain. Say something interesting.', 'fwb, sexting'],
  leo: ['male', 31, 'Cooks too much pasta for one.', 'flirt, dates'],
  kenji: ['male', 34, 'Bookshop dates over bar dates.', 'dates'],
  zara: ['non-binary', 26, 'Up late, typing fast.', 'night owls'],
  velvet_rope: ['couple', 30, 'Two of us, curious and kind.', 'fwb'],
  noah: ['male', 29, 'Words first.', 'sexting'],
  lantern_eyes: ['female', 24, 'New in town. Show me the good bars.', 'dates, flirt'],
  mateo: ['male', 33, 'Ask me about my worst date.', 'flirt'],
  yuki: ['unset', 27, 'Here for the conversation.', 'night owls'],
  june_bug: ['femboy', 25, 'Soft voice, sharp jokes.', 'flirt'],
  sofia: ['female', 28, 'Pick a song, I will pick a drink.', 'dates'],
  night_owl: ['other', 35, 'Insomnia club president.', 'night owls'],
  maya: ['female', 29, 'Espresso at 9pm, regrets at 3am.', 'flirt'],
  theo: ['male', 36, 'Dad jokes, no kids.', 'dates'],
  ines: ['female', 31, 'Slow replies, good ones.', 'fwb'],
  rafe: ['male', 27, 'Gym, then books.', 'flirt'],
  priya: ['female', 26, 'Tell me a secret.', 'sexting'],
  ollie: ['male', 30, 'Cardiff, visiting.', 'dates'],
  wren: ['female', 34, 'Can not sleep. Entertain me.', 'night owls'],
};
const genderAge = (name) => { const [g, age] = PEOPLE[name]; return [GENDER_WORD[g], age].filter(Boolean).join(', '); };

const mask = (name, size = '40', shape = '') =>
  `<img class="mask mask--${size}${shape ? ' mask--square' : ''}" src="faces/${name}.svg" alt="" width="${size === 'fill' ? 160 : size}" height="${size === 'fill' ? 160 : size}">`;

const ACTIONS = {
  knock: (n) => `<button class="button button--s" type="button">Knock</button>`,
  knocked: () => `<button class="button button--s button--done" type="button" aria-disabled="true">${icon('check', '16')} Knocked</button>`,
  open: () => `<button class="button button--s" type="button">Open chat</button>`,
  women: () => `<button class="button button--s button--off" type="button" aria-disabled="true">Takes knocks from women</button>`,
  men: () => `<button class="button button--s button--off" type="button" aria-disabled="true">Takes knocks from men</button>`,
  members: () => `<button class="button button--s button--off" type="button" aria-disabled="true">Takes knocks from members</button>`,
};
const personCard = (name, action = 'knock') => {
  const [, , about] = PEOPLE[name];
  const off = !['knock', 'knocked', 'open'].includes(action);
  return `<article class="person-card${off ? ' person-card--off' : ''}" aria-label="${name}">
  <button class="person-card__face" type="button" aria-label="See ${name}'s card">${mask(name, 'fill', 'square')}</button>
  <div><p class="person-card__name">${name}</p><p class="person-card__sub">${genderAge(name)}</p></div>
  <p class="person-card__about">${about}</p>
  ${ACTIONS[action](name)}
</article>`;
};

const NAV = [['tonight', 'Tonight', 'tonight.html'], ['lounge', 'Lounge', 'lounge.html'], ['chats', 'Chats', 'chats.html']];
const CHAT_COUNT = 2;
const navLink = ([key, label, href], page) =>
  `<a href="${href}"${key === page ? ' aria-current="page"' : ''}>${label}${key === 'chats' ? ` <span class="count" aria-label="${CHAT_COUNT} need you">${CHAT_COUNT}</span>` : ''}</a>`;
const topBar = (page) => `<header class="top-bar">
  <div class="top-bar__left"><a class="brand" href="tonight.html">Drift<b>.</b></a>${page === 'none' ? '' : `<nav class="top-bar__nav desk-flex desk-only" aria-label="Main">${NAV.map((n) => navLink(n, page)).join('')}</nav>`}</div>
  <div class="top-bar__right"><button class="button button--quiet me-button" type="button">${mask('silk_and_ash', '32')} Me</button></div>
</header>`;
const tabBar = (page) => `<nav class="tab-bar phone-only" aria-label="Main">${NAV.map((n) => navLink(n, page)).join('')}</nav>`;

const REACH = {
  anyone: ['Anyone can knock on you', 'You are on Tonight in London'],
  women: ['Only women can knock on you', 'You are on Tonight in London'],
  men: ['Only men can knock on you', 'You are on Tonight in London'],
  members: ['Only members can knock on you', 'You are on Tonight in London'],
  nobody: ['Nobody can knock on you', 'You are hidden from Tonight'],
};
const reachBar = (value) => `<div class="reach-bar">
  <p class="reach-bar__text"><b>${REACH[value][0]}</b><span>${REACH[value][1]}</span></p>
  <button class="button button--s" type="button">Change</button>
</div>`;

const ROW_KIND = { knock: 'knocked you', unread: '', read: '', waiting: 'waiting for reply', close: 'close', ended: 'left' };
const chatRow = (name, kind, preview, time, count, current) => `<a class="chat-row chat-row--${kind}" href="chat.html"${current === 'current' ? ' aria-current="true"' : ''}>
  ${mask(name, '48')}
  <span class="chat-row__text"><span class="chat-row__top"><span class="chat-row__name">${name}</span>${ROW_KIND[kind] ? `<span class="chat-row__state">${ROW_KIND[kind]}</span>` : ''}<span class="chat-row__time">${time}</span></span>
  <span class="chat-row__preview">${preview}</span></span>
  ${count ? `<span class="count">${count}</span>` : ''}
</a>`;

// A flow lane: "Title|screen>trigger>screen>trigger>screen". Screens are
// thumbnails from ../thumbs (written by shot.mjs); triggers label the arrows.
const lane = (spec) => {
  const [title, path] = spec.split('|');
  const items = path.split('>').map((part, i) => (i % 2 === 0
    ? `<figure class="flow-screen"><img src="thumbs/${part}.png" alt="${part} screen" width="120"><figcaption>${part}</figcaption></figure>`
    : `<p class="flow-arrow"><span>${part}</span></p>`));
  return `<section class="flow-lane"><h2 class="text-heading-m">${title}</h2><div class="flow-row">${items.join('')}</div></section>`;
};

const fill = (html) => html
  .replace(/\{\{lane:([^}]+)\}\}/g, (_, spec) => lane(spec))
  .replace(/\{\{i:(\w+)(?: (\w+))?\}\}/g, (_, n, s) => icon(n, s))
  .replace(/\{\{f:(\w+)\}\}/g, (_, n) => `faces/${n}.svg`)
  .replace(/\{\{m:(\w+) (\w+)(?: (square))?\}\}/g, (_, n, s, q) => mask(n, s, q))
  .replace(/\{\{ga:(\w+)\}\}/g, (_, n) => genderAge(n))
  .replace(/\{\{about:(\w+)\}\}/g, (_, n) => PEOPLE[n][2])
  .replace(/\{\{tags:(\w+)\}\}/g, (_, n) => PEOPLE[n][3])
  .replace(/\{\{pc:(\w+)(?: (\w+))?\}\}/g, (_, n, a) => personCard(n, a))
  .replace(/\{\{top:(\w+)\}\}/g, (_, p) => topBar(p))
  .replace(/\{\{tabs:(\w+)\}\}/g, (_, p) => tabBar(p))
  .replace(/\{\{reach:(\w+)\}\}/g, (_, v) => reachBar(v))
  .replace(/\{\{row:([^}]+)\}\}/g, (_, args) => chatRow(...args.split('|')));

for (const file of readdirSync(here + 'pages')) {
  const src = readFileSync(here + 'pages/' + file, 'utf8');
  const [, title] = src.match(/^<!--\s*(.+?)\s*-->/);
  const style = (src.match(/<style>([\s\S]*?)<\/style>/) || [, ''])[1];
  const body = fill(src.replace(/^<!--.*?-->\n/, '').replace(/<style>[\s\S]*?<\/style>\n?/, ''));
  writeFileSync(out + file, `<!doctype html>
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
${body}
</html>
`);
  console.log('wrote', file);
}
