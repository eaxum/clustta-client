const escapeHtml = (text) => String(text).replace(/&/g, '&amp;').replace(/</g, '&lt;')
  .replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;');

const inlineMarkdown = (text) => {
  const tokens = [];
  const protectedText = text.replace(/`([^`]+)`|\[([^\]\n]+)\]\((https?:\/\/[^\s)]+)\)/g, (_, code, label, url) => {
    tokens.push(code !== undefined
      ? `<code class="inline-code">${escapeHtml(code)}</code>`
      : `<a href="${escapeHtml(url)}" target="_blank" rel="noopener noreferrer">${escapeHtml(label)}</a>`);
    return `\uE100${tokens.length - 1}\uE101`;
  });
  const html = escapeHtml(protectedText).replace(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>')
    .replace(/(^|\s)\*([^*\n]+)\*(?=\s|[.,!?]|$)/g, '$1<em>$2</em>');
  return html.replace(/\uE100(\d+)\uE101/g, (_, index) => tokens[Number(index)] || '');
};

export const parseAgentMarkdown = (text) => {
  const lines = String(text || '').replace(/\r\n?/g, '\n').split('\n');
  const blocks = [];
  const segments = [];
  const flushHtml = () => {
    if (!blocks.length) return;
    segments.push({ type: 'html', html: blocks.join('').replace(/(?:<br>)+$/g, '') });
    blocks.length = 0;
  };
  let index = 0;
  while (index < lines.length) {
    const line = lines[index];
    const fence = line.match(/^\s*```([^`]*)$/);
    if (fence) {
      const code = [];
      index++;
      while (index < lines.length && !/^\s*```\s*$/.test(lines[index])) code.push(lines[index++]);
      index++;
      flushHtml();
      segments.push({ type: 'code', language: fence[1].trim() || 'Plain text', code: code.join('\n') });
      continue;
    }
    const heading = line.match(/^(#{1,6})\s+(.+)$/);
    if (heading) {
      const level = Math.min(heading[1].length + 1, 6);
      blocks.push(`<h${level}>${inlineMarkdown(heading[2])}</h${level}>`);
      index++;
      continue;
    }
    const list = line.match(/^\s*(?:([-*+])|(\d+)\.)\s+(.+)$/);
    if (list) {
      const ordered = !!list[2];
      const tag = ordered ? 'ol' : 'ul';
      const items = [];
      while (index < lines.length) {
        const item = lines[index].match(/^\s*(?:([-*+])|(\d+)\.)\s+(.+)$/);
        if (!item || !!item[2] !== ordered) break;
        items.push(`<li>${inlineMarkdown(item[3])}</li>`);
        index++;
      }
      blocks.push(`<${tag}${ordered ? ` start="${Number(list[2])}"` : ''}>${items.join('')}</${tag}>`);
      continue;
    }
    if (/^>\s?/.test(line)) {
      blocks.push(`<blockquote>${inlineMarkdown(line.replace(/^>\s?/, ''))}</blockquote>`);
    } else if (/^\s*([-*_])(?:\s*\1){2,}\s*$/.test(line)) {
      blocks.push('<hr>');
    } else if (!line.trim()) {
      if (blocks.length && blocks.at(-1) !== '<br>') blocks.push('<br>');
    } else {
      blocks.push(`${inlineMarkdown(line)}${index < lines.length - 1 && lines[index + 1].trim() ? '<br>' : ''}`);
    }
    index++;
  }
  flushHtml();
  return segments;
};
