import { useRef, useState } from 'react';

const SWIPE = 30; // pixels sideways that count as a swipe

// useSlides is the state of a picture slider: the picture shown, which ones
// to download (the first, then each one when it is reached, so a page full
// of sliders downloads only first pictures) and the swipe handlers.
// swiped() tells whether a click comes right after a swipe (and is part of it).
export function useSlides(count) {
  const [index, setIndex] = useState(0);
  const [seen, setSeen] = useState(() => new Set([0]));
  const start = useRef(null);
  const swipedAt = useRef(0);
  const now = Math.min(index, Math.max(0, count - 1)); // the list may have become shorter

  const show = (i) => {
    const to = (i + count) % count;
    setIndex(to);
    // The next one too, so going on does not wait.
    setSeen((s) => new Set([...s, to, (to + 1) % count]));
  };

  const swipe = {
    onTouchStart: (e) => {
      start.current = e.touches.length === 1 ? { x: e.touches[0].clientX, y: e.touches[0].clientY } : null;
    },
    onTouchEnd: (e) => {
      const from = start.current;
      start.current = null;
      if (!from) return;
      const dx = e.changedTouches[0].clientX - from.x;
      const dy = e.changedTouches[0].clientY - from.y;
      if (Math.abs(dx) < SWIPE || Math.abs(dx) < Math.abs(dy)) return;
      swipedAt.current = Date.now();
      show(now + (dx < 0 ? 1 : -1));
    },
    onTouchCancel: () => {
      start.current = null;
    },
  };
  const swiped = () => Date.now() - swipedAt.current < 400;
  return { index: now, show, load: (i) => i === 0 || seen.has(i), swipe, swiped };
}
