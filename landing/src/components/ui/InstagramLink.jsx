import { contact } from '@/content/site';
import { cn } from '@/lib/cn';

/** Link to our Instagram page. lucide-react has no brand icons, so the icon is drawn here in its style. */
export function InstagramLink({ className }) {
  return (
    <a
      href={contact.instagram.url}
      target="_blank"
      rel="noopener noreferrer"
      className={cn('inline-flex min-h-10 items-center gap-2 text-[15px] transition-colors', className)}
    >
      <svg className="size-5 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <rect width="20" height="20" x="2" y="2" rx="5" ry="5" />
        <circle cx="12" cy="12" r="4" />
        <path d="M17.5 6.5h.01" />
      </svg>
      <span>
        <span className="sr-only">Instagram: </span>
        {contact.instagram.handle}
        <span className="sr-only"> (opens in a new tab)</span>
      </span>
    </a>
  );
}
