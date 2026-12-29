import { test } from 'node:test';
import assert from 'node:assert/strict';
import { forgetUploads, fromServer, move, picturesOf, sameList, uploadPictures } from './productImages.js';

const keys = (l) => l.map((i) => i.src).join('');
const four = fromServer(['a', 'b', 'c', 'd']);

test('pictures of a product, main first; older answers have only image', () => {
  assert.deepEqual(picturesOf({ image: 'a', images: ['a', 'b'] }), ['a', 'b']);
  assert.deepEqual(picturesOf({ image: 'a' }), ['a']);
  assert.deepEqual(picturesOf({ image: null, images: [] }), []);
  assert.deepEqual(picturesOf(null), []);
});

test('move keeps the order of the others', () => {
  assert.equal(keys(move(four, 2, 0)), 'cabd');
  assert.equal(keys(move(four, 0, 3)), 'bcda');
  assert.equal(move(four, 1, 1), four);
  assert.equal(move(four, 0, -1), four);
  assert.equal(move(four, 3, 4), four);
});

test('an unchanged list is recognised', () => {
  assert.equal(sameList(four, ['a', 'b', 'c', 'd']), true);
  assert.equal(sameList(move(four, 0, 1), ['a', 'b', 'c', 'd']), false);
  assert.equal(sameList(four.slice(1), ['a', 'b', 'c', 'd']), false);
  assert.equal(sameList([{ src: 'a', blob: {} }], ['a']), false);
});

test('only new pictures are uploaded, and only once when a save is tried again', async () => {
  const items = [{ src: 'blob:1', blob: { n: 1 } }, { src: '/files/t/old', blob: null }, { src: 'blob:2', blob: { n: 2 } }];
  const sent = [];
  let fail = true;
  const upload = async (b) => {
    if (b.n === 2 && fail) throw Object.assign(new Error('Bad request'), { fields: { file: 'too large' } });
    sent.push(b.n);
    return `/files/t/${b.n}`;
  };
  await assert.rejects(uploadPictures(items, upload), (e) => e.message === 'Picture 3: too large' && e.fields.images === e.message);
  fail = false;
  assert.deepEqual(await uploadPictures(items, upload), ['/files/t/1', '/files/t/old', '/files/t/2']);
  assert.deepEqual(sent, [1, 2]);
  forgetUploads(items);
  await uploadPictures(items, upload);
  assert.deepEqual(sent, [1, 2, 1, 2]);
});
