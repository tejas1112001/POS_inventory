import { terms } from '@/content/legal';
import { usePageMeta } from '@/lib/usePageMeta';
import { LegalPage } from '@/components/layout/LegalPage';

export default function Terms() {
  usePageMeta('/terms');
  return <LegalPage doc={terms} />;
}
