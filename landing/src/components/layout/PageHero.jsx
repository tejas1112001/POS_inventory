import { Container } from '@/components/ui/Heading';

/** Dark title band at the top of every inner page. */
export function PageHero({ title, lead }) {
  return (
    <section className="bg-night surface-glow text-slate-200">
      <Container className="pt-14 pb-16 sm:pt-16 sm:pb-[72px]">
        <div className="max-w-[860px]">
          <h1 className="text-[34px] leading-[1.08] font-extrabold tracking-[-0.03em] text-white sm:text-[46px]">
            {title}
          </h1>
          <p className="mt-4 max-w-[680px] text-lg leading-relaxed text-slate-300">{lead}</p>
        </div>
      </Container>
    </section>
  );
}
