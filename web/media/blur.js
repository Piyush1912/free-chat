// Drift: photo blur in the browser. Faces are found with Google's MediaPipe
// face detector (WebAssembly, served by Drift itself from /vendor/, see
// `make mediapipe`) and destroyed on a canvas, then the copy is stored next
// to its original (POST /media/{id}/blurred). The photo is never sent to a
// face service, and the server does no image work for it. Blurring on the
// sender's device is safe: the blur protects the sender's own photo.
//
// The detection windows, merging and face boxes follow face-glitch-mob's
// browser detector (frontend/gl/faces.js), where they were tuned.

import { api } from '../core/api.js';
import { state } from '../core/state.js';
import { fetchImage } from './private-image.js';

// MEDIAPIPE must match MEDIAPIPE_VERSION in the Makefile.
const MEDIAPIPE = '/vendor/mediapipe/1.2.3';

// BlurUnavailable means the detector could not load here (not downloaded on
// the server, an old browser, offline); the caller can use the server's face
// service instead.
export class BlurUnavailable extends Error {}

let detectorPromise = null;

function loadDetector() {
  detectorPromise ??= (async () => {
    const vision = await import(`${MEDIAPIPE}/vision_bundle.mjs`);
    const files = await vision.FilesetResolver.forVisionTasks(`${MEDIAPIPE}/wasm`);
    return vision.FaceDetector.createFromOptions(files, {
      baseOptions: { modelAssetPath: `${MEDIAPIPE}/face.tflite`, delegate: 'CPU' },
      runningMode: 'IMAGE',
      // Real faces score above 0.9; lamps and other clutter peak near 0.6.
      minDetectionConfidence: 0.75,
    });
  })().catch((ex) => {
    detectorPromise = null; // a later photo may try again
    throw new BlurUnavailable(ex.message);
  });
  return detectorPromise;
}

// detectionWindows are square crops to run the detector on: the whole
// photo, then overlapping windows of half and a quarter of the short side.
// The model sees a 128 px input, so a small face needs a smaller crop.
export function detectionWindows(width, height, minWindow = 256) {
  const windows = [{ x: 0, y: 0, w: width, h: height }];
  const short = Math.min(width, height);
  for (const side of [Math.floor(short / 2), Math.floor(short / 4)]) {
    if (side < minWindow) break;
    const stride = Math.floor(side / 2);
    for (let y = 0; y < height; y += stride) {
      for (let x = 0; x < width; x += stride) {
        const wx = Math.min(x, width - side);
        const wy = Math.min(y, height - side);
        if (!windows.some((w) => w.x === wx && w.y === wy && w.w === side)) windows.push({ x: wx, y: wy, w: side, h: side });
        if (x + side >= width) break;
      }
      if (y + side >= height) break;
    }
  }
  return windows;
}

function iou(a, b) {
  const inter = Math.max(Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x), 0) *
    Math.max(Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y), 0);
  return inter / (a.w * a.h + b.w * b.h - inter);
}

// mergeDetections keeps the best box when windows find the same face, and
// drops a box mostly inside a stronger one.
export function mergeDetections(found, overlap = 0.3) {
  const kept = [];
  for (const d of [...found].sort((a, b) => b.score - a.score)) {
    const covered = kept.some((k) => {
      const inter = iou(k, d) * (k.w * k.h + d.w * d.h) / (1 + iou(k, d));
      return iou(k, d) > overlap || inter > 0.6 * d.w * d.h;
    });
    if (!covered) kept.push(d);
  }
  return kept;
}

// faceBox widens a detection to a square that also covers hair, ears and
// chin, kept inside the photo.
export function faceBox(box, width, height) {
  const size = Math.max(Math.min(Math.round(Math.max(box.w, box.h) * 1.4), width, height), 1);
  const cx = box.x + box.w / 2;
  const cy = box.y + box.h / 2 - 0.08 * box.h;
  return {
    x: Math.round(Math.min(Math.max(cx - size / 2, 0), width - size)),
    y: Math.round(Math.min(Math.max(cy - size / 2, 0), height - size)),
    w: size, h: size,
  };
}

async function findFaces(bitmap) {
  const detector = await loadDetector();
  const crop = new OffscreenCanvas(1, 1);
  const ctx = crop.getContext('2d');
  const found = [];
  for (const win of detectionWindows(bitmap.width, bitmap.height)) {
    const scale = Math.min(640 / win.w, 1); // a fixed cost per window
    crop.width = Math.round(win.w * scale);
    crop.height = Math.round(win.h * scale);
    ctx.drawImage(bitmap, win.x, win.y, win.w, win.h, 0, 0, crop.width, crop.height);
    for (const d of detector.detect(crop).detections) {
      const b = d.boundingBox;
      found.push({
        x: win.x + b.originX / scale, y: win.y + b.originY / scale,
        w: b.width / scale, h: b.height / scale, score: d.categories[0]?.score ?? 0,
      });
    }
  }
  return mergeDetections(found).map((b) => faceBox(b, bitmap.width, bitmap.height));
}

// BLOCKS is how many blocks a face becomes across. Shrinking a region to a
// few pixels and stretching it back destroys its detail for good; the blur
// on top only hides the block edges.
const BLOCKS = 6;

// destroy replaces region r of ctx's canvas with its blocks, blurred.
function destroy(ctx, r, blocks) {
  const tiny = new OffscreenCanvas(blocks, Math.max(1, Math.round(blocks * r.h / r.w)));
  tiny.getContext('2d').drawImage(ctx.canvas, r.x, r.y, r.w, r.h, 0, 0, tiny.width, tiny.height);
  ctx.save();
  ctx.beginPath();
  ctx.rect(r.x, r.y, r.w, r.h);
  ctx.clip();
  ctx.imageSmoothingEnabled = false;
  ctx.drawImage(tiny, r.x, r.y, r.w, r.h);
  ctx.filter = `blur(${Math.max(4, Math.round(r.w / blocks / 2))}px)`;
  ctx.drawImage(ctx.canvas, r.x, r.y, r.w, r.h, r.x, r.y, r.w, r.h);
  ctx.restore();
}

// blurInBrowser makes a blurred copy of upload (a photo the sender just
// uploaded) and stores it as that photo's copy. It answers like the
// server's blur: the copy's view plus how many faces it found. It throws
// BlurUnavailable when the detector cannot run here.
export async function blurInBrowser(upload, whole) {
  if (typeof OffscreenCanvas === 'undefined') throw new BlurUnavailable('no OffscreenCanvas');
  if (!whole) await loadDetector(); // fail early, before any work
  const bitmap = await createImageBitmap(await fetchImage(upload.url, state.token));
  try {
    const canvas = new OffscreenCanvas(bitmap.width, bitmap.height);
    const ctx = canvas.getContext('2d');
    ctx.drawImage(bitmap, 0, 0);
    let faces = 0;
    if (whole) {
      destroy(ctx, { x: 0, y: 0, w: bitmap.width, h: bitmap.height }, 24);
    } else {
      const boxes = await findFaces(bitmap);
      for (const b of boxes) destroy(ctx, b, BLOCKS);
      faces = boxes.length;
    }
    const blob = await canvas.convertToBlob({ type: 'image/jpeg', quality: 0.9 });
    const form = new FormData();
    form.append('image', blob, 'blurred.jpg');
    const copy = await api('POST', `/media/${upload.id}/blurred`, form);
    return { ...copy, faces };
  } finally {
    bitmap.close();
  }
}
