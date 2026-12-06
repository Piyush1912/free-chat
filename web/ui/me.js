// Drift: Me, everything about you in one list (docs/design/tonight/README.md):
// My card, Who can knock, Sounds, Blocked people, Save my card or Account,
// and Leave Drift. Each row opens one panel; there is never a menu inside
// a menu.

import { api } from '../core/api.js';
import { blockedList } from './blocks.js';
import { closeButton, createFormMachine, dialog, labelledSwitch, sheet, switchRow, tagEditor } from './controls.js';
import { h, toast } from '../core/dom.js';
import { filePicker } from '../media/media.js';
import { avatar, pictureStyle } from './person.js';
import { reachChoices } from './reach.js';
import { rememberProfile } from '../session/profile.js';
import { renderSignedIn } from '../core/redraw.js';
import { endSession, setSession } from '../session/session.js';
import { setSoundSettings, soundSettings } from './sounds.js';
import { isStaff, photos, state } from '../core/state.js';
import { asSentence, genderAge, t } from '../core/words.js';
import { countTap } from '../core/events.js';

export function meButton() {
  return h('button', { class: 'me-pill', type: 'button', onclick: openMe, 'aria-label': `${t('me')}: ${state.me.name}` },
    avatar(state.me, 28), h('span', { class: 'label' }, state.me.name));
}

// openMe is the Me list. A row closes the list and opens its panel.
function openMe() {
  countTap('me_open');
  const me = state.me;
  const row = (label, open, cls = '') => h('button', { class: `sheet-item ${cls}`, type: 'button', onclick: () => { d.close(); open(); } }, label);
  const d = sheet(h('div', { class: 'sheet-list' },
    h('div', { class: 'sheet-head' }, avatar(me, 40), h('span', {}, h('b', {}, me.name), h('small', {}, genderAge(me)))),
    row(t('myCard'), openEditCard),
    row(t('whoCanKnock'), openReach),
    row(t('sounds'), openSounds),
    row(t('blockedPeople'), openBlocked),
    me.kind === 'member' ? row(t('account'), openAccount) : row(t('saveCard'), openSaveCard),
    isStaff() ? row(t('desk'), () => { location.hash = '#desk'; }) : null,
    isStaff() ? row(t('twoStep'), openTwoStep) : null,
    row(t('leaveDrift'), openLeaveDrift, 'danger'),
    row(t('close'), () => {}, 'muted')));
}

// panel is a sheet with a title, its content and Close.
function panel(title, ...content) {
  return sheet(h('div', { class: 'dlg' }, h('h3', {}, title), ...content, h('div', { class: 'actions' }, closeButton('btn primary'))));
}

function openReach() {
  panel(t('whoCanKnock'), reachChoices(() => renderSignedIn()));
}

function openBlocked() {
  panel(t('blockedPeople'), blockedList());
}

// openSounds has two switches: sound and vibrate. The finer ones (room
// chatter, knocks) keep their saved values.
function openSounds() {
  const s = soundSettings();
  panel(t('sounds'),
    switchRow(t('soundsOn'), null, s.on, (on) => setSoundSettings({ on })),
    'vibrate' in navigator ? switchRow(t('vibrate'), null, s.vibrate, (vibrate) => setSoundSettings({ vibrate })) : null);
}

// openLeaveDrift asks once: leaving ends every chat and, for a guest, the
// card itself.
function openLeaveDrift() {
  const d = sheet(h('div', { class: 'dlg' },
    h('h3', {}, t('leaveDrift')),
    h('p', { class: 'fine' }, t('leaveDriftHelp')),
    h('div', { class: 'actions' },
      closeButton('btn ghost', t('cancel')),
      h('button', { class: 'btn danger', type: 'button', onclick: () => { d.close(); endSession(t('leftRoom'), { forget: true }); } }, t('leaveDrift')))));
}

// savedSettings are the switches the server holds for me.
const savedSettings = (me) => ({ hide_gender: !!me.hide_gender, hide_city: !!me.hide_city });

// saveSwitch saves one switch the moment it changes, like any toggle; a
// failed save puts it back to what the server has and says why.
function saveSwitch(key, box, err) {
  return async () => {
    err.textContent = '';
    try {
      state.me = await api('PATCH', '/me', { [key]: box.checked });
      toast(t('saved'), false, 'setting');
    } catch (ex) {
      box.checked = savedSettings(state.me)[key];
      err.textContent = t('settingFailed', { why: asSentence(ex.message) });
    }
  };
}

function settingSwitch(key, label, help, err) {
  const box = h('input', { type: 'checkbox', role: 'switch', class: 'switch', checked: savedSettings(state.me)[key] });
  box.addEventListener('change', saveSwitch(key, box, err));
  return labelledSwitch(label, help, box);
}

// openEditCard is My card: photo (members), one line about you, what you
// are into, and the two privacy switches.
function openEditCard() {
  const me = state.me;
  const tagBox = tagEditor([...(me.tags || [])]);
  let photoId; // undefined = unchanged, null = clear
  const err = h('div', { class: 'error-text', role: 'alert' });
  const preview = h('div', { class: 'sheet-photo', style: { height: '180px', ...pictureStyle(me) } });
  const about = h('input', { class: 'input', maxlength: 140, value: me.about || '', placeholder: t('aboutPh') });
  const photoIn = filePicker('edit-photo', (up) => {
    photoId = up.id;
    // Photos need the session token, which a CSS url() cannot send.
    photos.get(up.url).then((src) => { preview.style.backgroundImage = `url("${src}")`; },
      () => { err.textContent = t('photoFailed'); });
  }, (msg) => { err.textContent = msg; });
  const d = dialog(h('form', {
    class: 'dlg',
    onsubmit: async (e) => {
      e.preventDefault();
      const body = { tags: tagBox.value(), about: about.value.trim() };
      if (photoId !== undefined) body.photo_id = photoId;
      try {
        state.me = await api('PATCH', '/me', body);
        rememberProfile(state.me);
        d.close();
        toast(t('saved'));
        renderSignedIn();
      } catch (ex) { err.textContent = ex.message; }
    },
  },
    h('h3', {}, t('myCard')),
    preview,
    me.kind === 'member'
      ? h('div', { class: 'actions', style: { justifyContent: 'flex-start' } },
        h('label', { class: 'btn sm', for: 'edit-photo' }, t('changePhoto')), photoIn,
        h('button', { class: 'btn sm ghost', type: 'button', onclick: () => { photoId = null; Object.assign(preview.style, pictureStyle({ name: me.name, gender: me.gender })); } }, t('removePhoto')))
      : h('p', { class: 'fine' }, t('guestFace')),
    h('label', { class: 'field' }, h('span', {}, t('about')), about),
    h('div', { class: 'field' }, h('span', {}, t('tags')), tagBox.el),
    settingSwitch('hide_gender', t('hideGender'), t('hideGenderHelp'), err),
    settingSwitch('hide_city', t('hideCity'), t('hideCityHelp'), err),
    err,
    h('div', { class: 'actions' },
      closeButton(),
      h('button', { class: 'btn primary', type: 'submit' }, t('save')))));
}

// credentialForm is a small form in a sheet: its fields, an error line,
// Cancel and one white button. onSubmit throws to show its message.
function credentialForm(title, help, fields, submitLabel, onSubmit, danger = false) {
  const err = h('div', { class: 'error-text', role: 'alert' });
  const submit = h('button', { class: `btn ${danger ? 'danger' : 'primary'}`, type: 'submit' }, submitLabel);
  // novalidate: the server's words ("a valid email is required") say more
  // than the browser's bubble, and read the same in every browser.
  const form = h('form', {
    class: 'dlg', novalidate: true,
    onsubmit: async (e) => {
      e.preventDefault();
      if (!machine.send('send')) return;
      err.textContent = '';
      try {
        await onSubmit();
        machine.send('done');
        d.close();
      } catch (ex) {
        err.textContent = asSentence(ex.message);
        machine.send('refused');
      }
    },
    oninput: () => { if (machine.is('refused')) machine.send('edit'); },
  }, h('h3', {}, title), help ? h('p', { class: 'fine' }, help) : null, ...fields, err,
  h('div', { class: 'actions' }, closeButton('btn ghost', t('cancel')), submit));
  const { machine } = createFormMachine(title, form);
  const d = sheet(form);
  setTimeout(() => fields[0]?.querySelector('input')?.focus());
}

const field = (label, attrs) => h('label', { class: 'field' }, h('span', {}, label), h('input', { class: 'input', required: true, ...attrs }));
const valueOf = (el) => el.querySelector('input').value;

// openSaveCard turns this guest card into an account, keeping the name,
// the card and every open chat.
function openSaveCard() {
  const email = field(t('email'), { type: 'email', autocomplete: 'email' });
  const password = field(t('password'), { type: 'password', minlength: 8, autocomplete: 'new-password' });
  credentialForm(t('saveCard'), t('saveCardHelp'), [email, password], t('saveCardBtn'), async () => {
    // The login stays the same; only the card becomes a member's.
    const me = await api('POST', '/auth/upgrade', { email: valueOf(email).trim(), password: valueOf(password) });
    setSession(state.token, me);
    toast(t('cardSaved'));
    renderSignedIn();
  });
}

// openAccount holds the two account actions: a new password, and the
// danger zone below it.
function openAccount() {
  const d = sheet(h('div', { class: 'sheet-list' },
    h('div', { class: 'sheet-head' }, h('b', {}, t('account'))),
    h('button', { class: 'sheet-item', type: 'button', onclick: () => { d.close(); openPassword(); } }, t('changePassword')),
    h('button', { class: 'sheet-item danger', type: 'button', onclick: () => { d.close(); openDelete(); } }, t('deleteAccount')),
    h('button', { class: 'sheet-item muted', type: 'button', onclick: () => d.close() }, t('close'))));
}

function openPassword() {
  const old = field(t('oldPassword'), { type: 'password', autocomplete: 'current-password' });
  const next = field(t('newPassword'), { type: 'password', minlength: 8, autocomplete: 'new-password' });
  credentialForm(t('changePassword'), null, [old, next], t('changePassword'), async () => {
    // A new password signs out every session, this one too: keep the
    // fresh login, and the socket reconnects with it (chats wait 45 s).
    const res = await api('POST', '/me/password', { old_password: valueOf(old), new_password: valueOf(next) });
    setSession(res.token, res.user);
    toast(t('passwordChanged'));
  });
}

// openTwoStep sets up the authenticator code staff sign in with
// (internal/twostep). Turning it on signs out every session, so the next
// sign-in proves the code works.
async function openTwoStep() {
  let setup;
  try {
    const { on } = await api('GET', '/staff/two-step');
    if (on) { panel(t('twoStep'), h('p', { class: 'fine' }, t('twoStepOn'))); return; }
    setup = await api('POST', '/staff/two-step/start');
  } catch (ex) {
    toast(asSentence(ex.message), true);
    return;
  }
  const code = field(t('twoStepCode'), { name: 'code', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: 7 });
  const steps = h('div', { class: 'two-step' },
    h('p', { class: 'fine' }, t('twoStepHelp')),
    h('a', { class: 'btn ghost', href: setup.link }, t('twoStepOpenApp')),
    h('p', { class: 'fine' }, t('twoStepTypeKey')),
    h('code', { class: 'two-step-key' }, setup.secret.replace(/(.{4})/g, '$1 ').trim()));
  credentialForm(t('twoStep'), null, [code, steps], t('twoStepTurnOn'), async () => {
    await api('POST', '/staff/two-step/on', { code: valueOf(code).trim() });
    endSession(t('twoStepDone'));
  });
}

// openDelete asks for the name typed out: deleting cannot be undone, so
// it takes more than a tap (the GitHub pattern).
function openDelete() {
  const name = field(t('name'), { autocomplete: 'off' });
  credentialForm(t('deleteAccount'), t('deleteHelp', { name: state.me.name }), [name], t('deleteBtn'), async () => {
    await api('DELETE', '/me', { name: valueOf(name).trim() });
    endSession(t('deleted'), { forget: true });
  }, true);
}
