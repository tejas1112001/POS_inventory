// Picture checks before upload, with the server's limits
// (backend internal/files/image.go): PNG, JPEG or WebP, at most 2 MB, at
// most 4096 pixels on each side and 16 megapixels. Each failed rule has its
// own message; the server checks again and says which rule failed.

export const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/webp'];
export const IMAGE_ACCEPT = IMAGE_TYPES.join(',');
export const MAX_IMAGE_BYTES = 2 * 1024 * 1024;
export const MAX_IMAGE_SIDE = 4096;
export const MAX_IMAGE_PIXELS = 16 * 1024 * 1024;
export const IMAGE_RULES_TEXT = 'PNG, JPEG or WebP, up to 2 MB and 4096 × 4096 pixels.';

const mb = (bytes) => `${(bytes / (1024 * 1024)).toFixed(1).replace(/\.0$/, '')} MB`;

// fileKind names a file's kind for a message: "GIF", "SVG", "PDF"…
export function fileKind({ type = '', name = '' } = {}) {
  const ext = /\.([a-z0-9]+)$/i.exec(name)?.[1];
  if (ext) return ext.toUpperCase();
  const sub = /^[a-z]+\/([a-z0-9.+-]+)/i.exec(type)?.[1];
  return sub ? sub.replace(/^svg\+xml$/i, 'svg').toUpperCase() : 'unknown';
}

// typeProblem and sizeProblem need only the file; dimensionProblem needs
// the picture's size in pixels. Each returns '' when the rule is met.
export function typeProblem(file) {
  if (IMAGE_TYPES.includes(file?.type)) return '';
  return `Use a PNG, JPEG or WebP picture (this file is ${fileKind(file)}).`;
}

export function sizeProblem(file) {
  if (!(file?.size > MAX_IMAGE_BYTES)) return '';
  return `The picture is ${mb(file.size)}; the most is 2 MB. Make it smaller and try again.`;
}

export function dimensionProblem(width, height) {
  if (width > MAX_IMAGE_SIDE || height > MAX_IMAGE_SIDE) {
    return `The picture is ${width} × ${height} pixels; the most is ${MAX_IMAGE_SIDE} pixels on each side.`;
  }
  if (width * height > MAX_IMAGE_PIXELS) {
    return `The picture is ${width} × ${height} pixels (${((width * height) / 1e6).toFixed(1)} megapixels); the most is 16 megapixels.`;
  }
  return '';
}

// readDimensions loads a picture to learn its size in pixels.
function readDimensions(file) {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file);
    const img = new Image();
    img.onload = () => {
      URL.revokeObjectURL(url);
      resolve({ width: img.naturalWidth, height: img.naturalHeight });
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error('unreadable'));
    };
    img.src = url;
  });
}

// checkImageFile runs every rule on a chosen file. It resolves to '' when
// the picture can be uploaded, or to the message for the first failed rule.
export async function checkImageFile(file) {
  if (!file) return '';
  const quick = typeProblem(file) || sizeProblem(file);
  if (quick) return quick;
  try {
    const { width, height } = await readDimensions(file);
    if (!width || !height) throw new Error('unreadable');
    return dimensionProblem(width, height);
  } catch {
    return 'The picture could not be read. It may be damaged; try saving it again as PNG or JPEG.';
  }
}

// readAsDataUrl reads a file as a data URL (the server takes pictures so).
export function readAsDataUrl(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result);
    reader.onerror = reject;
    reader.readAsDataURL(file);
  });
}
