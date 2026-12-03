// Drift: every localStorage key the client writes, in one place. Renaming
// one loses what people kept on their device, and forgetDevice must find
// every per-account key to wipe it, so they live side by side.

// The login and the card outlive the tab, so closing it and coming back is
// one tap.
export const TOKEN_KEY = 'drift.token';
export const PROFILE_KEY = 'drift.profile';
// DEVICE_KEY holds this browser's random id (web/core/device.js); it is
// not tied to an account and stays when someone leaves.
export const DEVICE_KEY = 'drift.device';

// Past chats, notes, promises and letters are kept per account, on this
// device only.
export const chatsKey = (userId) => `drift.chats.${userId}`;
export const notesKey = (userId) => `drift.notes.${userId}`;
export const promisesKey = (userId) => `drift.tomorrow.${userId}`;
export const lettersKey = (userId) => `drift.letters.${userId}`;
// spentKey holds the view-once messages this account has opened, so a
// reload shows them as opened without asking the server again.
export const spentKey = (userId) => `drift.spent.${userId}`;
// blockedKey holds the people this account blocked, so they can be unblocked.
export const blockedKey = (userId) => `drift.blocked.${userId}`;

// ACCOUNT_KEYS is every per-account key; pressing Leave wipes them all.
export const ACCOUNT_KEYS = [chatsKey, notesKey, promisesKey, lettersKey, spentKey, blockedKey];

// SEND_PREFS_KEY remembers the blur and view-once switches on this device.
export const SEND_PREFS_KEY = 'drift.sendPrefs';
// PLAIN_KEY remembers that the closeness glow is switched off.
export const PLAIN_KEY = 'drift.plain';
// RECENTS_KEY holds the images this browser sent, for one-tap resending.
export const RECENTS_KEY = 'drift.recents';
// ROOM_KEY remembers which room this device was last in.
export const ROOM_KEY = 'drift.room';
