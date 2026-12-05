// Unit tests for the phone rules. Run with `npm run test:unit`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { customerMobile, customerPhoneProblem, supplierPhoneProblem } from './phone.js';

test('customer phone: Indian mobile, prefixes and separators removed', () => {
  for (const v of ['9876543210', ' 98765 43210 ', '+91 98765-43210', '+919876543210', '919876543210', '09876543210', '(98765) 43210']) {
    assert.equal(customerMobile(v), '9876543210', v);
    assert.equal(customerPhoneProblem(v), '', v);
  }
  for (const v of ['12345', '5876543210', '98765432100', '+1 415 555 0100', '020 2345 6789']) {
    assert.equal(customerMobile(v), '', v);
    assert.match(customerPhoneProblem(v), /10-digit mobile/, v);
  }
  assert.equal(customerPhoneProblem(''), 'Phone number is required.');
});

test('supplier phone: 10 to 15 digits, landlines too', () => {
  for (const v of ['9876543210', '020 2345 6789', '+91 98765 43210', '(022) 2345-6789']) assert.equal(supplierPhoneProblem(v), '', v);
  for (const v of ['12345', '98765 4321x', '1234567890123456', '98+76543210']) assert.match(supplierPhoneProblem(v), /10 to 15 digits/, v);
  assert.equal(supplierPhoneProblem(' '), 'Phone number is required.');
});
