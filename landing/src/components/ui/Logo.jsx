import { Link } from 'react-router-dom';
import { cn } from '@/lib/cn';

// The MintoBill logo (icon + name). White "Minto" text, so it is only for the
// dark header and footer. Source: public/logo.png, cleaned and resized.
const LOGO_SRC = '/assets/mintobill-logo-v2.png';
const LOGO_W = 548;
const LOGO_H = 120;

export function LogoImage({ className = 'h-9' }) {
  return (
    <img src={LOGO_SRC} width={LOGO_W} height={LOGO_H} alt="MintoBill" className={cn('w-auto', className)} />
  );
}

export function Logo({ className }) {
  return (
    <Link to="/" aria-label="MintoBill home" className={cn('flex items-center rounded-lg p-1', className)}>
      <LogoImage />
    </Link>
  );
}
