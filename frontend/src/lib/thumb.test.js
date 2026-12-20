import test from 'node:test';
import assert from 'node:assert/strict';
import { thumb } from './thumb.js';

const id = '0b7f9a3e-2f4c-4b8e-9d55-0a1b2c3d4e5f';

test('uploaded pictures get a smaller copy', () => {
  assert.equal(thumb(`/files/t/${id}`, 480), `/files/t/${id}?w=480`);
  assert.equal(thumb(`/api/files/${id}`, 160), `/api/files/${id}?w=160`);
});

test('anything else is left alone', () => {
  for (const src of ['', null, undefined, 'data:image/png;base64,AAAA', 'blob:https://x/y', '/assets/a.png', `/files/t/${id}?w=480`]) {
    assert.equal(thumb(src, 480), src);
  }
});

test('only the sizes the server has', () => {
  assert.throws(() => thumb(`/files/t/${id}`, 500));
});
