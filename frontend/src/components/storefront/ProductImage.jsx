import { Apple, Baby, Bandage, BookOpen, Coffee, Cookie, Droplets, Footprints, Milk, Package, Pill, PillBottle, Shirt, ShoppingBag, Smartphone, SprayCan, Syringe, Thermometer } from 'lucide-react';
import { toneOf } from '@/lib/storefront';
import { thumb } from '@/lib/thumb';
import { cn } from '@/lib/utils';

// Placeholder icons by words in the product's name, then its category. The
// first match wins, so the more exact words come first.
const ICONS = [
  [/thermometer/i, Thermometer],
  [/bandage|plaster|cotton roll|gauze|first aid|\bmasks?\b/i, Bandage],
  [/lancet|syringe|insulin|test strip|diabet/i, Syringe],
  [/diaper|\bbaby\b/i, Baby],
  [/tablet|capsule|lozenge/i, Pill],
  [/syrup|vitamin|supplement|\bmg\b|\d+mg/i, PillBottle],
  [/spray|deodorant|freshener|cleaner/i, SprayCan],
  [/sanitizer|liquid|shampoo|soap|\bgel\b|cream|lotion|\boil\b|\bors\b/i, Droplets],
  [/\bsocks?\b|shoe|sandal|slipper|footwear/i, Footprints],
  [/\bbag\b|\btote\b|purse|wallet/i, ShoppingBag],
  [/shirt|kurt[ai]|saree|jean|chino|jacket|sweater|legging|palazzo|frock|shorts|dress|scarf|\bcap\b|\bwear\b|cloth|apparel/i, Shirt],
  [/\btea\b|coffee/i, Coffee],
  [/milk|curd|paneer|butter|dairy/i, Milk],
  [/biscuit|cookie|snack|namkeen|chips/i, Cookie],
  [/fruit|vegetable|apple|banana/i, Apple],
  [/phone|charger|cable|earphone|electronic/i, Smartphone],
  [/book|pen\b|pencil|stationery/i, BookOpen],
  [/pain|fever|cough|\bcold\b|stomach|medicine|pharma/i, Pill],
];

const TONES = [
  ['bg-teal-soft', 'text-success-fg'],
  ['bg-amber-soft', 'text-warning-fg'],
  ['bg-info-bg', 'text-info-fg'],
  ['bg-secondary', 'text-navy'],
];

function iconFor(product) {
  for (const text of [product.name, product.category]) {
    const hit = text && ICONS.find(([words]) => words.test(text));
    if (hit) return hit[1];
  }
  return Package;
}

// ProductImage fills its box with the product's photo (the whole photo,
// never cropped), or a tinted tile with an icon when it has none. Products
// of one category share a colour. It downloads a copy made for the size it
// is shown at. first: on screen when the page opens, so it is not put off.
export default function ProductImage({ product, className, large = false, first = false }) {
  if (product.image) {
    return (
      <img
        src={thumb(product.image, large ? 960 : 480)}
        alt={product.name}
        loading={large || first ? 'eager' : 'lazy'}
        fetchPriority={first ? 'high' : undefined}
        decoding="async"
        className={cn('size-full bg-white object-contain', large ? 'p-6' : 'p-3', className)}
      />
    );
  }
  const Icon = iconFor(product);
  const [tile, ink] = TONES[toneOf(product.category || product.name, TONES.length)];
  return (
    <div aria-hidden="true" className={cn('flex size-full items-center justify-center', tile, className)}>
      <span className={cn('flex items-center justify-center rounded-full bg-white/75', ink, large ? 'size-28 sm:size-36' : 'size-14 sm:size-18')}>
        <Icon strokeWidth={1.5} className={large ? 'size-14 sm:size-18' : 'size-7 sm:size-9'} />
      </span>
    </div>
  );
}
