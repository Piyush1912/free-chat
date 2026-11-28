// Drift: the enter screen, the way in as a guest, a new member or a
// returning one. It keeps what was typed while switching between the
// three, solves the sign-up proof of work while the form is filled in,
// and starts the room once signed in.

import { IMAGE_TYPES, api, uploadPhoto } from '../core/api.js';
import { chipGroup, errorState, tabButton, tagEditor, withBusyButton } from '../ui/controls.js';
import { $, h, icon, toast } from '../core/dom.js';
import { pictureStyle } from '../ui/person.js';
import { createProofs } from './pow.js';
import { returningAs } from './profile.js';
import { startRoom } from './screens.js';
import { setSession } from './session.js';
import { enterDraft, screen, state } from '../core/state.js';
import { brand } from '../ui/topbar.js';
import { GENDERS, t } from '../core/words.js';

// proofs solves the sign-up proof of work ahead of time (see pow.js).
const proofs = createProofs();

const MODES = [['guest', 'Guest'], ['join', 'Create account'], ['signin', 'Sign in']];
const SUBMIT_LABELS = { guest: t('enter'), join: 'Create account', signin: t('signIn') };
const HEADINGS = { guest: t('makeCard'), join: 'Make your account', signin: 'Welcome back' };

// renderEnter shows the way in, with message above the button. resume,
// when given, is a way back into a saved login that could not be checked
// (the network failed at boot): the message and Try again head the form,
// since that, not a new card, is what the person came back for.
export function renderEnter(message, resume = null) {
  if (!screen.send('enter')) return;
  const d = enterDraft;
  const err = h('div', { class: 'error-text', role: 'alert' }, resume ? '' : message || '');
  const bind = (key, attrs) => h('input', { class: 'input', value: d[key], ...attrs, oninput: (e) => { d[key] = e.target.value; attrs.oninput?.(e); } });

  // The face (or, when joining with one, the photo) previews live.
  const preview = h('span', { class: 'avatar', style: { width: '56px', height: '56px' } });
  const showPreview = () => Object.assign(preview.style, d.photo
    ? { backgroundImage: `url("${URL.createObjectURL(d.photo)}")` }
    : pictureStyle({ name: d.name, gender: d.gender }));
  showPreview();

  const returning = returningAs(d);
  const submit = h('button', { class: 'btn primary', type: 'submit', style: { height: '52px', fontSize: '16px' } },
    returning ? t('continueAs', { name: returning.name }) : SUBMIT_LABELS[d.mode]);

  const tagBox = tagEditor(d.tags);
  const profileFields = () => [
    h('div', { class: 'photo-pick' },
      d.mode === 'join'
        ? h('label', { for: 'photo-in', style: { cursor: 'pointer' } }, preview)
        : preview,
      h('div', {},
        d.mode === 'join'
          ? [h('label', { for: 'photo-in', style: { cursor: 'pointer', fontWeight: 600 } }, t('photo')), h('br'), h('small', {}, t('photoHint'))]
          : [h('b', {}, 'Your face'), h('br'), h('small', {}, 'Drawn from your name, masked in your colour. Change the name, change the face.')]),
      d.mode === 'join' && h('input', {
        type: 'file', accept: IMAGE_TYPES, class: 'sr', id: 'photo-in',
        onchange: (e) => { d.photo = e.target.files[0] || null; showPreview(); },
      })),
    h('div', { class: 'row' },
      h('label', { class: 'field' }, h('span', {}, t('name')), bind('name', { name: 'name', maxlength: 32, required: true, placeholder: t('namePh'), autocomplete: 'off', oninput: () => { if (!d.photo) showPreview(); } })),
      h('label', { class: 'field' }, h('span', {}, t('age')), bind('age', { name: 'age', type: 'number', min: 18, max: 99, required: true, inputmode: 'numeric', placeholder: '18+' }))),
    h('div', { class: 'field' }, h('span', {}, t('gender')), chipGroup(t('gender'), GENDERS, d.gender, (v) => { d.gender = v; if (!d.photo) showPreview(); })),
    h('div', { class: 'field' }, h('span', {}, t('tags')), tagBox.el),
    h('label', { class: 'field' }, h('span', {}, t('location')), bind('location', { name: 'location', maxlength: 40, placeholder: t('locationPh') })),
    h('label', { class: 'field' }, h('span', {}, t('about')), bind('about', { name: 'about', maxlength: 140, placeholder: t('aboutPh') })),
  ];
  const credentialFields = (newAccount) => [
    h('label', { class: 'field' }, h('span', {}, t('email')), bind('email', { name: 'email', type: 'email', autocomplete: newAccount ? 'email' : 'username', required: true })),
    h('label', { class: 'field' }, h('span', {}, t('password')),
      h('input', { class: 'input', name: 'password', type: 'password', required: true, minlength: newAccount ? 8 : null, autocomplete: newAccount ? 'new-password' : 'current-password' })),
  ];
  const profileBody = () => ({
    name: d.name.trim(), gender: d.gender, age: Number(d.age), tags: tagBox.value(),
    about: d.about.trim(), location: d.location.trim(),
  });
  // The terms box, a field only bots see, and the proof of work, which
  // starts solving now so it is ready by the time the button is pressed.
  if (d.mode !== 'signin') proofs.warm();
  const termsBox = h('label', { class: 'terms-check' },
    h('input', { type: 'checkbox', name: 'terms', checked: d.terms, onchange: (e) => { d.terms = e.target.checked; } }),
    h('span', {}, 'I am 18 or older and agree to the ',
      h('a', { href: '/terms', target: '_blank', rel: 'noopener' }, 'Terms of use'), ' and ',
      h('a', { href: '/privacy', target: '_blank', rel: 'noopener' }, 'Privacy policy'), '.'));
  const honeypot = h('input', { class: 'hp', name: 'website', tabindex: '-1', autocomplete: 'off', 'aria-hidden': 'true' });
  const entryBody = async () => ({ accept_terms: d.terms, website: honeypot.value, proof: (await proofs.take()) || {} });

  const form = h('form', {
    class: 'make-card', novalidate: true,
    onsubmit: async (e) => {
      e.preventDefault();
      err.textContent = '';
      const password = form.querySelector('input[name=password]')?.value || '';
      if (d.mode !== 'signin' && !d.gender) { err.textContent = 'Pick who you are.'; return; }
      if (!d.terms) { err.textContent = 'Tick the box to agree to the terms and continue.'; return; }
      submit.disabled = true;
      try {
        await enterAs(d, password, profileBody, entryBody);
        d.photo = null;
        startRoom();
      } catch (ex) {
        err.textContent = ex.message;
        submit.disabled = false;
      }
    },
  },
    resume && errorState(message, withBusyButton(resume)),
    h('div', { class: 'enter-tabs', role: 'tablist' }, MODES.map(([mode, label]) =>
      tabButton(label, d.mode === mode, () => { d.mode = mode; renderEnter(); }))),
    h('h2', {}, returning ? t('welcomeBack', { name: returning.name }) : HEADINGS[d.mode]),
    d.mode === 'guest' && h('p', { class: 'fine' }, 'One visit, no email. Your card disappears when you leave.'),
    d.mode === 'join' && h('p', { class: 'fine' }, 'Keep your name, add your own photo. People see your face until you both choose to get closer.'),
    d.mode !== 'signin' && profileFields(),
    d.mode !== 'guest' && credentialFields(d.mode === 'join'),
    honeypot,
    termsBox,
    err,
    submit,
    h('p', { class: 'fine' }, d.mode === 'signin' ? 'Staff accounts are created by the admin.' : t('fine')),
  );

  $('#app').replaceChildren(enterPage(form));
  // After a failed boot, Try again is the likely next step, so it gets focus
  // and is scrolled into view on a phone.
  form.querySelector(resume ? '.error-state button' : 'input')?.focus();
}

// enterAs signs in the way the form's mode says: a guest card, a new
// account (then its first photo), or an existing account.
async function enterAs(d, password, profileBody, entryBody) {
  if (d.mode === 'guest') {
    const res = await api('POST', '/auth/guest', { ...profileBody(), ...await entryBody() });
    setSession(res.token, res.user);
    return;
  }
  if (d.mode === 'join') await api('POST', '/auth/register', { ...profileBody(), ...await entryBody(), email: d.email.trim(), password });
  const res = await api('POST', '/auth/login', { email: d.email.trim(), password, accept_terms: true });
  setSession(res.token, res.user);
  if (d.mode === 'join' && d.photo) await addFirstPhoto(d.photo);
}

// addFirstPhoto uploads the photo chosen while joining. The account exists
// by then, so a failed upload is a note, not a failed sign-up.
async function addFirstPhoto(photo) {
  try {
    const up = await uploadPhoto(photo);
    state.me = await api('PATCH', '/me', { photo_id: up.id });
  } catch (upErr) {
    toast(upErr.message, true);
  }
}

// enterPage is the landing page around the form: the pitch, and the
// links search engines and new visitors read.
function enterPage(form) {
  const point = (text) => h('li', {}, icon('check', 18), text);
  return h('div', { class: 'enter' },
    h('header', { class: 'topbar' },
      brand(),
      h('div', { class: 'right' }, h('a', { class: 'btn sm', href: '/faces' }, 'Find your face'))),
    h('main', { class: 'enter-main' },
      h('section', { class: 'hero' },
        h('h1', {}, t('heroA'), ' ', t('heroB'), h('br'), h('em', {}, t('heroC'))),
        h('p', {}, t('heroP')),
        h('ul', {}, point(t('point1')), point(t('point2')), point(t('point3')))),
      form),
    h('footer', { class: 'seo-foot' },
      h('h2', {}, t('seoTitle')),
      h('p', {}, t('seoP')),
      h('nav', { class: 'seo-links', 'aria-label': 'More about Drift' },
        [['/chat-with-strangers', 'Chat with strangers'], ['/anonymous-chat', 'Anonymous chat'], ['/talk-to-strangers', 'Talk to strangers'],
          ['/random-chat', 'Random chat'], ['/terms', 'Terms of use'], ['/privacy', 'Privacy policy']]
          .map(([href, label]) => h('a', { href }, label)))));
}
