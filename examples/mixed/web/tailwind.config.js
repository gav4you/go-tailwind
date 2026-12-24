// The theme of the whole app: the pages that Go renders and the React form.

/** @type {import('tailwindcss').Config} */
export default {
  content: ['./src/**/*.{js,jsx,ts,tsx}'],
  theme: {
    extend: {
      colors: {
        brand: { 100: '#d3f1ec', 500: '#14968a', 600: '#0d7a71', 700: '#0c625b', 800: '#0d4f4a' },
      },
      borderRadius: { card: '1rem' },
      boxShadow: { card: '0 1px 2px rgb(15 23 42 / 0.08), 0 4px 16px rgb(15 23 42 / 0.06)' },
    },
  },
  plugins: [],
};
