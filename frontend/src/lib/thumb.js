// thumb is the URL of a smaller copy of an uploaded picture, which fits in
// size x size pixels. The server has these sizes only (thumbSizes in
// backend/internal/files/thumb.go). Other addresses (data:, blob:, the
// app's own files) come back as they are.
const UPLOADED = /^\/(files\/t|api\/files)\/[0-9a-f-]{36}$/i;
const SIZES = [160, 480, 960];

export function thumb(src, size) {
  if (!SIZES.includes(size)) throw new Error(`thumb: no size ${size}`);
  return typeof src === 'string' && UPLOADED.test(src) ? `${src}?w=${size}` : src;
}
