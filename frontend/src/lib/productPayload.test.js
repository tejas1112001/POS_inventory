import test from 'node:test';
import assert from 'node:assert/strict';
import { productUpdatePayload } from './productPayload.js';

test('the other product screens do not touch the pictures', () => {
  const body = productUpdatePayload({ name: 'Tea', image: '/files/t/a', images: ['/files/t/a'] });
  assert.equal('image' in body || 'images' in body, false);
});
