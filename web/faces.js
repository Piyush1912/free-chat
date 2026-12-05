// Faces page: a UI over the v3 face route (see SPEC.md, "Faces"). Every
// image comes from the server; nothing is drawn here.

import { $, debounce, h, toast } from './core/dom.js';
import { faceKey, faceURL } from './core/face.js';
import { GENDERS as CARD_GENDERS } from './core/words.js';

// The genders of the enter form, and 'unset': the face of someone who
// hides their gender.
const GENDERS = { ...CARD_GENDERS, unset: 'Hidden' };
const STARTERS = ['night_owl', 'maya', 'leo', 'sofia', 'kenji', 'amara', 'noah', 'zara', 'mateo', 'yuki', 'omar', 'lena',
  'velvet_rope', 'midnight_sub', 'brat_tamer', 'quiet_dom', 'silk_and_ash', 'masked_one', 'after_dark', 'lantern_eyes'];
const W1 = ['velvet', 'midnight', 'silent', 'veiled', 'ashen', 'hollow', 'gilded', 'quiet', 'masked', 'crimson', 'lantern', 'sleepless'];
const W2 = ['fox', 'moth', 'raven', 'saint', 'cipher', 'wolf', 'oracle', 'rope', 'silk', 'ember', 'stag', 'hare'];

const params = new URLSearchParams(location.search);
let gender = Object.hasOwn(GENDERS, params.get('gender') ?? '') ? params.get('gender') : 'female';
let wallNames = STARTERS;

// The address bar holds the face on show, so Copy link shares it.
function rememberFace(name) {
  const url = new URL(location.href);
  url.searchParams.set('name', name.trim());
  url.searchParams.set('gender', gender);
  history.replaceState(null, '', url);
}

function showFace(name) {
  const display = name.trim() || 'stranger';
  $('#big-face').src = faceURL(name, gender);
  $('#big-face').alt = `The face for ${display}`;
  $('#big-name').textContent = display;
  $('#big-name').dataset.gender = gender;
  $('#enter-as').href = `/?name=${encodeURIComponent(name.trim())}`;
  $('#save').href = faceURL(name, gender);
  $('#save').setAttribute('download', `${faceKey(name).replace(/[^\p{L}\p{N}_-]+/gu, '_')}.svg`);
  rememberFace(name);
}

function pickName(name) {
  $('#name').value = name;
  showFace(name);
  window.scrollTo({ top: 0, behavior: 'smooth' });
}

function fillWall(names) {
  wallNames = names;
  $('#wall').replaceChildren(...names.map((n) =>
    h('button', { class: 'tile', type: 'button', onclick: () => pickName(n) },
      h('img', { src: faceURL(n, gender), alt: '', loading: 'lazy', width: 100, height: 100 }),
      h('span', {}, n))));
}

const randomNames = (k) => Array.from({ length: k }, () => {
  const r = (a) => a[Math.floor(Math.random() * a.length)];
  return `${r(W1)}_${r(W2)}${Math.random() < 0.4 ? Math.floor(Math.random() * 99) : ''}`;
});

function pickGender(value) {
  gender = value;
  for (const b of $('#gender').children) b.setAttribute('aria-pressed', String(b.dataset.v === value));
  showFace($('#name').value);
  fillWall(wallNames);
}

function fillGenderChips() {
  $('#gender').replaceChildren(...Object.entries(GENDERS).map(([value, label]) =>
    h('button', {
      class: 'chip', type: 'button', 'data-v': value, 'aria-pressed': String(value === gender),
      onclick: () => pickGender(value),
    }, label)));
}

$('#name').addEventListener('input', debounce((e) => showFace(e.target.value), 120));
$('#shuffle').addEventListener('click', () => fillWall(randomNames(20)));
$('#copy').addEventListener('click', async () => {
  try {
    await navigator.clipboard.writeText(location.href);
    toast('Link copied.');
  } catch {
    toast(location.href);
  }
});

if (params.get('name')) $('#name').value = params.get('name');
fillGenderChips();
showFace($('#name').value);
fillWall(STARTERS);
