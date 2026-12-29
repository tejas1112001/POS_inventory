// Product photos over the server's limits (2 MB, 4096 pixels a side, see
// imageCheck.js) are made smaller here, in the browser, before they are
// uploaded. The file on the phone or computer is not touched.
import { dimensionProblem, MAX_IMAGE_BYTES, readAsDataUrl, sizeProblem, typeProblem } from './imageCheck.js';

export const PHOTO_RULES_TEXT = 'PNG, JPEG or WebP. Large photos are made smaller automatically.';
// Above this a phone's browser may run out of memory opening the picture.
export const MAX_PHOTO_BYTES = 40 * 1024 * 1024;

// Tried in this order until the result fits: the longest side in pixels and
// the JPEG quality. The shop shows at most 960 pixels, so 2048 stays sharp.
const TRIES = [
  [2048, 0.85],
  [2048, 0.7],
  [1600, 0.7],
  [1200, 0.6],
];

// needsShrink: whether a picture is over the server's limits.
export const needsShrink = (file, width, height) => Boolean(sizeProblem(file) || dimensionProblem(width, height));

// fitInside is the size that fits in side x side, same shape, never larger.
export function fitInside(width, height, side) {
  const k = Math.min(1, side / Math.max(width, height));
  return { width: Math.max(1, Math.round(width * k)), height: Math.max(1, Math.round(height * k)) };
}

async function shrink(img) {
  for (const [side, quality] of TRIES) {
    const { width, height } = fitInside(img.naturalWidth, img.naturalHeight, side);
    const canvas = Object.assign(document.createElement('canvas'), { width, height });
    const g = canvas.getContext('2d');
    g.fillStyle = '#fff'; // JPEG has no see-through parts: they become white, as the shop shows them
    g.fillRect(0, 0, width, height);
    g.imageSmoothingQuality = 'high';
    g.drawImage(img, 0, 0, width, height);
    const blob = await new Promise((done) => canvas.toBlob(done, 'image/jpeg', quality));
    if (blob && blob.size <= MAX_IMAGE_BYTES) return blob;
  }
  throw new Error('could not shrink');
}

// preparePhoto makes a chosen file ready to upload. It resolves to
// { dataUrl } or { problem: the message to show }.
export async function preparePhoto(file) {
  const wrong = typeProblem(file);
  if (wrong) return { problem: wrong };
  if (file.size > MAX_PHOTO_BYTES) return { problem: 'This photo is over 40 MB, which is too large to open here. Choose a smaller one.' };
  const url = URL.createObjectURL(file);
  try {
    const img = new Image();
    img.src = url;
    await img.decode();
    if (!needsShrink(file, img.naturalWidth, img.naturalHeight)) return { dataUrl: await readAsDataUrl(file) };
    const small = await shrink(img);
    return { dataUrl: await readAsDataUrl(small) };
  } catch {
    return { problem: 'The picture could not be read. It may be damaged; try another photo.' };
  } finally {
    URL.revokeObjectURL(url);
  }
}

// ------------------------------------------------------- product pictures

// Each picture of a product may be 3 MB on the server
// (files.MaxProductImageBytes).
export const MAX_PRODUCT_IMAGE_BYTES = 3 * 1024 * 1024;
const PRODUCT_SIDE = 2048;
// A picture this small is sent as it is; the server compresses it too.
const SMALL_ENOUGH = 500 * 1024;
const PRODUCT_TRIES = [
  [PRODUCT_SIDE, 0.88],
  [PRODUCT_SIDE, 0.75],
  [1600, 0.7],
  [1200, 0.6],
];

// needsCompress: whether a product picture is made smaller before upload.
export const needsCompress = (file, width, height) => file.size > SMALL_ENOUGH || Math.max(width, height) > PRODUCT_SIDE;

const fitsProduct = (file, width, height) => file.size <= MAX_PRODUCT_IMAGE_BYTES && !dimensionProblem(width, height);

async function draw(img, side, quality, type) {
  const { width, height } = fitInside(img.naturalWidth, img.naturalHeight, side);
  const canvas = Object.assign(document.createElement('canvas'), { width, height });
  const g = canvas.getContext('2d');
  if (type === 'image/jpeg') {
    g.fillStyle = '#fff';
    g.fillRect(0, 0, width, height);
  }
  g.imageSmoothingQuality = 'high';
  g.drawImage(img, 0, 0, width, height);
  return new Promise((done) => canvas.toBlob(done, type, quality));
}

// prepareProductPhoto compresses a chosen product picture (WebP; JPEG in a
// browser that cannot write WebP). It resolves to { blob } or { problem }.
export async function prepareProductPhoto(file) {
  const wrong = typeProblem(file);
  if (wrong) return { problem: wrong };
  if (file.size > MAX_PHOTO_BYTES) return { problem: 'This photo is over 40 MB, which is too large to open here. Choose a smaller one.' };
  const url = URL.createObjectURL(file);
  try {
    const img = new Image();
    img.src = url;
    await img.decode();
    const fits = fitsProduct(file, img.naturalWidth, img.naturalHeight);
    if (fits && !needsCompress(file, img.naturalWidth, img.naturalHeight)) return { blob: file };
    for (const [side, quality] of PRODUCT_TRIES) {
      let blob = await draw(img, side, quality, 'image/webp');
      if (blob?.type !== 'image/webp') {
        // JPEG has no see-through parts: a PNG that fits is sent as it is.
        if (fits && file.type !== 'image/jpeg') return { blob: file };
        blob = await draw(img, side, quality, 'image/jpeg');
      }
      if (blob && blob.size <= MAX_PRODUCT_IMAGE_BYTES) return { blob: fits && blob.size >= file.size ? file : blob };
    }
    return { problem: 'The picture could not be made small enough (3 MB). Choose another one.' };
  } catch {
    return { problem: 'The picture could not be read. It may be damaged; try another photo.' };
  } finally {
    URL.revokeObjectURL(url);
  }
}
