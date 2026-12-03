// Drift: the client's shared mutable state, and the machines that say how
// the screen and the connection may move (docs/chat-states.md draws them).
// State that more than one module changes lives here and nowhere else;
// every other module keeps its own state private behind functions.

import { createMachine } from './machine.js';
import { PLAIN_KEY, TOKEN_KEY } from './keys.js';
import { createPhotoCache, fetchImage } from '../media/private-image.js';
import { draftFromProfile, savedProfile } from '../session/profile.js';
import { readStore } from './store.js';

export const MAIN_ROOM = 1;
export const FEED_KEEP = 120;

export const state = {
  token: readStore(TOKEN_KEY),
  me: null,
  online: new Map(), // id -> Card
  rooms: [],         // { id, name }: the open rooms, as the server lists them
  roomId: MAIN_ROOM, // the room this device is in
  feed: [],          // room chat events, oldest first
  convos: new Map(), // peer id -> { peer, msgs, phase, unread, ladder, knockSeen }
  archive: new Map(), // peer id -> { peer, msgs, ts }: ended chats kept on this device
  active: null,      // peer id of the open chat
  view: 'room',      // mobile: room | people | chats
  side: 'people',    // desktop right pane: people | chats
  ws: null,
  retry: 0,
  pace: null,        // { lines, seconds }: the server's burst limit, from hello
  mentions: 0,       // mentions of me not yet seen in the room
  unseenFeed: 0,     // room lines that arrived while scrolled up
  gifSearchOff: false, // the server has no GIF library configured
  unveiled: new Set(), // room image ids someone tapped to see
  spent: new Set(),  // view-once message ids I opened (or that the server says are gone)
  openedByThem: new Set(), // my view-once message ids someone opened
  lastText: null,    // the last text frame sent, to resend after RECONSIDER
  metBefore: new Map(), // peer id -> { ts, count }: chats from earlier visits
  promises: [],      // { id, name, ts }: people to pick it up with tomorrow
  greeted: new Set(), // promised people already announced this visit
  letters: [],       // { id, from, name, content, sent_at, read }
  notes: {},         // peer id -> my note about them, kept on this device
  blocked: [],       // { id, name }: people I blocked, kept on this device so I can unblock them
  plain: readStore(PLAIN_KEY) === '1', // the closeness glow is switched off
};

// enterDraft keeps what was typed while switching between the three ways
// in. It outlives a session, so Leave on a shared computer resets it.
export const enterDraft = draftFromProfile(savedProfile(), new URLSearchParams(window.location.search).get('name'));

// photos holds profile photos as object URLs for CSS backgrounds.
export const photos = createPhotoCache((src) => fetchImage(src, state.token));

// SCREEN is which page is showing; each event names the page to go to.
// The desk is reachable straight from boot through a #desk link.
const SCREEN = {
  boot: { enter: 'enter', room: 'room', desk: 'desk' },
  enter: { enter: 'enter', room: 'room', desk: 'desk' },
  room: { room: 'room', enter: 'enter', elsewhere: 'elsewhere', desk: 'desk' },
  desk: { desk: 'desk', room: 'room', enter: 'enter', elsewhere: 'elsewhere' },
  elsewhere: { room: 'room', enter: 'enter', desk: 'desk' },
};
export const screen = createMachine('screen', SCREEN, 'boot');

// CONN is the socket's life. Only retrying and offline may reconnect on
// their own, so a backoff timer that fires after leaving finds the machine
// closed. A first drop is a blip and stays quiet; a reconnect that fails
// too means the server or the network is down, so the page says offline.
const CONN = {
  idle: { connect: 'connecting', end: 'closed' },
  connecting: { hello: 'live', drop: 'retrying', end: 'closed' },
  live: { drop: 'retrying', end: 'closed' },
  retrying: { connect: 'reconnecting', end: 'closed' },
  reconnecting: { hello: 'live', drop: 'offline', end: 'closed' },
  offline: { connect: 'reconnecting', end: 'closed' },
  closed: { connect: 'connecting', end: 'closed' },
};
export const conn = createMachine('connection', CONN, 'idle');

// CHAT is the life of a private chat, drawn in docs/chat-states.md:
// none (not knocked yet), outgoing (I knocked), incoming (they knocked),
// open, declined (they passed on my knock), gone (they left), and past (a
// chat kept on this device from an earlier visit). A past chat starts in
// past and never moves: Knock again starts a new live chat in none.
export const CHAT = {
  none: { knockSent: 'outgoing', knockIn: 'incoming', left: 'gone' },
  outgoing: { opened: 'open', message: 'open', declined: 'declined', left: 'gone' },
  incoming: { opened: 'open', message: 'open', decline: 'none', left: 'gone' },
  open: { opened: 'open', message: 'open', left: 'gone' },
  declined: { knockIn: 'incoming', left: 'gone' },
  gone: { returned: 'none', left: 'gone' },
  past: {},
};

// LADDER is the reveal ladder inside an open chat. It only climbs: face,
// then one side asks (asked by me, or invited by them), then close.
export const LADDER = {
  face: { face: 'face', asked: 'asked', invited: 'invited', close: 'close' },
  asked: { asked: 'asked', close: 'close' },
  invited: { invited: 'invited', close: 'close' },
  close: { close: 'close' },
};

export const isStaff = () => state.me && (state.me.role === 'moderator' || state.me.role === 'admin');
export const isAdmin = () => state.me?.role === 'admin';

// onlineByArrival is everyone here besides me, longest here first.
export const onlineByArrival = () => [...state.online.values()].sort((a, b) => (a.online_since || 0) - (b.online_since || 0));
