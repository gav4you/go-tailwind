import { useState } from 'react';

const step = 'size-9 rounded-lg border border-slate-300 text-lg hover:border-brand-500 hover:text-brand-600 disabled:opacity-40';

export function NewOrder() {
  const [quantity, setQuantity] = useState(1);
  const [error, setError] = useState('');

  async function submit(event) {
    event.preventDefault();
    const response = await fetch('/api/orders', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ item: event.target.item.value.trim(), quantity }),
    });
    if (response.ok) location.reload(); // Go renders the new row
    else setError(await response.text());
  }

  return (
    <form onSubmit={submit} className="rounded-card bg-white p-6 shadow-card">
      <h2 className="font-semibold">New order</h2>
      <p className="mt-1 text-sm text-slate-500">Rendered by React</p>
      <label className="mt-4 block text-sm font-medium">
        Item
        <input
          name="item"
          className={`mt-1 w-full rounded-lg border px-3 py-2 font-normal outline-none focus:ring-2 focus:ring-brand-500/40 ${error ? 'border-red-500' : 'border-slate-300 focus:border-brand-500'}`}
        />
      </label>
      {error && <p role="alert" className="mt-1 text-sm text-red-600">{error}</p>}
      <div className="mt-4 flex items-center gap-3">
        <button type="button" aria-label="One less" className={step} disabled={quantity === 1} onClick={() => setQuantity(quantity - 1)}>−</button>
        <output className="w-8 text-center tabular-nums">{quantity}</output>
        <button type="button" aria-label="One more" className={step} onClick={() => setQuantity(quantity + 1)}>+</button>
      </div>
      <button className="mt-6 w-full rounded-lg bg-brand-600 px-4 py-2 font-medium text-white hover:bg-brand-700 focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2">
        Add order
      </button>
    </form>
  );
}
