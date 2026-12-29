import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fitInside, MAX_PHOTO_BYTES, MAX_PRODUCT_IMAGE_BYTES, needsCompress, needsShrink, preparePhoto, prepareProductPhoto } from './imageShrink.js';
import { MAX_IMAGE_BYTES } from './imageCheck.js';

test('only pictures over the limits are made smaller', () => {
  assert.equal(needsShrink({ size: MAX_IMAGE_BYTES }, 4096, 4096), false);
  assert.equal(needsShrink({ size: MAX_IMAGE_BYTES + 1 }, 800, 600), true);
  assert.equal(needsShrink({ size: 1000 }, 5000, 100), true);
});

test('the shape is kept and a small picture is not made larger', () => {
  assert.deepEqual(fitInside(4032, 3024, 2048), { width: 2048, height: 1536 });
  assert.deepEqual(fitInside(3024, 4032, 2048), { width: 1536, height: 2048 });
  assert.deepEqual(fitInside(800, 600, 2048), { width: 800, height: 600 });
  assert.deepEqual(fitInside(9000, 1, 2048), { width: 2048, height: 1 });
});

test('wrong kinds and giant files are refused before they are opened', async () => {
  assert.match((await preparePhoto({ type: 'image/gif', name: 'a.gif', size: 10 })).problem, /file is GIF/);
  assert.match((await preparePhoto({ type: 'image/jpeg', name: 'a.jpg', size: MAX_PHOTO_BYTES + 1 })).problem, /over 40 MB/);
});

test('product pictures: large files and large sides are compressed, wrong kinds refused', async () => {
  assert.equal(needsCompress({ size: 500 * 1024 }, 2048, 1000), false);
  assert.equal(needsCompress({ size: 500 * 1024 + 1 }, 800, 600), true);
  assert.equal(needsCompress({ size: 1000 }, 2049, 10), true);
  assert.equal(MAX_PRODUCT_IMAGE_BYTES, 3145728);
  assert.match((await prepareProductPhoto({ type: 'image/gif', name: 'a.gif', size: 10 })).problem, /file is GIF/);
  assert.match((await prepareProductPhoto({ type: 'image/webp', name: 'a.webp', size: MAX_PHOTO_BYTES + 1 })).problem, /over 40 MB/);
});
