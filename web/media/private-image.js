// Drift: private images. No image has a public URL (SPEC section 2): each
// is fetched with the session token, drawn on a canvas and dropped, so there
// is no link to copy, no "Save image as" and nothing left in the cache.
//
// What this cannot do: stop a screenshot or a second camera. Nothing on the
// web can. Every copy the server sends carries the viewer's name for that
// reason, and the UI never claims screenshots are blocked.

import { nextState } from '../core/machine.js';

// ONCE is the view-once bubble (docs/chat-states.md). "spent" is final: a
// photo that reached the screen, or that the server says was opened, never
// opens again on this device.
const ONCE = {
  sealed: { open: 'opening' },
  opening: { shown: 'open', gone: 'spent', failed: 'sealed' },
  open: { close: 'spent', expose: 'spent', timeout: 'spent' },
  spent: {},
};

export const onceNext = (state, event) => nextState(ONCE, state, event);

// ONCE_SECONDS is how long a view-once photo stays up.
export const ONCE_SECONDS = 10;

// ImageError carries the HTTP status, so callers can tell "already opened"
// (410) from a network failure.
class ImageError extends Error {
  constructor(message, status) {
    super(message);
    this.status = status;
  }
}

// fetchImage loads an image the server lets this session open. The answer
// is never stored by the browser: the server forbids it, and cache: no-store
// keeps the fetch itself from writing to the HTTP cache.
export async function fetchImage(url, token) {
  const res = await fetch(url, { headers: { Authorization: `Bearer ${token}` }, cache: 'no-store', credentials: 'omit' });
  if (!res.ok) {
    let msg = `Could not open the photo (${res.status})`;
    try { msg = (await res.json()).error || msg; } catch { /* not JSON */ }
    throw new ImageError(msg, res.status);
  }
  return res.blob();
}

// sizeCanvas gives canvas a backing store of width x height, shrunk so
// its longest side is at most maxSide (0: no limit), so a thumbnail is not
// drawn at full resolution.
function sizeCanvas(canvas, width, height, maxSide) {
  const scale = maxSide ? Math.min(1, maxSide / Math.max(width, height)) : 1;
  canvas.width = Math.max(1, Math.round(width * scale));
  canvas.height = Math.max(1, Math.round(height * scale));
}

// paintStill draws the first frame of blob onto canvas.
async function paintStill(canvas, blob, maxSide) {
  const bitmap = await createImageBitmap(blob);
  sizeCanvas(canvas, bitmap.width, bitmap.height, maxSide);
  canvas.getContext('2d').drawImage(bitmap, 0, 0, canvas.width, canvas.height);
  bitmap.close();
}

// canAnimate is whether this browser can decode an animated image frame
// by frame (WebCodecs ImageDecoder). Older Safari cannot: it shows the
// first frame, and the caller says it is a GIF.
export const canAnimate = () => typeof globalThis.ImageDecoder === 'function';

// paintBlob draws blob onto canvas. A GIF (the server sends animated
// images as image/gif, every other image as JPEG) is played frame by frame
// on the same canvas, because an <img> would need a URL anyone could save.
// It returns the animation's controls, or null for a still image or a
// browser that can only show the first frame. A paused animation shows its
// first frame until play() is called.
export async function paintBlob(canvas, blob, maxSide = 0, paused = false) {
  if (blob.type === 'image/gif' && canAnimate()) {
    try {
      return await playFrames(canvas, blob, maxSide, paused);
    } catch {
      // A GIF the decoder refuses still shows its first frame below.
    }
  }
  await paintStill(canvas, blob, maxSide);
  return null;
}

// Browsers show GIF frames that ask for under 20 ms as 100 ms; so do we,
// or old GIFs saved with a 0 delay would spin.
const FASTEST_FRAME_MS = 20;
const DEFAULT_FRAME_MS = 100;

const frameMs = (durationMicros) => {
  const ms = (durationMicros ?? 0) / 1000;
  return ms < FASTEST_FRAME_MS ? DEFAULT_FRAME_MS : ms;
};

export const prefersStill = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

// animations maps each playing canvas to its animation, so wipe and the
// shared watchers below can reach it.
const animations = new Map();

// onScreen pauses animations scrolled out of view, and ends those whose
// canvas left the page (chat panes are redrawn, not patched). One observer
// serves every animation.
const onScreen = new IntersectionObserver((entries) => {
  for (const e of entries) {
    const anim = animations.get(e.target);
    if (!anim) continue;
    if (!e.target.isConnected) anim.stop();
    else anim.setVisible(e.isIntersecting);
  }
});

document.addEventListener('visibilitychange', () => {
  for (const anim of animations.values()) anim.update();
});

// playFrames decodes blob with ImageDecoder and draws its frames on canvas
// at their own pace. Only one decoded frame is held at a time: decoding
// again on each loop costs a little CPU but keeps ten GIFs on screen from
// holding hundreds of frames in memory. It runs only while the canvas is
// on screen, the tab is visible, and the person has not asked for less
// motion (then it shows the first frame until play() is called).
async function playFrames(canvas, blob, maxSide, paused) {
  const decoder = new ImageDecoder({ data: await blob.arrayBuffer(), type: blob.type });
  // The track list fills in only after it is read; completed means every
  // frame's data has arrived, so frameCount is final.
  await decoder.tracks.ready;
  await decoder.completed;
  const track = decoder.tracks.selectedTrack;
  const frames = track.frameCount;
  const first = await decoder.decode({ frameIndex: 0 });
  sizeCanvas(canvas, first.image.displayWidth, first.image.displayHeight, maxSide);
  const ctx = canvas.getContext('2d');
  ctx.drawImage(first.image, 0, 0, canvas.width, canvas.height);
  const firstMs = frameMs(first.image.duration);
  first.image.close();
  if (frames < 2) {
    decoder.close();
    return null;
  }

  const loopsLeft = Number.isFinite(track.repetitionCount) ? track.repetitionCount + 1 : Infinity;
  let loops = 0;
  let index = 1; // the frame to draw next
  let wanted = !paused && !prefersStill();
  let visible = false;
  let stopped = false;
  let timer = 0;
  let busy = false; // a frame is being decoded

  const running = () => !stopped && wanted && visible && document.visibilityState === 'visible';

  // drawNext decodes and draws one frame, then waits that frame's time.
  async function drawNext() {
    timer = 0;
    if (!running() || busy) return;
    if (!canvas.isConnected) { anim.stop(); return; }
    busy = true;
    const started = performance.now();
    let ms = DEFAULT_FRAME_MS;
    try {
      const { image } = await decoder.decode({ frameIndex: index });
      if (!stopped) ctx.drawImage(image, 0, 0, canvas.width, canvas.height);
      ms = frameMs(image.duration);
      image.close();
    } catch {
      anim.stop();
      return;
    } finally {
      busy = false;
    }
    index = (index + 1) % frames;
    if (index === 0 && ++loops >= loopsLeft) { wanted = false; anim.onChange?.(); return; }
    if (running()) timer = setTimeout(drawNext, Math.max(0, ms - (performance.now() - started)));
  }

  const anim = {
    onChange: null, // called when playing() changes on its own (the GIF ran out of loops)
    playing: () => wanted && !stopped,
    // update starts or pauses the loop to match the current conditions.
    update() {
      // On a resume the frame on screen gets the first frame's time again.
      if (running()) { if (!timer && !busy) timer = setTimeout(drawNext, firstMs); }
      else { clearTimeout(timer); timer = 0; }
    },
    setVisible(on) { visible = on; anim.update(); },
    play() { if (loops >= loopsLeft) loops = 0; wanted = true; anim.update(); anim.onChange?.(); },
    pause() { wanted = false; anim.update(); anim.onChange?.(); },
    stop() {
      if (stopped) return;
      stopped = true;
      clearTimeout(timer);
      onScreen.unobserve(canvas);
      animations.delete(canvas);
      decoder.close();
    },
  };
  animations.set(canvas, anim);
  onScreen.observe(canvas);
  return anim;
}

// wipe clears a canvas's pixels and shrinks its backing store, so nothing
// of the photo survives in memory the page can read back. An animation on
// it stops for good.
export function wipe(canvas) {
  animations.get(canvas)?.stop();
  canvas.getContext('2d')?.clearRect(0, 0, canvas.width, canvas.height);
  canvas.width = 1;
  canvas.height = 1;
}

// blockSaving turns off the browser's own ways to keep an image from el:
// the context menu (Save image, Copy image), dragging it out, and selecting
// it. Casual users only: devtools can still read anything on the page.
export function blockSaving(el) {
  const stop = (e) => e.preventDefault();
  el.addEventListener('contextmenu', stop);
  el.addEventListener('dragstart', stop);
  el.addEventListener('selectstart', stop);
}

// isCaptureChord is the start of the system screenshot shortcuts: Cmd+Shift
// (3, 4, 5 on macOS) and Win+Shift (S on Windows). The chord arrives before
// the final key, so hiding on it beats the capture; on PrintScreen the
// browser hears only the keyup, after the capture.
const isCaptureChord = (e) => e.metaKey && e.shiftKey;

// CAPTURE_SIGNS are the exposures that suggest a screenshot rather than
// just looking away, so the sender is told about these only.
export const CAPTURE_SIGNS = new Set(['printscreen', 'chord', 'print']);

// watchExposure calls onExpose(why) when the photo might be captured: the
// window loses focus (a screenshot tool or another app takes over), the tab
// is hidden, a screenshot shortcut starts, PrintScreen is released, or the
// page is printed. It returns the function that stops watching.
export function watchExposure(onExpose) {
  const onKeyUp = (e) => { if (e.key === 'PrintScreen') onExpose('printscreen'); };
  const onKeyDown = (e) => { if (isCaptureChord(e)) onExpose('chord'); };
  const onHidden = () => { if (document.visibilityState === 'hidden') onExpose('hidden'); };
  const onBlur = () => onExpose('blur');
  const onPrint = () => onExpose('print');
  window.addEventListener('blur', onBlur);
  window.addEventListener('keyup', onKeyUp);
  window.addEventListener('keydown', onKeyDown, true);
  window.addEventListener('beforeprint', onPrint);
  document.addEventListener('visibilitychange', onHidden);
  return () => {
    window.removeEventListener('blur', onBlur);
    window.removeEventListener('keyup', onKeyUp);
    window.removeEventListener('keydown', onKeyDown, true);
    window.removeEventListener('beforeprint', onPrint);
    document.removeEventListener('visibilitychange', onHidden);
  };
}

// holdToView calls onChange(true) while target is pressed (pointer, or
// Space or Enter when it has focus) and onChange(false) on release. A
// photo that shows only under a held finger is awkward to screenshot on a
// phone, and on a desktop the free hand must reach the shortcut. It
// returns the function that stops listening.
export function holdToView(target, onChange) {
  let held = false;
  const set = (on) => { if (on !== held) { held = on; onChange(on); } };
  const down = (e) => {
    if (e.button > 0) return;
    target.setPointerCapture?.(e.pointerId);
    set(true);
  };
  const up = () => set(false);
  const keyDown = (e) => {
    if ((e.key === ' ' || e.key === 'Enter') && !isCaptureChord(e)) { e.preventDefault(); set(true); }
  };
  const keyUp = (e) => { if (e.key === ' ' || e.key === 'Enter') set(false); };
  const listeners = [['pointerdown', down], ['pointerup', up], ['pointercancel', up], ['lostpointercapture', up],
    ['keydown', keyDown], ['keyup', keyUp], ['blur', up]];
  for (const [type, fn] of listeners) target.addEventListener(type, fn);
  return () => {
    for (const [type, fn] of listeners) target.removeEventListener(type, fn);
    set(false);
  };
}

// watchAttention calls onChange(false) when the person may have looked
// away from the page (the window loses focus or the mouse leaves it), and
// onChange(true) when they are back. Snapchat for Web hides chats this way.
export function watchAttention(onChange) {
  const away = () => onChange(false);
  const back = () => { if (document.hasFocus()) onChange(true); };
  const onHidden = () => { if (document.visibilityState === 'hidden') away(); };
  const root = document.documentElement;
  window.addEventListener('blur', away);
  window.addEventListener('focus', back);
  root.addEventListener('mouseleave', away);
  root.addEventListener('mouseenter', back);
  document.addEventListener('visibilitychange', onHidden);
  return () => {
    window.removeEventListener('blur', away);
    window.removeEventListener('focus', back);
    root.removeEventListener('mouseleave', away);
    root.removeEventListener('mouseenter', back);
    document.removeEventListener('visibilitychange', onHidden);
  };
}

// createPhotoCache keeps object URLs for profile photos, which are drawn as
// CSS backgrounds. Each URL is revoked when it falls out, so at most limit
// decoded photos stay reachable.
export function createPhotoCache(load, limit = 40) {
  const urls = new Map(); // source URL -> object URL, oldest first
  const pending = new Map(); // source URL -> Promise<string>
  return {
    peek(src) { return urls.get(src) || null; },
    async get(src) {
      if (urls.has(src)) return urls.get(src);
      if (!pending.has(src)) {
        pending.set(src, load(src).then((blob) => {
          const url = URL.createObjectURL(blob);
          urls.set(src, url);
          while (urls.size > limit) {
            const [oldest, old] = urls.entries().next().value;
            URL.revokeObjectURL(old);
            urls.delete(oldest);
          }
          return url;
        }).finally(() => pending.delete(src)));
      }
      return pending.get(src);
    },
    clear() {
      for (const url of urls.values()) URL.revokeObjectURL(url);
      urls.clear();
    },
  };
}
