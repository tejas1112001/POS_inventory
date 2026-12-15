import { privacy } from '@/content/legal';
import { usePageMeta } from '@/lib/usePageMeta';
import { LegalPage } from '@/components/layout/LegalPage';

export default function Privacy() {
  usePageMeta('/privacy');
  return <LegalPage doc={privacy} />;
}
