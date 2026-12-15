import { ArrowRight, Mail, Phone } from 'lucide-react';
import { Link } from 'react-router-dom';
import { contact } from '@/content/site';
import { updated } from '@/content/legal';
import { PageHero } from '@/components/layout/PageHero';
import { Container } from '@/components/ui/Heading';

const h2 = 'text-[22px] leading-snug font-bold tracking-[-0.02em] text-ink sm:text-2xl';
const copy = 'mt-3 text-base leading-relaxed text-body';
const link = 'inline-flex min-h-10 items-center gap-2 font-semibold text-brand-strong underline-offset-2 hover:text-brand hover:underline';

/** Terms and privacy pages: numbered sections from src/content/legal.js. */
export function LegalPage({ doc }) {
  const contactNo = doc.sections.length + 1;
  return (
    <>
      <PageHero title={doc.title} lead={doc.lead} />
      <Container className="grid gap-12 py-12 sm:py-16 lg:grid-cols-[260px_minmax(0,760px)] lg:gap-16">
        <nav aria-label="On this page" className="hidden lg:block">
          <div className="sticky top-24">
            <p className="mb-2 text-[13px] font-bold tracking-[0.08em] text-ink uppercase">On this page</p>
            <ol className="border-l border-line">
              {[...doc.sections, { id: 'contact-us', title: 'Contact us' }].map((s) => (
                <li key={s.id}>
                  <a href={`#${s.id}`} className="block py-1.5 pl-4 text-[15px] text-body transition-colors hover:text-brand-strong">
                    {s.title}
                  </a>
                </li>
              ))}
            </ol>
          </div>
        </nav>

        <div className="min-w-0">
          <p className="text-sm text-muted">Last updated: {updated}</p>
          {doc.sections.map((s, i) => (
            <section key={s.id} id={s.id} className="mt-9">
              <h2 className={h2}>{i + 1}. {s.title}</h2>
              {s.text?.map((t) => <p key={t} className={copy}>{t}</p>)}
              {s.list && (
                <ul className="mt-3 list-disc space-y-2 pl-5 text-base leading-relaxed text-body marker:text-brand">
                  {s.list.map((t) => <li key={t}>{t}</li>)}
                </ul>
              )}
              {s.after?.map((t) => <p key={t} className={copy}>{t}</p>)}
            </section>
          ))}

          <section id="contact-us" className="mt-9 rounded-[20px] border border-line bg-white p-5 sm:p-7">
            <h2 className={h2}>{contactNo}. Contact us</h2>
            <p className={copy}>{doc.contactText}</p>
            <div className="mt-3 flex flex-wrap gap-x-7 gap-y-1">
              <a href={`mailto:${contact.email}`} className={link}>
                <Mail className="size-[18px]" aria-hidden="true" />
                {contact.email}
              </a>
              <a href={`tel:+91${contact.phone}`} className={link}>
                <Phone className="size-[18px]" aria-hidden="true" />
                +91 {contact.phone}
              </a>
            </div>
            <p className="mt-1 text-[15px] text-muted">Support: {contact.support}</p>
            <p className="text-[15px] text-muted">MintoBill, {contact.city}, India</p>
          </section>

          <Link to={doc.other.to} className={`${link} mt-6`}>
            {doc.other.label}
            <ArrowRight className="size-[18px]" aria-hidden="true" />
          </Link>
        </div>
      </Container>
    </>
  );
}
