// Drift: how a person is drawn anywhere in the app: their face or photo,
// their name, their flag. Gender colour and photos follow the privacy
// rules here, so no pane can show more than the viewer may see.

import { h, icon } from '../core/dom.js';
import { redrawChatsSoon, refreshPerson } from '../core/redraw.js';
import { FEATURES } from '../core/features.js';
import { photos, state } from '../core/state.js';
import { GENDERS, STAFF_ROLES } from '../core/words.js';

// faceURL is the masked face drawn from a name; everyone has one. The mask
// takes the gender's colour, so it is built from the gender this viewer
// knows right now: a card's avatar_url goes stale once an open chat
// reveals a hidden gender. The server normalizes the name too, so this
// only keeps the browser cache tidy.
function faceURL(person) {
  const key = (person.name || '').normalize('NFKC').trim().replace(/\s+/g, ' ').toLowerCase();
  const gender = Object.hasOwn(GENDERS, person.gender ?? '') ? person.gender : 'unset';
  return `/avatar/v3/${gender}/${encodeURIComponent(key || 'stranger')}`;
}

// The halo is a gender's colour round the face: blue for men, pink for
// women. It follows the gender this viewer may see, so a hidden gender,
// or one without a colour of its own, shows none.
const HALOS = Object.freeze({ male: 'blue', female: 'pink' });
export const haloOf = (person) => (Object.hasOwn(HALOS, person?.gender ?? '') ? HALOS[person.gender] : null);

// messageHalo is the halo a message shows: the sender's, while the flag is on.
export const messageHalo = (person) => (FEATURES.messageHalos && haloOf(person)) || null;

// pictureStyle shows the best image the viewer may see: a member's photo
// once a door has opened (or their own), otherwise the masked face.
// Photos have no public URL, so the first draw shows the face while the
// photo loads with the session token, then the person is drawn again.
export function pictureStyle(person) {
  const photo = person.photo_url && photos.peek(person.photo_url);
  if (person.photo_url && !photo) showPhotoWhenLoaded(person);
  return { backgroundImage: `url("${photo || faceURL(person)}")` };
}

// showPhotoWhenLoaded redraws a person once their photo has been fetched,
// since pictureStyle could only offer the face on the first draw.
function showPhotoWhenLoaded(person) {
  photos.get(person.photo_url).then(() => {
    if (person.id != null) refreshPerson(person.id);
    redrawChatsSoon();
  }, () => { /* expired ticket or removed photo: the face stays */ });
}

export function avatar(person, size = 32) {
  const style = pictureStyle(person);
  return h('span', {
    class: 'avatar',
    'aria-hidden': 'true',
    'data-halo': haloOf(person),
    // The halo is part of the key: a moved node must not keep an old glow.
    'data-picture': `${size} ${haloOf(person) || ''} ${style.backgroundImage}`,
    style: { width: `${size}px`, height: `${size}px`, ...style },
  });
}

// keepPictures moves already-painted pictures from the old tree into its
// rebuilt replacement. Panes are redrawn on every message; a fresh element
// decodes its photo again and flashes blank, a moved one keeps its paint.
// Nodes carrying the same data-picture render identically, so any match
// can stand in. Mutates newRoot in place: it is about to be swapped in.
export function keepPictures(oldRoot, newRoot) {
  const painted = Map.groupBy(oldRoot.querySelectorAll('[data-picture]'), (el) => el.dataset.picture);
  for (const fresh of newRoot.querySelectorAll('[data-picture]')) {
    const old = painted.get(fresh.dataset.picture)?.shift();
    if (old) fresh.replaceWith(old);
  }
}

// Flags are SVG images keyed by ISO country code, never emoji.
export function flag(cc) {
  if (!/^[A-Z]{2}$/.test(cc || '')) return null;
  return h('img', {
    class: 'flag', alt: cc, title: cc, loading: 'lazy', width: 18, height: 13,
    src: `/flags/${cc.toLowerCase()}.svg`, // bundled from flag-icons (MIT), see web/flags/LICENSE
  });
}

// shownGender colours a name only for someone you have an open chat with,
// so nobody can scan the room and pick out who is a woman.
function shownGender(person) {
  return state.convos.get(person.id)?.phase === 'open' ? person.gender : null;
}

// staffRole is a moderator's or admin's role, and null for everyone else.
export const staffRole = (person) => (Object.hasOwn(STAFF_ROLES, person.role ?? '') ? person.role : null);

// staffBadge marks staff with a shield and the role's name, so being staff
// never rests on the name colour alone (colour-blind people, screen
// readers). The desk uses the same badge; a card's photo shows it as a
// pill (cls), where the name row has no room for it.
export function staffBadge(role, cls = 'tag staff') {
  return h('span', { class: cls }, icon('shield', 12), STAFF_ROLES[role]);
}

// whoName is a person's name. Staff names take the staff colour and badge
// everywhere, so people can tell who speaks for Drift; anyone else's is
// coloured by gender only where shownGender allows it. A caller that shows
// the badge elsewhere passes badge: false.
export function whoName(person, tag = 'span', props = {}, { badge = true } = {}) {
  const role = staffRole(person);
  return h(tag, { class: 'who-name', 'data-gender': role ? null : shownGender(person), 'data-role': role, ...props },
    person.name, badge && role && staffBadge(role));
}
