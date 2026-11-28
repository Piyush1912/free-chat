// Drift: your own card. The pill in the top bar that shows it, and the
// sheet that edits it: tags, about, photo, aura and privacy settings.

import { api } from '../core/api.js';
import { blockedList } from './blocks.js';
import { chipGroup, closeButton, dialog, labelledSwitch, pickChip, tagEditor } from './controls.js';
import { $, h, toast } from '../core/dom.js';
import { filePicker } from '../media/media.js';
import { avatar, pictureStyle } from './person.js';
import { rememberProfile } from '../session/profile.js';
import { renderSignedIn } from '../core/redraw.js';
import { photos, state } from '../core/state.js';
import { AURAS, KNOCKS, asSentence, t } from '../core/words.js';

export function mePill() {
  return h('button', { class: 'me-pill', type: 'button', onclick: openEditCard, title: t('editCard') },
    avatar(state.me, 28),
    h('span', { class: 'label' }, state.me.name, state.me.tags?.length ? ` · ${state.me.tags[0]}` : ''));
}

// savedSettings are the settings the server holds for me.
const savedSettings = (me) => ({ aura: me.aura || '', knocks_from: me.knocks_from || 'anyone', hide_gender: !!me.hide_gender });

function openEditCard() {
  const me = state.me;
  const tagBox = tagEditor([...(me.tags || [])]);
  let photoId; // undefined = unchanged, null = clear
  const err = h('div', { class: 'error-text', role: 'alert' });
  const preview = h('div', { class: 'sheet-photo', style: { height: '180px', ...pictureStyle(me) } });
  const about = h('input', { class: 'input', maxlength: 140, value: me.about || '', placeholder: t('aboutPh') });
  const loc = h('input', { class: 'input', maxlength: 40, value: me.location || '', placeholder: t('locationPh') });
  const photoIn = filePicker('edit-photo', (up) => {
    photoId = up.id;
    // Photos need the session token, which a CSS url() cannot send.
    photos.get(up.url).then((src) => { preview.style.backgroundImage = `url("${src}")`; },
      () => { err.textContent = t('photoFailed'); });
  }, (msg) => { err.textContent = msg; });
  const saved = savedSettings(me);
  const showAura = (aura) => { preview.dataset.aura = aura; };
  const auraLabels = Object.fromEntries(Object.entries(AURAS).map(([key, label]) => [key, [h('i', { class: 'swatch', 'data-aura': key || null }), label]]));
  const auraChips = chipGroup(t('aura'), auraLabels, saved.aura, (v) => { showAura(v); saveSetting('aura', v); });
  const knockChips = chipGroup(t('knocksFrom'), KNOCKS, saved.knocks_from, (v) => saveSetting('knocks_from', v));
  const genderBox = h('input', { type: 'checkbox', role: 'switch', class: 'switch', checked: saved.hide_gender, onchange: (e) => saveSetting('hide_gender', e.target.checked) });
  // showSetting puts a control back to a value, when a save of it failed.
  const showSetting = {
    aura: (v) => { pickChip(auraChips, v); showAura(v); },
    knocks_from: (v) => pickChip(knockChips, v),
    hide_gender: (v) => { genderBox.checked = v; },
  };
  // Settings save as they change, like any toggle: a glow that previews but
  // is lost when the sheet closes without Save reads as a broken setting.
  // A failed save puts the control back to what the server has, so the
  // sheet never shows a choice that was not saved.
  const saveSetting = async (key, value) => {
    err.textContent = '';
    try {
      state.me = await api('PATCH', '/me', { [key]: value });
      toast(t('saved'), false, 'setting');
      $('.me-pill')?.replaceWith(mePill());
    } catch (ex) {
      showSetting[key](savedSettings(state.me)[key]);
      err.textContent = t('settingFailed', { why: asSentence(ex.message) });
    }
  };
  const d = dialog(h('form', {
    class: 'dlg',
    onsubmit: async (e) => {
      e.preventDefault();
      const body = { tags: tagBox.value(), about: about.value.trim(), location: loc.value.trim() };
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
    h('h3', {}, t('editCard')),
    preview,
    me.kind === 'member'
      ? h('div', { class: 'actions', style: { justifyContent: 'flex-start' } },
        h('label', { class: 'btn sm', for: 'edit-photo' }, t('changePhoto')), photoIn,
        h('button', { class: 'btn sm ghost', type: 'button', onclick: () => { photoId = null; Object.assign(preview.style, pictureStyle({ name: me.name, gender: me.gender })); } }, t('removePhoto')))
      : h('p', { class: 'fine' }, 'Guests wear the face drawn from their name. Create an account to add your own photo.'),
    h('div', { class: 'field' }, h('span', {}, t('aura')), auraChips, h('small', { class: 'fine' }, t('auraHelp'))),
    h('div', { class: 'field' }, h('span', {}, t('knocksFrom')), knockChips),
    labelledSwitch(t('hideGender'), t('hideGenderHelp'), genderBox),
    blockedList(),
    h('div', { class: 'field' }, h('span', {}, t('tags')), tagBox.el),
    h('label', { class: 'field' }, h('span', {}, t('location')), loc),
    h('label', { class: 'field' }, h('span', {}, t('about')), about),
    err,
    h('div', { class: 'actions' },
      closeButton(),
      h('button', { class: 'btn primary', type: 'submit' }, t('save')))));
}
