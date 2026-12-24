/* A component without types, with styled-components style tagged templates. */
const Item = tw.a`block whitespace-nowrap px-4 py-2 ${(p) => p.$active && `bg-slate-200`}`;

export default ({ items, className = '' }) => (
  <div className={['absolute right-0 z-10', className].join(' ')} style={{ maxHeight: '50vh' }}>
    {items.map(i => <Item $active={i.on} className={i.on ? "font-semibold" : undefined}>{i.label}</Item>)}
    <hr className='my-1 border-t'/>
  </div>
);
