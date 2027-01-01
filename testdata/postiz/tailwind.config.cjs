// Postiz's config as its app has it: the resolved one, with its plugins. tailwindcss-rtl is
// the version that Postiz installs, 0.9.0. go4wind has 1.0.0 in Go, so it reads this one.
module.exports = {
  ...require('../postiz-resolved-config.json'),
  plugins: [
    require('tailwind-scrollbar'),
    require('tailwindcss-rtl'),
    // Postiz has this one in the config itself
    ({ addVariant }) => {
      addVariant('child', '& > *')
      addVariant('child-hover', '& > *:hover')
    },
  ],
}
