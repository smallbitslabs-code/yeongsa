import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';

const file = (name) => readFileSync(new URL(`../static/vendor/${name}`, import.meta.url));

test('vendored hls.js matches the recorded hash', () => {
  const recorded = file('README.md').toString().match(/sha256\s+([0-9a-f]{64})/)[1];
  assert.equal(createHash('sha256').update(file('hls.min.js')).digest('hex'), recorded);
});
