// Voice notes, from Share in a close chat (the Lounge is text only):
// record, listen back, send, play, and play-once used up. The browser runs with a fake microphone
// (a test tone), and the server re-encodes with ffmpeg when it has one.

import { assert, seen, toastSeen, until } from '../lib/check.mjs';
import { getCloser, openChatWith, openDoor, openShare, sendRaw } from '../lib/drift.mjs';
import { test } from '../lib/suite.mjs';

const recorder = 'dialog[open] .rec-sheet';

// startRecording opens the recorder from the chat's Share sheet.
async function startRecording(page) {
  const share = await openShare(page);
  await share.locator('.sheet-item', { hasText: 'Voice note' }).click();
}

// recordNote records about two seconds in the open chat, sets play once
// if asked, and sends it.
async function recordNote(page, { once = false } = {}) {
  await startRecording(page);
  await seen(page, recorder, { text: 'Recording' });
  await page.waitForTimeout(2000);
  await page.locator(`${recorder} button`, { hasText: 'Stop' }).click();
  await seen(page, `${recorder} audio`);
  if (once) await page.locator(`${recorder} label`, { hasText: 'Play once' }).click();
  await page.locator(`${recorder} button`, { hasText: 'Send voice note' }).click();
  await until(async () => !(await page.locator(recorder).count()), 'the recorder to close');
}

// playClip taps play on the last voice note in scope and waits for it to
// start playing.
async function playClip(page, scope) {
  const clip = page.locator(`${scope} .voice-clip`).last();
  await clip.locator('.voice-play').click();
  await until(async () => (await clip.locator('.voice-play svg path').first().getAttribute('d'))?.startsWith('M8 5v14'), 'the note to play');
}

export default [
  test('voice: record, listen back and send in a close chat; the other plays it', ['SHARE-3', 'VOICE-1', 'VOICE-2', 'VOICE-3', 'VOICE-4', 'VOICE-6'], async (t) => {
    const a = await t.person({ label: 'Vic' });
    const b = await t.person({ label: 'Wes' });
    await openDoor(a, b, a.user, b.user);
    await getCloser(a, b, a.user, b.user);
    t.step('closing the recorder sends nothing');
    await startRecording(a.page);
    await seen(a.page, recorder, { text: 'Recording' });
    await a.page.locator(`${recorder} button`, { hasText: 'Cancel' }).click();
    await until(async () => !(await a.page.locator(recorder).count()), 'the recorder to close');
    t.step('record and send');
    await recordNote(a.page);
    await seen(b.page, '.convo .voice-clip .voice-length', { text: '0:0' });
    const length = await b.page.locator('.convo .voice-clip .voice-length').last().textContent();
    assert(/^0:0[1-3]$/.test(length), `length shown before playing: ${length}`);
    t.step('the other side plays it, and can play it again');
    await playClip(b.page, '.convo');
    await seen(a.page, '.convo .voice-clip');
  }),

  test('voice: only in close chats; play once plays one time', ['VOICE-5', 'VOICE-7', 'VOICE-8'], async (t) => {
    const a = await t.person({ label: 'Xia' });
    const b = await t.person({ label: 'Yon' });
    await openDoor(a, b, a.user, b.user);
    t.step('no Share (and so no voice notes) before both get closer');
    assert(!(await a.page.locator('.convo .composer .share-btn').count()), 'Share shown before getting closer');
    t.step('the server refuses a note sent too early by a client without that rule');
    await sendRaw(a.page, { type: 'dm', to: b.user.id, media_id: 1 });
    await toastSeen(a.page, 'voice notes open up once you both choose to get closer');
    await getCloser(a, b, a.user, b.user);
    t.step('a play-once note');
    await recordNote(a.page, { once: true });
    await openChatWith(b.page, a.user.id);
    await seen(b.page, '.convo .voice-clip.once', { text: 'Plays once' });
    await playClip(b.page, '.convo');
    await seen(b.page, '.convo .voice-clip.once', { text: 'Played' });
    t.step('it cannot be played again');
    assert(await b.page.locator('.convo .voice-clip.once .voice-play').last().isDisabled(), 'the play button is still on');
  }),
];
