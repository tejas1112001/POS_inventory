import { useState } from 'react';
import { ArrowRight, Check, CircleAlert, LogIn, X } from 'lucide-react';
import { benefits, categories, commissionTerms, commissionTiers, notYet, partnerFaqs, partnerHero, partnerSteps, productFeatures, retailerProblems } from '@/content/partners';
import { cn } from '@/lib/cn';
import { usePageMeta } from '@/lib/usePageMeta';
import { Button } from '@/components/ui/Button';
import { CheckList } from '@/components/ui/CheckList';
import { Container, Eyebrow, SectionTitle } from '@/components/ui/Heading';
import { IconTile } from '@/components/ui/IconTile';

function Hero() {
  return (
    <section className="bg-night surface-glow text-slate-200">
      <Container className="grid items-center gap-12 pt-14 pb-16 sm:pt-20 sm:pb-24 lg:grid-cols-[1.15fr_1fr]">
        <div>
          <Eyebrow dark>MintoBill partner program</Eyebrow>
          <h1 className="mt-4 text-[36px] leading-[1.06] font-extrabold tracking-[-0.035em] text-white sm:text-[52px]">{partnerHero.title}</h1>
          <p className="mt-5 max-w-[620px] text-lg leading-relaxed text-slate-300">{partnerHero.lead}</p>
          <CheckList items={partnerHero.points} tone="darkBrand" className="mt-6" />
          <div className="btn-row mt-8">
            <Button to="/partners/apply" size="lg">
              Become a partner
              <ArrowRight className="size-[18px]" aria-hidden="true" />
            </Button>
            <Button to="/partners/login" variant="ghost" size="lg">
              <LogIn className="size-[18px]" aria-hidden="true" />
              Partner login
            </Button>
          </div>
        </div>
        <ol aria-label="How the program works, in short" className="grid gap-3 sm:grid-cols-2">
          {partnerSteps.slice(0, 4).map((s, i) => (
            <li key={s.title} className="rounded-[20px] border border-slate-400/20 bg-white/[0.04] p-5">
              <div className="flex items-center gap-3">
                <span className="flex size-8 items-center justify-center rounded-full bg-brand text-sm font-extrabold text-white">{i + 1}</span>
                <s.icon className="size-5 text-brand-bright" strokeWidth={1.8} aria-hidden="true" />
              </div>
              <p className="mt-3 font-bold text-white">{s.title}</p>
              <p className="mt-1 text-[14px] leading-relaxed text-slate-300">{s.body}</p>
            </li>
          ))}
        </ol>
      </Container>
    </section>
  );
}

function Product() {
  return (
    <Container as="section" aria-labelledby="product-title" className="pt-20 pb-6">
      <div className="max-w-[760px]">
        <Eyebrow>What you introduce</Eyebrow>
        <SectionTitle className="mt-3">
          <span id="product-title">MintoBill: billing, stock and GST for Indian shops</span>
        </SectionTitle>
        <p className="mt-4 text-[17px] leading-relaxed text-body">
          A point of sale system that runs in the browser. Shop owners bill faster, always know their stock and keep GST right, with a
          14-day free trial and set-up help from our team.
        </p>
      </div>
      <ul className="mt-10 grid grid-cols-[repeat(auto-fit,minmax(min(100%,250px),1fr))] gap-4">
        {productFeatures.map((f) => (
          <li key={f.title} className="card-lift rounded-[20px] border border-line bg-white p-6">
            <IconTile icon={f.icon} />
            <h3 className="mt-4 text-lg font-bold text-ink">{f.title}</h3>
            <p className="mt-1.5 text-[15px] leading-relaxed text-body">{f.body}</p>
          </li>
        ))}
      </ul>
    </Container>
  );
}

function Categories() {
  const [pick, setPick] = useState(categories[0].key);
  const c = categories.find((x) => x.key === pick) ?? categories[0];
  return (
    <section aria-labelledby="cat-title" className="mt-20 bg-surface py-20">
      <Container>
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div className="max-w-[720px]">
            <Eyebrow>Who you can approach</Eyebrow>
            <SectionTitle className="mt-3">
              <span id="cat-title">Business categories MintoBill serves</span>
            </SectionTitle>
          </div>
          <p className="max-w-[420px] text-[15px] text-body">Pick a category to see the problems those shops face and how MintoBill solves them.</p>
        </div>

        <div className="mt-9 grid gap-6 lg:grid-cols-[1.2fr_1fr]">
          <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            {categories.map(({ key, name, short, icon: Icon, tint }) => {
              const on = key === pick;
              return (
                <li key={key}>
                  <button
                    type="button"
                    aria-pressed={on}
                    aria-controls="cat-detail"
                    onClick={() => setPick(key)}
                    className={cn(
                      'flex h-full min-h-[96px] w-full flex-col items-start gap-2.5 rounded-[18px] border p-4 text-left',
                      on ? 'border-ink bg-ink shadow-[0_12px_30px_rgba(18,59,69,.18)]' : 'card-lift border-line bg-white',
                    )}
                  >
                    <span className={cn('flex size-10 shrink-0 items-center justify-center rounded-xl', tint)}>
                      <Icon className="size-5" strokeWidth={1.8} aria-hidden="true" />
                    </span>
                    <span className={cn('text-[15px] leading-snug font-bold', on ? 'text-white' : 'text-ink')}>{name}</span>
                    <span className={cn('text-[13px]', on ? 'text-blue-300' : 'text-muted')}>{short}</span>
                  </button>
                </li>
              );
            })}
          </ul>

          <article id="cat-detail" aria-live="polite" className="rounded-3xl border border-line bg-white p-6 shadow-[0_24px_60px_rgba(18,59,69,.08)] sm:p-8 lg:sticky lg:top-28 lg:self-start">
            <div className="flex items-center gap-3.5">
              <span className={cn('flex size-12 items-center justify-center rounded-xl', c.tint)}>
                <c.icon className="size-6" strokeWidth={1.8} aria-hidden="true" />
              </span>
              <h3 className="text-2xl font-extrabold tracking-[-0.02em] text-ink">{c.name}</h3>
            </div>
            <h4 className="mt-6 text-sm font-bold tracking-[0.08em] text-muted uppercase">Common problems</h4>
            <CheckList items={c.problems} tone="muted" cross className="mt-3 gap-2.5" />
            <h4 className="mt-6 text-sm font-bold tracking-[0.08em] text-brand uppercase">How MintoBill helps</h4>
            <CheckList items={c.solutions} className="mt-3 gap-2.5" />
            {c.note && (
              <p className="mt-6 flex gap-2 rounded-xl bg-warn-soft p-3.5 text-sm text-warn-strong">
                <CircleAlert className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
                {c.note}
              </p>
            )}
          </article>
        </div>

        <p className="mt-8 flex max-w-[900px] gap-2.5 text-[15px] text-body">
          <CircleAlert className="mt-0.5 size-[18px] shrink-0 text-warn-strong" aria-hidden="true" />
          {notYet}
        </p>
      </Container>
    </section>
  );
}

function Problems() {
  return (
    <Container as="section" aria-labelledby="problems-title" className="pt-20">
      <div className="max-w-[760px]">
        <Eyebrow>Why owners say yes</Eyebrow>
        <SectionTitle className="mt-3">
          <span id="problems-title">Problems every retailer knows, solved</span>
        </SectionTitle>
      </div>
      <ul className="mt-9 grid gap-3 md:grid-cols-2">
        {retailerProblems.map((p) => (
          <li key={p.problem} className="grid gap-3 rounded-[20px] border border-line bg-white p-5 sm:grid-cols-2 sm:items-center">
            <p className="flex gap-2.5 text-[15px] text-muted">
              <X className="mt-0.5 size-[18px] shrink-0 text-red-600" strokeWidth={2.4} aria-hidden="true" />
              <span>{p.problem}</span>
            </p>
            <p className="flex gap-2.5 text-[15px] font-semibold text-ink">
              <Check className="mt-0.5 size-[18px] shrink-0 text-brand" strokeWidth={2.4} aria-hidden="true" />
              <span>{p.answer}</span>
            </p>
          </li>
        ))}
      </ul>
    </Container>
  );
}

function Benefits() {
  return (
    <Container as="section" aria-labelledby="benefits-title" className="pt-20">
      <div className="max-w-[760px]">
        <Eyebrow>For partners</Eyebrow>
        <SectionTitle className="mt-3">
          <span id="benefits-title">Benefits and earning opportunities</span>
        </SectionTitle>
        <p className="mt-4 text-[17px] leading-relaxed text-body">
          Earn a share of every subscription payment of the shops you refer, for their first 12 months. The more shops you bring, the higher
          your rate.
        </p>
      </div>
      <ul aria-label="Commission levels" className="mt-10 grid grid-cols-[repeat(auto-fit,minmax(min(100%,220px),1fr))] gap-4">
        {commissionTiers.map((t) => (
          <li key={t.name} className="rounded-[20px] border border-line bg-white p-6 text-center">
            <p className="text-sm font-bold tracking-[0.1em] text-brand uppercase">{t.name}</p>
            <p className="mt-2 text-[40px] leading-none font-extrabold tracking-[-0.02em] text-ink">{t.percent}%</p>
            <p className="mt-2 text-[15px] text-body">{t.from}</p>
          </li>
        ))}
      </ul>
      <div className="mt-6 rounded-[20px] border border-line bg-surface p-6">
        <CheckList items={commissionTerms} />
      </div>
      <ul className="mt-10 grid grid-cols-[repeat(auto-fit,minmax(min(100%,300px),1fr))] gap-4">
        {benefits.map((b) => (
          <li key={b.title} className="card-lift rounded-[20px] border border-line bg-white p-6">
            <IconTile icon={b.icon} tone="ok" />
            <h3 className="mt-4 text-lg font-bold text-ink">{b.title}</h3>
            <p className="mt-1.5 text-[15px] leading-relaxed text-body">{b.body}</p>
          </li>
        ))}
      </ul>
    </Container>
  );
}

function Steps() {
  return (
    <Container as="section" aria-labelledby="steps-title" className="pt-20">
      <SectionTitle>
        <span id="steps-title">How the referral program works</span>
      </SectionTitle>
      <ol className="mt-9 grid grid-cols-[repeat(auto-fit,minmax(min(100%,200px),1fr))] gap-4">
        {partnerSteps.map((s, i) => (
          <li key={s.title} className="rounded-[20px] border border-line bg-white p-5">
            <div className="flex items-center gap-3">
              <span className="flex size-9 items-center justify-center rounded-full bg-brand font-extrabold text-white">{i + 1}</span>
              <s.icon className="size-5 text-brand" strokeWidth={1.8} aria-hidden="true" />
            </div>
            <h3 className="mt-3.5 mb-1 text-lg font-bold text-ink">{s.title}</h3>
            <p className="text-[15px] leading-relaxed text-body">{s.body}</p>
          </li>
        ))}
      </ol>
    </Container>
  );
}

function Faqs() {
  return (
    <Container as="section" aria-labelledby="faq-title" width="max-w-[1000px]" className="pt-20">
      <SectionTitle>
        <span id="faq-title">Questions partners ask</span>
      </SectionTitle>
      <div className="mt-8 divide-y divide-line rounded-3xl border border-line bg-white">
        {partnerFaqs.map(([q, a]) => (
          <details key={q} className="group px-5 py-1 sm:px-7">
            <summary className="flex min-h-14 list-none items-center justify-between gap-4 py-3 text-[17px] font-bold text-ink [&::-webkit-details-marker]:hidden">
              {q}
              <span aria-hidden="true" className="text-2xl leading-none text-brand transition-transform group-open:rotate-45">
                +
              </span>
            </summary>
            <p className="pb-5 text-[15px] leading-relaxed text-body">{a}</p>
          </details>
        ))}
      </div>
    </Container>
  );
}

function ApplyBand() {
  return (
    <Container as="section" aria-labelledby="apply-title" className="pt-20 pb-24">
      <div className="bg-night surface-glow flex flex-wrap items-center justify-between gap-7 rounded-[28px] px-5 py-10 sm:px-12 sm:py-14">
        <div className="max-w-[600px]">
          <h2 id="apply-title" className="text-[30px] leading-[1.1] font-extrabold tracking-[-0.03em] text-white sm:text-[38px]">
            Ready to earn with MintoBill?
          </h2>
          <p className="mt-3 text-[17px] leading-relaxed text-slate-300">Apply in two minutes. Our team reviews every application and gets back to you.</p>
        </div>
        <div className="btn-row max-sm:w-full">
          <Button to="/partners/apply" size="lg">
            Apply now
            <ArrowRight className="size-[18px]" aria-hidden="true" />
          </Button>
          <Button to="/partners/login" variant="ghost" size="lg">
            Partner login
          </Button>
        </div>
      </div>
    </Container>
  );
}

export default function Partners() {
  usePageMeta('/partners');
  return (
    <>
      <Hero />
      <Product />
      <Categories />
      <Problems />
      <Benefits />
      <Steps />
      <Faqs />
      <ApplyBand />
    </>
  );
}
