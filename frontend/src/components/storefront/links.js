// Links built from the shop's own text. Each has a fixed start, so the
// text can never become another kind of link.
export const telHref = (phone) => `tel:${String(phone).replace(/[^\d+]/g, '')}`;

export const mapsHref = (shop) =>
  `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(`${shop.name}, ${shop.address}`)}`;
