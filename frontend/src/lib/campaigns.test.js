import { test } from 'node:test';
import assert from 'node:assert/strict';
import { plural, sendTime, simpleHTML } from './campaigns.js';

test('simpleHTML escapes text and keeps merge fields', () => {
  const html = simpleHTML({ heading: 'Hi {{name}} <b>', message: 'Line one\nline two\n\nSecond "para"', buttonText: 'Shop now', buttonLink: 'https://x.test/a?b=1&c=2' });
  assert.match(html, /<h1[^>]*>Hi \{\{name\}\} &lt;b&gt;<\/h1>/);
  assert.match(html, /<p style="margin:0 0 16px;">Line one<br>line two<\/p>/);
  assert.match(html, /Second &quot;para&quot;/);
  assert.match(html, /href="https:\/\/x\.test\/a\?b=1&amp;c=2"/);
});

test('simpleHTML drops a button without a web link and a bad colour', () => {
  const html = simpleHTML({ message: 'x', buttonText: 'Go', buttonLink: 'javascript:alert(1)', color: 'red;background:url(x)' });
  assert.doesNotMatch(html, /javascript|Go</);
  assert.doesNotMatch(html, /red;/);
});

test('sendTime uses the daily cap', () => {
  assert.equal(sendTime(0), '');
  assert.equal(sendTime(10, { dailyCap: 300, sentLast24h: 0, perMinute: 25 }), 'about a minute');
  assert.equal(sendTime(100, { dailyCap: 300, sentLast24h: 0, perMinute: 25 }), 'about 4 minutes');
  assert.match(sendTime(700, { dailyCap: 300, sentLast24h: 0, perMinute: 25 }), /^about 3 days/);
  assert.equal(plural(1, 'customer'), '1 customer');
  assert.equal(plural(2, 'customer'), '2 customers');
});
