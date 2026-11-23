import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('./AgentCodeBlock.vue', import.meta.url), 'utf8')
  .split('<script setup>')[1].split('</script>')[0].replace(/^import .*;\r?\n/gm, '');

const harness = () => {
  const props = { code: '<script>literal</script>\nprint(1)', language: 'python' };
  const writes = [];
  const errors = [];
  const callbacks = {};
  const timers = new Set();
  const context = {
    defineProps: () => props,
    defineEmits: () => (...args) => errors.push(args),
    useIconStore: () => ({}),
    useI18n: () => ({ t: key => key }),
    ref: value => ({ value }),
    watch: (_, callback) => { callbacks.change = callback; },
    onBeforeUnmount: callback => { callbacks.unmount = callback; },
    setTimeout: callback => { timers.add(callback); return callback; },
    clearTimeout: callback => timers.delete(callback),
    ClipboardService: { WriteText: async value => writes.push(value) },
  };
  runInNewContext(`${source}\nthis.api = { copyCode, copied };`, context);
  return { ...context, props, writes, errors, callbacks, timers };
};

test('copies raw code and resets the temporary copied indicator', async () => {
  const h = harness();
  await h.api.copyCode();
  assert.deepEqual(h.writes, [h.props.code]);
  assert.equal(h.api.copied.value, true);
  [...h.timers][0]();
  assert.equal(h.api.copied.value, false);
});

test('uses ActionButton for both icon-only and labelled states', () => {
  const template = readFileSync(new URL('./AgentCodeBlock.vue', import.meta.url), 'utf8')
    .split('<template>')[1].split('</template>')[0];
  assert.match(template, /<ActionButton v-if="copied"[^>]*:showLabel="true"/s);
  assert.match(template, /<ActionButton v-else[^>]*:showLabel="false"/s);
});

test('reports clipboard failure without showing successful feedback', async () => {
  const h = harness();
  h.ClipboardService.WriteText = async () => { throw new Error('clipboard unavailable'); };
  await h.api.copyCode();
  assert.equal(h.api.copied.value, false);
  assert.match(h.errors[0][1], /clipboard unavailable/);
});

test('cleans up feedback when code changes or the component unmounts', async () => {
  const h = harness();
  await h.api.copyCode();
  h.callbacks.change();
  assert.equal(h.api.copied.value, false);
  assert.equal(h.timers.size, 0);
  await h.api.copyCode();
  h.callbacks.unmount();
  assert.equal(h.timers.size, 0);
});

test('does not show copied feedback for a stale asynchronous clipboard result', async () => {
  const h = harness();
  let finish;
  h.ClipboardService.WriteText = () => new Promise(resolve => { finish = resolve; });
  const copying = h.api.copyCode();
  h.props.code = 'new code';
  finish();
  await copying;
  assert.equal(h.api.copied.value, false);
});
