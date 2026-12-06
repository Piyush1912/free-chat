// Drift: knocks for you. A knock waits at the top of Chats with the red
// count on the tab; when it arrives, one toast says who knocked with See
// (docs/design/tonight/README.md: one place to find knocks, no floating
// cards over the screen).

import { toast } from '../core/dom.js';
import { send } from '../core/socket.js';
import { t } from '../core/words.js';
import { openChat } from './layout.js';

// declineKnock turns down a knock. The server confirms with door_closed,
// which moves the chat; the knocker cannot knock again this visit.
export function declineKnock(peerId) {
  send({ type: 'decline', user_id: peerId });
}

// announceKnock is the toast for a new knock. Its key is the knocker, so a
// second knock from the same person replaces the first toast.
export function announceKnock(peerId, name) {
  toast(t('knockedToast', { name }), false, `knock-${peerId}`, { label: t('see'), run: () => openChat(peerId) });
}
