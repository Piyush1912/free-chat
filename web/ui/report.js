// Drift: the report form. Any message, photo or person can be reported
// from wherever it shows, so the form lives on its own.

import { api } from '../core/api.js';
import { chipGroup, closeButton, dialog, withBusyForm } from './controls.js';
import { h, toast } from '../core/dom.js';
import { REASONS, asSentence, t } from '../core/words.js';
import { countTap } from '../core/events.js';

// openPhotoReport reports the photo itself, so staff review the image
// rather than the message around it. Frames from before images named their
// media id can only report the message.
export function openPhotoReport(image, messageId) {
  if (image.media_id) openReport('media', image.media_id);
  else openReport('message', messageId);
}

export function openReport(targetType, targetId) {
  countTap('report_open');
  let reason = '';
  const err = h('div', { class: 'error-text', role: 'alert' });
  const note = h('textarea', { class: 'input', rows: 2, maxlength: 500 });
  const submit = h('button', { class: 'btn primary', type: 'submit' }, t('submit'));
  const d = dialog(h('form', {
    class: 'dlg',
    // On failure the sheet stays open with the reason and note as they
    // were, so sending again is one tap.
    onsubmit: withBusyForm(err, submit, async () => {
      if (!reason) return 'Pick a reason.';
      try {
        await api('POST', '/reports', { target_type: targetType, target_id: targetId, reason, note: note.value.trim() });
      } catch (ex) {
        // 409: it is already reported, so there is nothing to send again.
        return ex.status === 409 ? asSentence(ex.message) : t('reportFailed', { why: asSentence(ex.message) });
      }
      d.close();
      toast(t('reported'));
      return '';
    }),
  },
    h('h3', {}, t('reportTitle')),
    h('p', { class: 'fine' }, t('reportHelp')),
    chipGroup(t('reportTitle'), REASONS, '', (v) => { reason = v; }),
    h('label', { class: 'field' }, h('span', {}, t('note')), note),
    err,
    h('div', { class: 'actions' },
      closeButton(),
      submit)));
}
