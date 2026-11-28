// Drift: the card kept on this device between visits, so a returning guest
// finds the form filled in and a member finds their email. Storage only;
// the enter screen decides what to do with it.

import { PROFILE_KEY } from '../core/keys.js';
import { readJSON, writeJSON } from '../core/store.js';

// rememberProfile keeps the card for the next visit on this device.
export function rememberProfile(me) {
  writeJSON(PROFILE_KEY, {
    kind: me.kind, name: me.name, gender: me.gender, age: me.age, tags: me.tags || [],
    location: me.location || '', about: me.about || '', email: me.email || '',
  });
}

export function forgetProfile() {
  writeJSON(PROFILE_KEY, null);
}

export const savedProfile = () => readJSON(PROFILE_KEY);

// draftFromProfile prefills the enter form from the last visit on this
// device; a ?name= link still wins, since it names a new visitor.
export function draftFromProfile(profile, linkName) {
  return {
    mode: profile?.kind === 'member' ? 'signin' : 'guest', // guest | join | signin
    name: linkName || profile?.name || '',
    age: profile?.age ? String(profile.age) : '', gender: profile?.gender || '', tags: [...(profile?.tags || [])], terms: false,
    location: profile?.location || '', about: profile?.about || '', email: profile?.email || '', photo: null,
  };
}

// returningAs is the saved card when the form still describes it, so the
// way back in reads "Continue as".
export function returningAs(d) {
  const saved = savedProfile();
  if (!saved) return null;
  const same = d.mode === 'signin'
    ? saved.kind === 'member' && d.email.trim() === saved.email
    : d.mode === 'guest' && saved.kind === 'guest' && d.name.trim() === saved.name;
  return same ? saved : null;
}
