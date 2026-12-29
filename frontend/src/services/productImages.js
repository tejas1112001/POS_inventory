import { api } from './api';
import { uploadPictures } from '../lib/productImages';

// uploadProductPictures sends a form's new pictures and resolves to the
// product's "images" (every URL in order).
export const uploadProductPictures = (items) =>
  uploadPictures(items, async (blob) => {
    const body = new FormData();
    body.append('purpose', 'product_image');
    body.append('file', blob, 'picture');
    return (await api.postFormData('/api/files', body, { quiet: true })).url;
  });
