import assert from 'node:assert/strict';
import test from 'node:test';
import { parseAgentMarkdown } from './agentMarkdown.js';

const renderText = (text) => parseAgentMarkdown(text).map(block => block.html || '').join('');

test('renders headings and ordered and unordered lists', () => {
  const html = renderText('## Summary\n\n1. First\n2. Second\n\n- Third');
  assert.match(html, /<h3>Summary<\/h3>/);
  assert.match(html, /<ol start="1"><li>First<\/li><li>Second<\/li><\/ol>/);
  assert.match(html, /<ul><li>Third<\/li><\/ul>/);
});

test('preserves code verbatim without markdown or line break tags', () => {
  const blocks = parseAgentMarkdown('```python\n## comment\na = "**literal**"\nprint(a)\n```');
  assert.deepEqual(blocks, [{ type: 'code', language: 'python', code: '## comment\na = "**literal**"\nprint(a)' }]);
});

test('escapes HTML and rejects executable markdown links', () => {
  const html = renderText('<img src=x onerror=alert(1)>\n[bad](javascript:alert(1))');
  assert.doesNotMatch(html, /<img|<a /);
  assert.match(html, /&lt;img/);
  assert.match(renderText('[docs](https://example.com)'), /rel="noopener noreferrer"/);
});

test('keeps inline code literal and handles unfinished fences', () => {
  assert.match(renderText('`**literal**`'), /<code class="inline-code">\*\*literal\*\*<\/code>/);
  assert.equal(parseAgentMarkdown('```js\nconst a = 1;')[0].code, 'const a = 1;');
});

test('keeps code blocks separate for Vue rendering between prose segments', () => {
  assert.deepEqual(parseAgentMarkdown('Before\n\n```html\n<button>Copy</button>\n```\nAfter\n```\nlast\n```'), [
    { type: 'html', html: 'Before' },
    { type: 'code', language: 'html', code: '<button>Copy</button>' },
    { type: 'html', html: 'After' },
    { type: 'code', language: 'Plain text', code: 'last' },
  ]);
});
