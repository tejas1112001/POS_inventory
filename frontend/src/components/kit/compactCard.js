// Phone layout of StatCard and MetricCard when two of them share a row: the
// small icon sits beside the label, and the value and hint use the full
// width below. From sm up the cards look as usual.
export const compactCard = {
  box: 'max-sm:grid max-sm:grid-cols-[auto_minmax(0,1fr)] max-sm:content-start max-sm:gap-x-2.5 max-sm:gap-y-1.5 max-sm:p-3',
  body: 'max-sm:contents',
  label: 'max-sm:line-clamp-2 max-sm:whitespace-normal max-sm:leading-tight',
  value: 'max-sm:col-span-2 max-sm:mt-0 max-sm:text-[length:clamp(15px,5vw,18px)]',
  hint: 'max-sm:col-span-2 max-sm:mt-0 max-sm:whitespace-normal',
};
