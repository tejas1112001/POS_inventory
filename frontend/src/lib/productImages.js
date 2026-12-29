// The pictures of a product: up to 5, the first one is the main picture.
// A form keeps them as a list of { key, src, blob }: src is what is shown;
// blob is a new picture not uploaded yet (null: the server has it at src).

export const MAX_PRODUCT_IMAGES = 5;

let nextKey = 1;

export const fromServer = (urls) => (urls || []).map((src) => ({ key: `s${src}`, src, blob: null }));
export const fromBlob = (blob) => ({ key: `n${nextKey++}`, src: URL.createObjectURL(blob), blob });

// picturesOf lists a product's picture URLs, the main one first (an older
// answer has only image).
export const picturesOf = (product) => (product?.images?.length ? product.images : product?.image ? [product.image] : []);

// move takes the picture at one place to another; the rest keep their order.
export function move(items, from, to) {
  if (from === to || !items[from] || to < 0 || to >= items.length) return items;
  const out = [...items];
  out.splice(to, 0, ...out.splice(from, 1));
  return out;
}

export const sameList = (items, savedUrls) => items.length === savedUrls.length && items.every((it, i) => !it.blob && it.src === savedUrls[i]);

// Uploaded pictures by blob: when saving fails after some uploads, the next
// try does not send them again.
const uploaded = new WeakMap();

// uploadPictures sends the new pictures one by one (upload(blob) resolves to
// the file's URL) and resolves to every URL in order, for "images" of the
// product. A failure says which picture it was.
export async function uploadPictures(items, upload) {
  const urls = [];
  for (const [i, it] of items.entries()) {
    if (it.blob && !uploaded.has(it.blob)) {
      try {
        uploaded.set(it.blob, await upload(it.blob));
      } catch (err) {
        const why = err?.fields?.file || err?.message || 'The upload failed. Try again.';
        const e = new Error(items.length > 1 ? `Picture ${i + 1}: ${why}` : why);
        e.fields = { images: e.message };
        throw e;
      }
    }
    urls.push(it.blob ? uploaded.get(it.blob) : it.src);
  }
  return urls;
}

// forgetUploads makes the next save upload again (the server no longer
// takes the earlier uploads).
export const forgetUploads = (items) => items.forEach((it) => it.blob && uploaded.delete(it.blob));
