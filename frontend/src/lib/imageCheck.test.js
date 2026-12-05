// Unit tests for the picture checks. Run with `npm run test:unit`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { dimensionProblem, fileKind, MAX_IMAGE_BYTES, sizeProblem, typeProblem } from './imageCheck.js';

test('PNG, JPEG and WebP are accepted; other kinds are named', () => {
  for (const type of ['image/png', 'image/jpeg', 'image/webp']) assert.equal(typeProblem({ type, name: 'a' }), '');
  assert.equal(typeProblem({ type: 'image/gif', name: 'cat.gif' }), 'Use a PNG, JPEG or WebP picture (this file is GIF).');
  assert.match(typeProblem({ type: 'image/svg+xml', name: '' }), /this file is SVG/);
  assert.match(typeProblem({ type: '', name: 'photo.heic' }), /this file is HEIC/);
  assert.equal(fileKind({}), 'unknown');
});

test('size: at most 2 MB, with the file size in the message', () => {
  assert.equal(sizeProblem({ size: MAX_IMAGE_BYTES }), '');
  assert.equal(sizeProblem({ size: 3.4 * 1024 * 1024 }), 'The picture is 3.4 MB; the most is 2 MB. Make it smaller and try again.');
  assert.match(sizeProblem({ size: 5 * 1024 * 1024 }), /is 5 MB;/);
});

test('dimensions: 4096 on each side and 16 megapixels', () => {
  assert.equal(dimensionProblem(4096, 4096), '');
  assert.equal(dimensionProblem(5000, 3000), 'The picture is 5000 × 3000 pixels; the most is 4096 pixels on each side.');
  assert.equal(dimensionProblem(4096, 4096 + 1).includes('each side'), true);
  assert.equal(dimensionProblem(800, 600), '');
});
