// Faces page: a UI over the v3 face route (see SPEC.md, "Faces"). Every
// image comes from the server; nothing is drawn here.

// The same choices as the enter form in app.js. app.js is not a module, so
// they cannot be imported. 'unset' is the face of someone who hides their
// gender.
const GENDERS = {
  female: 'Woman', male: 'Man', 'non-binary': 'Non-binary', femboy: 'Femboy', couple: 'Couple', other: 'Other',
  unset: 'Hidden',
};
const STARTERS = ['night_owl', 'maya', 'leo', 'sofia', 'kenji', 'amara', 'noah', 'zara', 'mateo', 'yuki', 'omar', 'lena',
  'velvet_rope', 'midnight_sub', 'brat_tamer', 'quiet_dom', 'silk_and_ash', 'masked_one', 'after_dark', 'lantern_eyes'];
const W1 = ['velvet', 'midnight', 'silent', 'veiled', 'ashen', 'hollow', 'gilded', 'quiet', 'masked', 'crimson', 'lantern', 'sleepless'];
const W2 = ['fox', 'moth', 'raven', 'saint', 'cipher', 'wolf', 'oracle', 'rope', 'silk', 'ember', 'stag', 'hare'];

const $ = (id) => document.getElementById(id);
function el(tag, attrs = {}, ...kids) {
  const n = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k.startsWith('on')) n.addEventListener(k.slice(2), v);
    else n.setAttribute(k, v);
  }
  n.append(...kids.flat().filter((k) => k != null));
  return n;
}

// The server normalizes the name too; doing it here keeps one browser
// cache entry per face, as faceURL in app.js does.
const key = (name) => name.normalize('NFKC').trim().replace(/\s+/g, ' ').toLowerCase() || 'stranger';
const faceURL = (name, gender) => `/avatar/v3/${gender}/${encodeURIComponent(key(name))}`;

const params = new URLSearchParams(location.search);
let gender = Object.hasOwn(GENDERS, params.get('gender') ?? '') ? params.get('gender') : 'female';
let wallNames = STARTERS;

function toast(text) {
  const t = el('div', { class: 'toast', role: 'status' }, text);
  $('toasts').append(t);
  setTimeout(() => t.remove(), 2600);
}

// The address bar holds the face on show, so Copy link shares it.
function rememberFace(name) {
  const url = new URL(location.href);
  url.searchParams.set('name', name.trim());
  url.searchParams.set('gender', gender);
  history.replaceState(null, '', url);
}

function showFace(name) {
  const display = name.trim() || 'stranger';
  $('big-face').src = faceURL(name, gender);
  $('big-face').alt = `The face for ${display}`;
  $('big-name').textContent = display;
  $('big-name').dataset.gender = gender;
  $('enter-as').href = `/?name=${encodeURIComponent(name.trim())}`;
  $('save').href = faceURL(name, gender);
  $('save').setAttribute('download', `${key(name).replace(/[^\p{L}\p{N}_-]+/gu, '_')}.svg`);
  rememberFace(name);
}

function pickName(name) {
  $('name').value = name;
  showFace(name);
  window.scrollTo({ top: 0, behavior: 'smooth' });
}

function fillWall(names) {
  wallNames = names;
  $('wall').replaceChildren(...names.map((n) =>
    el('button', { class: 'tile', type: 'button', onclick: () => pickName(n) },
      el('img', { src: faceURL(n, gender), alt: '', loading: 'lazy', width: 100, height: 100 }),
      el('span', {}, n))));
}

const randomNames = (k) => Array.from({ length: k }, () => {
  const r = (a) => a[Math.floor(Math.random() * a.length)];
  return `${r(W1)}_${r(W2)}${Math.random() < 0.4 ? Math.floor(Math.random() * 99) : ''}`;
});

function pickGender(value) {
  gender = value;
  for (const b of $('gender').children) b.setAttribute('aria-pressed', String(b.dataset.v === value));
  showFace($('name').value);
  fillWall(wallNames);
}

function fillGenderChips() {
  $('gender').replaceChildren(...Object.entries(GENDERS).map(([value, label]) =>
    el('button', {
      class: 'chip', type: 'button', 'data-v': value, 'aria-pressed': String(value === gender),
      onclick: () => pickGender(value),
    }, label)));
}

let typing;
$('name').addEventListener('input', (e) => {
  clearTimeout(typing);
  typing = setTimeout(() => showFace(e.target.value), 120);
});
$('shuffle').addEventListener('click', () => fillWall(randomNames(20)));
$('copy').addEventListener('click', async () => {
  try {
    await navigator.clipboard.writeText(location.href);
    toast('Link copied.');
  } catch {
    toast(location.href);
  }
});

if (params.get('name')) $('name').value = params.get('name');
fillGenderChips();
showFace($('name').value);
fillWall(STARTERS);
