// Email campaigns (docs/EMAIL_CAMPAIGNS.md): labels and the simple editor.

export const CAMPAIGN_STATUS = {
  draft: { label: 'Draft', tone: 'muted' },
  scheduled: { label: 'Scheduled', tone: 'info' },
  sending: { label: 'Sending', tone: 'warning' },
  sent: { label: 'Sent', tone: 'success' },
  cancelled: { label: 'Stopped', tone: 'danger' },
};

// What each recipient status means, in the shop's words. There is no
// "Delivered": a mail server only says it accepted an email.
export const RECIPIENT_STATUS = {
  pending: { label: 'Waiting', hint: 'Not sent yet.' },
  queued: { label: 'Sending', hint: 'Handed to your mail server.' },
  sent: { label: 'Sent', hint: 'Your mail server accepted it. It may still land in spam or bounce later.' },
  failed: { label: 'Failed', hint: 'Could not be sent after several tries.' },
  bounced: { label: 'Bounced', hint: 'The mail server refused the address or the email.' },
  skipped: { label: 'Skipped', hint: 'Not sent: unsubscribed, no longer agreeing, or the campaign was stopped.' },
};

const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);

// simpleHTML builds an email from the simple editor's fields: a picture,
// a heading, the message (a blank line starts a new paragraph) and a
// button. Merge fields ({{name}}, {{shop}}) pass through.
export function simpleHTML({ image, heading, message, buttonText, buttonLink, color = '#0f766e' }) {
  const accent = /^#[0-9a-fA-F]{6}$/.test(color) ? color : '#0f766e';
  const parts = ['<div style="padding:32px 24px;font-size:16px;line-height:24px;">'];
  if (image) parts.push(`<img src="${esc(image)}" alt="" style="display:block;width:100%;max-width:592px;border-radius:6px;margin:0 0 20px;">`);
  if (heading?.trim()) parts.push(`<h1 style="margin:0 0 16px;font-size:26px;line-height:34px;color:${accent};">${esc(heading.trim())}</h1>`);
  String(message || '')
    .split(/\n\s*\n/)
    .map((p) => p.trim())
    .filter(Boolean)
    .forEach((p) => parts.push(`<p style="margin:0 0 16px;">${esc(p).replace(/\n/g, '<br>')}</p>`));
  if (buttonText?.trim() && /^https?:\/\/\S+$/i.test(buttonLink?.trim() || '')) {
    parts.push(
      `<table role="presentation" cellpadding="0" cellspacing="0" style="margin:8px 0 0;"><tr><td style="background:${accent};border-radius:6px;">` +
        `<a href="${esc(buttonLink.trim())}" style="display:inline-block;padding:12px 24px;color:#ffffff;text-decoration:none;font-weight:bold;">${esc(buttonText.trim())}</a>` +
        '</td></tr></table>'
    );
  }
  parts.push('</div>');
  return parts.join('\n');
}

// sendTime says how long a campaign takes: the shop's mail server sends
// at most dailyCap emails a day (counting receipts), and campaigns go a
// few a minute.
export function sendTime(count, { dailyCap = 300, sentLast24h = 0, perMinute = 25 } = {}) {
  if (!count) return '';
  const today = Math.max(0, dailyCap - sentLast24h);
  if (count <= today) {
    const minutes = Math.ceil(count / perMinute);
    return minutes <= 1 ? 'about a minute' : `about ${minutes} minutes`;
  }
  const days = 1 + Math.ceil((count - today) / dailyCap);
  return `about ${days} days (your mail server sends at most ${dailyCap} emails a day)`;
}

export const plural = (n, one, many = `${one}s`) => `${Number(n) || 0} ${Number(n) === 1 ? one : many}`;
