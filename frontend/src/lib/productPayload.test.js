import test from 'node:test';
import assert from 'node:assert/strict';
import { imageChange, productUpdatePayload } from './productPayload.js';

const saved = '/files/t/5f93d414-3885-46c8-8ec4-b3bf77ed217d';
const fresh = 'data:image/png;base64,AAAA';
const sent = (value, was) => JSON.parse(JSON.stringify({ image: imageChange(value, was) }));

test('an unchanged picture is left out, so the server keeps it', () => {
  assert.deepEqual(sent(saved, saved), {});
  assert.deepEqual(sent('', null), {});
  assert.deepEqual(sent(undefined, undefined), {});
});

test("a removed picture is sent as '' (null would keep it)", () => {
  assert.deepEqual(sent('', saved), { image: '' });
});

test('a new picture is sent, with or without one before', () => {
  assert.deepEqual(sent(fresh, saved), { image: fresh });
  assert.deepEqual(sent(fresh, null), { image: fresh });
});

test('the other product screens do not touch the picture', () => {
  assert.equal('image' in productUpdatePayload({ name: 'Tea', image: saved }), false);
});
