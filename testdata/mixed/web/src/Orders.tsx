import { useState, type ReactNode } from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import clsx from 'clsx';

const button = cva('inline-flex items-center justify-center rounded-md font-medium transition-colors focus-visible:ring-2', {
  variants: {
    intent: { primary: ['bg-emerald-600', 'text-white', 'hover:bg-emerald-500'], ghost: 'bg-transparent hover:bg-slate-100/80' },
    size: { sm: 'h-8 px-3 text-xs', lg: "h-11 px-8 text-[0.9375rem]/6" },
  },
  compoundVariants: [{ intent: 'primary', size: 'lg', class: 'shadow-[0_1px_2px_rgb(0_0_0/0.2)]' }],
});

type Props = VariantProps<typeof button> & { rows: Row[]; open?: boolean; children: ReactNode };

export function Orders<T extends Row>({ rows, open = false, intent, children }: Props) {
  const [at, setAt] = useState<number>(0);
  const width = open ? 'w-full' : 'w-1/2';
  return (
    <section className={`${width} mt-4 space-y-2 ${at > 0 ? 'opacity-100' : "opacity-60"} -mx-2`}>
      <button className={button({ intent, className: '!mb-0' })} onClick={() => setAt(at + 1)}>{children}</button>
      <ul className={clsx('divide-y', { 'pointer-events-none': !open, 'md:columns-2': rows.length > 10 })} data-state={open ? 'open' : 'closed'}>
        {rows.map((r) => (
          <li key={r.id} className="group flex data-[state=open]:rotate-180 [&>svg]:size-4 before:content-['→'] before:mr-1.5">
            {r.late && <span className="ml-auto bg-[url('/img/late.png')] group-hover:underline">Late</span>}
          </li>
        ))}
      </ul>
    </section>
  );
}
