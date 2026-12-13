const LINK_TARGET = '(home|guide|testing|typing|dm|profile)';

function escapeHtml(value: string) {
  return value.replace(/[&<>"']/g, (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char] || char));
}

export function instructionHtml(text: string, linkTag: 'button' | 'span' = 'span') {
  const pattern = new RegExp(`\\[(.+?)\\]\\(${LINK_TARGET}\\)`, 'g');
  const attrs = linkTag === 'button' ? ' type="button"' : '';
  return text.split(/\r?\n/).map((line) => {
    let out = escapeHtml(line);
    out = out.replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>');
    out = out.replace(pattern, (_match, label, target) => (
      `<${linkTag}${attrs} class="instruction-link" data-jump="${target}">${label}</${linkTag}>`
    ));
    return out;
  }).join('<br>');
}
