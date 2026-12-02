import markSrc from './mintobill-mark.png';

// BrandMark: the MintoBill icon (paper + tick in teal) on its dark tile, from the
// owner's logo (Dec 2026). A plain <img>, so it is safe under the console's
// strict CSP. Decorative: the brand name is always next to it.
export default function BrandMark({ size = 32, className }) {
  return (
    <img
      // A bundled build asset, never tenant data; the console build has no public/ folder.
      // eslint-disable-next-line no-restricted-syntax
      src={markSrc}
      width={size}
      height={size}
      alt=""
      aria-hidden="true"
      draggable="false"
      className={className}
    />
  );
}

// Wordmark: "MintoBill" with the second half in the logo teal.
export function Wordmark({ className, accentClassName }) {
  return (
    <span className={className}>
      Minto<span className={accentClassName}>Bill</span>
    </span>
  );
}
