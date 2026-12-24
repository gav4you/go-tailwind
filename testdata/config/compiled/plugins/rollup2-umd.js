(function (global, factory) {
  typeof exports === 'object' && typeof module !== 'undefined' ? factory(exports, require('tailwindcss/plugin'), require('tailwindcss/colors'), require('tailwindcss/defaultTheme')) :
  typeof define === 'function' && define.amd ? define(['exports', 'tailwindcss/plugin', 'tailwindcss/colors', 'tailwindcss/defaultTheme'], factory) :
  (global = typeof globalThis !== 'undefined' ? globalThis : global || self, factory(global.Made = {}, global.tailwindcss_plugin, global.tailwindcss_colors, global.tailwindcss_defaultTheme));
})(this, (function (exports, plugin, colors, theme) { 'use strict';

  function _interopDefaultLegacy (e) { return e && typeof e === 'object' && 'default' in e ? e : { 'default': e }; }

  function _interopNamespace(e) {
    if (e && e.__esModule) return e;
    var n = Object.create(null);
    if (e) {
      Object.keys(e).forEach(function (k) {
        if (k !== 'default') {
          var d = Object.getOwnPropertyDescriptor(e, k);
          Object.defineProperty(n, k, d.get ? d : {
            enumerable: true,
            get: function () { return e[k]; }
          });
        }
      });
    }
    n["default"] = e;
    return Object.freeze(n);
  }

  var plugin__default = /*#__PURE__*/_interopDefaultLegacy(plugin);
  var colors__default = /*#__PURE__*/_interopDefaultLegacy(colors);
  var theme__namespace = /*#__PURE__*/_interopNamespace(theme);

  const mix = (hex, share) => {
      const parts = hex.replace(/^#/, '').match(/../g) ?? [];
      const [r = 0, g = 0, b = 0] = parts.map((part) => Math.round(parseInt(part, 16) * (1 - share) + 255 * share));
      return `rgb(${r} ${g} ${b})`;
  };
  function makeShades(colors, ...more) {
      const [share = 0.5] = more;
      return Object.fromEntries(Object.entries(colors).map(([name, color]) => [name, { color, light: mix(color, share) }]));
  }
  function darkest(colors) {
      let found;
      let sum = Infinity;
      for (const key in colors) {
          const total = (colors[key].match(/[\da-f]{2}/gi) || []).reduce((all, part) => all + parseInt(part, 16), 0);
          if (total < sum)
              [found, sum] = [key, total];
      }
      return found;
  }

  const small = '1px';
  const large = `${2 ** 3}px`;
  const sizes = new Map([
      ['small', small],
      ['large', large],
  ]);
  function names() {
      return Array.prototype.slice.call(sizes.keys()).concat(Array.from(sizes.keys()));
  }
  const list = [...sizes.entries()].map(([key, value]) => `${key}: ${value}`);

  const name = 'ribbon';
  exports.uses = 0;
  exports.Side = void 0;
  (function (Side) {
      Side["Top"] = "top";
      Side["Bottom"] = "bottom";
  })(exports.Side || (exports.Side = {}));
  const defaults = { prefix: 'ribbon', sides: [exports.Side.Top, exports.Side.Bottom], colors: { info: colors__default["default"].sky[500], alarm: colors.red[600] } };
  /** A stripe at one side of a box. */
  const ribbon = plugin__default["default"].withOptions((options = {}) => ({ addComponents, addUtilities, matchUtilities, addVariant, theme: get, e }) => {
      exports.uses++;
      const { prefix, sides, ...rest } = { ...defaults, ...options };
      const small = options.size?.small ?? '2px';
      const all = {};
      for (const side of sides) {
          all[`.${prefix}-${side}`] = { [`border-${side}-width`]: small, [`border-${side}-style`]: 'solid' };
      }
      addComponents(all);
      for (const [name, { color, light }] of Object.entries(makeShades({ ...rest.colors, ...options.colors }))) {
          addUtilities({ [`.${(e ?? String)(`${prefix}-${name}`)}`]: { borderColor: color, '&:hover': { borderColor: light } } });
      }
      matchUtilities({ [`${prefix}-gap`]: (value) => ({ gap: value, padding: get('ribbon.padding', '1px') }) }, { values: { ...theme__namespace.spacing, none: '0' }, type: ['length', 'any'] });
      addVariant('sided', sides.map((side) => `&[data-side="${side}"]`));
  }, (options) => ({
      theme: {
          ribbon: { padding: options?.size?.large ?? '4px' },
          extend: { spacing: { ribbon: '0.3rem' }, colors: ({ colors }) => ({ ribbon: colors.red[500] }) },
      },
  }));

  exports.darkest = darkest;
  exports["default"] = ribbon;
  exports.large = large;
  exports.list = list;
  exports.name = name;
  exports.names = names;
  exports.shades = makeShades;
  exports.sizes = sizes;
  exports.small = small;

  Object.defineProperty(exports, '__esModule', { value: true });

}));
