// Drift: "@name" in the room. Names may hold single spaces, so a mention
// is matched against the names actually present, longest first. This
// module finds mentions, highlights them and suggests names while typing.

import { h } from '../core/dom.js';
import { avatar, whoName } from './person.js';
import { state } from '../core/state.js';
import { genderAge } from '../core/words.js';

const MENTION_SUGGESTIONS = 6;

const isWordChar = (ch) => !!ch && /[\p{L}\p{N}_]/u.test(ch);

function mentionsMe(text) {
  const me = (state.me?.name || '').toLowerCase();
  if (!me || !text) return false;
  const lower = text.toLowerCase();
  for (let i = lower.indexOf('@' + me); i !== -1; i = lower.indexOf('@' + me, i + 1)) {
    if (!isWordChar(lower[i + 1 + me.length])) return true;
  }
  return false;
}

// isAtMe: someone else wrote this room line and it @mentions me.
export const isAtMe = (ev) => ev.sender_id !== state.me?.id && mentionsMe(ev.content);

// mentionables is who can be @mentioned (everyone here, and you), longest
// name first and lowercased once. Rebuilding and sorting it for every line
// with an "@" cost a sort of the whole room per line, so it is kept until
// someone arrives, leaves or changes name.
let mentionables = null;
function mentionNames() {
  mentionables ??= [state.me, ...state.online.values()].filter((p) => p?.name)
    .map((card) => ({ card, name: card.name, lower: card.name.toLowerCase() }))
    .sort((a, b) => b.name.length - a.name.length);
  return mentionables;
}

export const forgetMentionNames = () => { mentionables = null; };

// richText splits text into plain runs and highlighted mentions of people
// who are here (or you). The result is still text nodes only.
export function richText(text) {
  if (!text.includes('@')) return [text];
  const names = mentionNames();
  // Lowercasing can change a string's length (rare scripts); then compare
  // slice by slice so indexes still line up with the original text.
  const lower = text.toLowerCase();
  const sameLength = lower.length === text.length;
  const at = (i, n) => (sameLength ? lower.startsWith(n.lower, i) : text.substr(i, n.name.length).toLowerCase() === n.lower);
  const out = [];
  let from = 0;
  for (let i = text.indexOf('@'); i !== -1; i = text.indexOf('@', i + 1)) {
    if (i < from || isWordChar(text[i - 1])) continue;
    const name = names.find((n) => at(i + 1, n) && !isWordChar(text[i + 1 + n.name.length]))?.name;
    if (!name) continue;
    if (i > from) out.push(text.slice(from, i));
    const self = name.toLowerCase() === state.me?.name.toLowerCase();
    out.push(h('span', { class: `mention${self ? ' me' : ''}` }, text.substr(i, name.length + 1)));
    from = i + 1 + name.length;
  }
  if (from < text.length) out.push(text.slice(from));
  return out;
}

// mentionBox suggests people while typing "@" in input; picking one
// writes "@name ". Returns the popup to place beside the input.
export function mentionBox(input) {
  const pop = h('div', { class: 'mention-pop', role: 'listbox', hidden: true });
  let matches = [];
  let pick = 0;
  const query = () => /(?:^|\s)@([^\s@]{0,32})$/.exec(input.value.slice(0, input.selectionStart ?? input.value.length));
  const close = () => { pop.hidden = true; matches = []; };
  const choose = (card) => {
    const caret = input.selectionStart ?? input.value.length;
    const before = input.value.slice(0, caret).replace(/@[^\s@]*$/, `@${card.name} `);
    input.value = before + input.value.slice(caret);
    input.setSelectionRange(before.length, before.length);
    input.focus();
    close();
  };
  const draw = () => {
    pop.replaceChildren(...matches.map((card, i) => h('button', {
      type: 'button', class: 'mention-opt', role: 'option', 'aria-selected': String(i === pick),
      onmousedown: (e) => { e.preventDefault(); choose(card); },
    }, avatar(card, 28), whoName(card), h('small', {}, genderAge(card)))));
    pop.hidden = !matches.length;
  };
  input.addEventListener('input', () => {
    const m = query();
    if (!m) { close(); return; }
    const q = m[1].toLowerCase();
    const people = [...state.online.values()];
    matches = [...people.filter((c) => c.name.toLowerCase().startsWith(q)),
      ...people.filter((c) => !c.name.toLowerCase().startsWith(q) && c.name.toLowerCase().includes(q))].slice(0, MENTION_SUGGESTIONS);
    pick = 0;
    draw();
  });
  input.addEventListener('keydown', (e) => {
    if (pop.hidden) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      pick = (pick + (e.key === 'ArrowDown' ? 1 : matches.length - 1)) % matches.length;
      draw();
    } else if (e.key === 'Enter' || e.key === 'Tab') {
      e.preventDefault();
      choose(matches[pick]);
    } else if (e.key === 'Escape') {
      close();
    }
  });
  input.addEventListener('blur', () => setTimeout(close, 100));
  return pop;
}
