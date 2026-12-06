// Drift: the enter screen. One card with three tabs: Guest (name, age and
// "I am"; a free name is already filled in), Sign in, and Create account.
// A new card ticks a box to say they are 18+ and agree to the Terms of
// Service (docs/design/login/README.md). The sign-up proof of work solves
// while the card is filled in.

import { api } from '../core/api.js';
import { chipGroup, createFormMachine, errorState, tagEditor, withBusyButton } from '../ui/controls.js';
import { isFormLocked } from '../core/forms.js';
import { $, h, icon } from '../core/dom.js';
import { pictureStyle } from '../ui/person.js';
import { createProofs } from './pow.js';
import { cardProblems, fieldForServerError, serverMessage } from './entrycheck.js';
import { returningAs, savedProfile } from './profile.js';
import { startRoom } from './screens.js';
import { setSession } from './session.js';
import { enterDraft, screen } from '../core/state.js';
import { brand } from '../ui/topbar.js';
import { GENDERS, HERO_POINTS, t } from '../core/words.js';
import { countTap } from '../core/events.js';

// proofs solves the sign-up proof of work ahead of time (see pow.js).
const proofs = createProofs();

// SUGGESTED_NAMES fill an empty name box: short, unisex, easy to say. A
// two-digit number after an underscore (names have no spaces) makes a
// taken one unlikely; the server says if it is.
const SUGGESTED_NAMES = ['Nova', 'Juno', 'Wren', 'Remy', 'Sasha', 'Indie', 'Rio', 'Kit', 'Marlo', 'Sol', 'Lark', 'Onyx', 'Quinn', 'Sky', 'Ash', 'Echo', 'Moss', 'Pax'];

// suggestedName picks one name; random is passed in so tests can pin it.
export function suggestedName(random) {
  const name = SUGGESTED_NAMES[Math.floor(random() * SUGGESTED_NAMES.length)];
  return `${name}_${10 + Math.floor(random() * 90)}`;
}

// MODES are the three ways in, in tab order.
const MODES = { guest: 'tabGuest', signin: 'tabSignIn', join: 'tabJoin' };

// renderEnter shows the way in, with message above the button. resume,
// when given, is a way back into a saved login that could not be checked
// (the network failed at boot): the message and Try again head the form,
// since that, not a new card, is what the person came back for.
export function renderEnter(message, resume = null) {
  if (!screen.send('enter')) return;
  const d = enterDraft;
  if (!d.name) d.name = suggestedName(Math.random);
  // A member kept on this device signs in, with the email filled in.
  const saved = savedProfile();
  if (saved?.kind === 'member') { d.mode = 'signin'; d.email ||= saved.email || ''; }
  proofs.warm();
  const form = h('form', { class: 'make-card', novalidate: true });
  const card = createFormMachine('enter card', form);
  // Switching tabs redraws the card only; what was typed stays in the draft.
  const draw = (note) => {
    form.dataset.mode = d.mode;
    form.replaceChildren(...cardFields(d, form, card.machine, note, resume, draw).filter(Boolean));
    card.show();
  };
  draw(message);
  $('#app').replaceChildren(enterPage(form));
  focusFirst(form, d, resume);
}

// focusFirst puts the cursor where the person starts typing.
function focusFirst(form, d, resume) {
  const first = resume ? '.error-state button'
    : d.mode === 'signin' ? (d.email ? 'input[name=password]' : 'input[name=email]') : 'input[name=age]';
  form.querySelector(first)?.focus();
}

// cardFields is the content of the card for the chosen tab.
function cardFields(d, form, machine, message, resume, draw) {
  // A note the card opens with ("You left the room.") is calm; a refusal
  // after pressing the button is red.
  const err = h('div', { class: `error-text${message && !resume ? ' note' : ''}`, role: 'alert' }, resume ? '' : message || '');
  const bind = (key, attrs) => h('input', { class: 'input', value: d[key], ...attrs, oninput: (e) => { d[key] = e.target.value; attrs.oninput?.(e); } });
  const signin = d.mode === 'signin';
  const returning = returningAs(d);
  const label = signin ? (returning ? t('welcomeBack', { name: returning.name }) : t('signIn'))
    : d.mode === 'join' ? t('createAccount') : returning ? t('continueAs', { name: returning.name }) : t('enter');
  const submit = h('button', { class: 'btn primary wide', type: 'submit' }, label);
  // The editor adds to d.tags in place, so tags survive a tab switch.
  // Only the guest card has it; a new member adds tags in My card.
  const tags = d.mode === 'guest' ? tagEditor(d.tags) : null;
  const honeypot = h('input', { class: 'hp', name: 'website', tabindex: '-1', autocomplete: 'off', 'aria-hidden': 'true' });

  form.onsubmit = async (e) => {
    e.preventDefault();
    err.textContent = '';
    err.classList.remove('note');
    tags?.value();
    if (showProblems(form, cardProblems(d, currentPassword()))) { machine.send('invalid'); return; }
    if (!machine.send('send')) return;
    countTap(`enter_send_${d.mode}`);
    try {
      const res = await ENTER[d.mode](d, honeypot.value);
      countTap(`enter_done_${d.mode}`);
      d.needsCode = false;
      machine.send('done');
      setSession(res.token, res.user);
      startRoom();
    } catch (ex) {
      machine.send('refused');
      if (ex.code === 'code_needed' && !d.needsCode) {
        // Staff with two-step on: the password was right, now the code.
        // The box goes in place: a redraw would empty the password.
        d.needsCode = true;
        err.before(code());
        form.querySelector('input[name=code]').focus();
        return;
      }
      const field = fieldForServerError(ex.message);
      const text = serverMessage(ex.message);
      if (!field || !showProblems(form, { [field]: text })) err.replaceChildren(icon('alert', 16), h('span', {}, text));
    }
  };
  // Typing in a field, or picking, clears that field's message and puts
  // the card back to editing.
  const fixing = (field) => {
    clearProblem(form, field);
    if (machine.is('invalid', 'refused')) machine.send('edit');
  };
  form.oninput = (e) => fixing(e.target.closest('[data-field]')?.dataset.field);

  const tabs = h('div', { class: 'enter-tabs', role: 'tablist', 'aria-label': t('enterWays') },
    ...Object.entries(MODES).map(([mode, word]) => h('button', {
      type: 'button', role: 'tab', 'aria-selected': String(d.mode === mode), 'data-mode': mode,
      onclick: () => {
        if (d.mode === mode || isFormLocked(machine.state)) return;
        countTap(`enter_tab_${mode}`);
        if (!machine.is('editing')) machine.send('edit');
        d.mode = mode;
        draw();
        focusFirst(form, d, null);
      },
    }, t(word))));

  const email = () => h('label', { class: 'field', 'data-field': 'email' }, h('span', {}, t('email')), bind('email', { name: 'email', type: 'email', autocomplete: signin ? 'username' : 'email', required: true, placeholder: t('emailPh') }));
  const password = () => h('label', { class: 'field', 'data-field': 'password' }, h('span', {}, t('password')), h('input', { class: 'input', name: 'password', type: 'password', minlength: 8, autocomplete: signin ? 'current-password' : 'new-password', required: true }));
  const links = () => [
    h('a', { href: '/terms', target: '_blank', rel: 'noopener' }, t('terms')), t('andWord'),
    h('a', { href: '/privacy', target: '_blank', rel: 'noopener' }, t('privacy')), '.'];

  // Only staff who turned two-step on are asked, after a right password.
  const code = () => h('label', { class: 'field', 'data-field': 'code' }, h('span', {}, t('twoStepCode')),
    h('input', { class: 'input', name: 'code', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: 7, required: true, placeholder: '123 456' }));

  if (signin) {
    return [tabs, resume && errorState(message, withBusyButton(resume)), email(), password(), d.needsCode && code(), err, submit,
      h('p', { class: 'fine agree' }, t('signInAgree'), ...links()),
      h('p', { class: 'fine' }, t('forStaff'))];
  }

  // The mask changes with the name and with "I am".
  const preview = h('span', { class: 'avatar', 'aria-hidden': 'true', style: { width: '56px', height: '56px' } });
  const showPreview = () => Object.assign(preview.style, pictureStyle({ name: d.name, gender: d.gender }));
  showPreview();
  const agree = h('div', { class: 'field', 'data-field': 'agree' }, h('label', { class: 'agree-box' },
    h('input', { type: 'checkbox', name: 'agree', checked: d.agreed, onchange: (e) => { d.agreed = e.target.checked; } }),
    h('span', { class: 'fine agree' }, t('agreeBox'), ...links())));
  return [tabs,
    resume && errorState(message, withBusyButton(resume)),
    h('p', { class: 'fine mode-help' }, d.mode === 'join' ? t('joinHelp') : t('guestHelp')),
    h('div', { class: 'card-face' }, preview,
      h('label', { class: 'field', 'data-field': 'name' }, h('span', {}, t('name')), bind('name', { name: 'name', maxlength: 32, required: true, autocomplete: 'off', autocapitalize: 'off', spellcheck: 'false', oninput: showPreview })),
      h('label', { class: 'field age', 'data-field': 'age' }, h('span', {}, t('age')), bind('age', { name: 'age', type: 'number', min: 18, max: 99, required: true, inputmode: 'numeric', placeholder: '18+' }))),
    h('div', { class: 'field', 'data-field': 'gender' }, h('span', {}, t('gender')), chipGroup(t('gender'), GENDERS, d.gender, (v) => { d.gender = v; showPreview(); fixing('gender'); })),
    // A new account fits one screen without the tags; they are in My card.
    d.mode === 'join' ? h('div', { class: 'pair' }, email(), password()) : h('div', { class: 'field' }, h('span', {}, t('tagsOptional')), tags.el),
    honeypot, agree, err, submit];
}

// showProblems puts each message under its field and moves the cursor to
// the first one. It reports whether there was anything to show.
function showProblems(form, problems) {
  form.querySelectorAll('.field-error').forEach((el) => el.remove());
  form.querySelectorAll('[aria-invalid]').forEach((el) => el.removeAttribute('aria-invalid'));
  let first = null;
  for (const [field, message] of Object.entries(problems)) {
    const host = form.querySelector(`[data-field="${field}"]`);
    if (!host) continue;
    const control = host.querySelector('input, button');
    control.setAttribute('aria-invalid', 'true');
    control.setAttribute('aria-describedby', `error-${field}`);
    // Name and age share a row; their messages go on the line below it.
    (host.closest('.card-face') ?? host).append(h('small', { class: 'field-error', id: `error-${field}`, 'data-error': field }, icon('alert', 14), message));
    first ??= control;
  }
  first?.focus();
  return first !== null;
}

// clearProblem removes one field's message once it is being fixed.
function clearProblem(form, field) {
  if (!field) return;
  form.querySelector(`[data-error="${field}"]`)?.remove();
  form.querySelector(`[data-field="${field}"] [aria-invalid]`)?.removeAttribute('aria-invalid');
}

// profileBody is the card the server is asked to make.
const profileBody = (d, honeypot) => ({ name: d.name.trim(), gender: d.gender, age: Number(d.age), tags: d.tags, accept_terms: true, website: honeypot });

// login asks for a session with an email and password.
const login = (d, password) => api('POST', '/auth/login', { email: d.email.trim(), password, accept_terms: true, code: currentCode() });

// ENTER sends each tab's form. A new account answers without a session,
// so it signs in straight after.
const ENTER = {
  guest: async (d, honeypot) => api('POST', '/auth/guest', { ...profileBody(d, honeypot), proof: (await proofs.take()) || {} }),
  signin: (d) => login(d, currentPassword()),
  join: async (d, honeypot) => {
    const password = currentPassword();
    await api('POST', '/auth/register', { ...profileBody(d, honeypot), email: d.email.trim(), password, proof: (await proofs.take()) || {} });
    return login(d, password);
  },
};

// currentPassword reads the password box on screen. It is never kept in
// the draft, which outlives the session.
const currentPassword = () => $('form.make-card input[name=password]')?.value ?? '';

// currentCode is the two-step code on screen; staff only.
const currentCode = () => $('form.make-card input[name=code]')?.value.trim() ?? '';

// enterPage is the landing page around the card: one headline, one line,
// and the links search engines and new visitors read.
function enterPage(form) {
  return h('div', { class: 'enter' },
    h('header', { class: 'topbar' }, brand()),
    h('main', { class: 'enter-main' },
      h('section', { class: 'hero' },
        h('h1', {}, t('heroTonight')),
        h('p', {}, t('heroTonightP')),
        h('ul', { class: 'hero-points' }, HERO_POINTS.map((point) => h('li', {}, point)))),
      form),
    h('footer', { class: 'seo-foot' },
      h('h2', {}, t('seoTitle')),
      h('p', {}, t('seoP')),
      h('nav', { class: 'seo-links', 'aria-label': 'More about Drift' },
        [['/chat-with-strangers', 'Chat with strangers'], ['/anonymous-chat', 'Anonymous chat'], ['/talk-to-strangers', 'Talk to strangers'],
          ['/random-chat', 'Random chat'], ['/faces', 'Find your face'], ['/terms', 'Terms of Service'], ['/privacy', 'Privacy Policy']]
          .map(([href, label]) => h('a', { href }, label)))));
}
