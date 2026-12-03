// Drift: what a message carries, drawn in chat: a voice note (voice.js)
// or an image (shots.js).

import { shot } from './shots.js';
import { voiceClip } from './voice.js';

// attachment draws a message's file with the options shot takes; a voice
// note uses only id, mine and onReport, as there is nothing to veil.
export const attachment = (file, opts) => (file.voice ? voiceClip(file, opts) : shot(file, opts));
