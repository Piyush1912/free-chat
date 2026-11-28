// Drift: moderator actions. The same kick, mute, ban and remove buttons sit
// on a person's card, in the room feed and on the desk, so the requests,
// their durations, their confirms and their messages are defined once here.

import { api } from '../core/api.js';
import { confirmDialog } from '../ui/controls.js';
import { toast } from '../core/dom.js';
import { asSentence, t } from '../core/words.js';

const MUTE_MINUTES = 30;
const BAN_MINUTES = 1440;

const post = (path, body) => api('POST', path, body || {});

// moderate sends one action and says how it went in a toast. It returns
// whether the action landed, so the desk can redraw only on success.
async function moderate(send, doneText) {
  try {
    await send();
    toast(doneText);
    return true;
  } catch (ex) {
    toast(asSentence(ex.message), true);
    return false;
  }
}

// Each action takes the person ({ id, name }) so its message can name them.
export const kickUser = (person) => moderate(() => post(`/admin/users/${person.id}/kick`), t('kicked', person));
export const muteUser = (person) => moderate(() => post(`/admin/users/${person.id}/mute`, { minutes: MUTE_MINUTES }), t('muted', person));
export const unmuteUser = (person) => moderate(() => post(`/admin/users/${person.id}/unmute`), t('unmuted', person));
export const unbanUser = (person) => moderate(() => post(`/admin/users/${person.id}/unban`), t('unbanned', person));

// banUser bans for a day; with ip their internet connection is banned
// too. A ban cannot be undone from where it is made, so it asks first and
// returns false when the moderator backs out.
export async function banUser(person, { ip, reason }) {
  const confirmed = await confirmDialog({
    title: t('banTitle', person),
    help: t(ip ? 'banIPHelp' : 'banHelp'),
    confirmLabel: t(ip ? 'banIPConfirm' : 'banConfirm', person),
  });
  if (!confirmed) return false;
  return moderate(() => post(`/admin/users/${person.id}/ban`, { minutes: BAN_MINUTES, ip, reason }), t('banned', person));
}

export const removeMessage = (id) => moderate(() => post(`/admin/messages/${id}/remove`), t('messageRemoved'));
export const removeMedia = (id) => moderate(() => post(`/admin/media/${id}/remove`), t('photoRemoved'));

// dismissReports closes every report on one thing with one message.
export const dismissReports = (ids) => moderate(
  () => Promise.all(ids.map((id) => post(`/admin/reports/${id}/dismiss`))),
  ids.length === 1 ? t('reportDismissed') : t('reportsDismissed', { n: ids.length }));
