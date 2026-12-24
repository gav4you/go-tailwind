"use strict";Object.defineProperty(exports, "__esModule", {value: true}); function _interopRequireWildcard(obj) { if (obj && obj.__esModule) { return obj; } else { var newObj = {}; if (obj != null) { for (var key in obj) { if (Object.prototype.hasOwnProperty.call(obj, key)) { newObj[key] = obj[key]; } } } newObj.default = obj; return newObj; } } function _interopRequireDefault(obj) { return obj && obj.__esModule ? obj : { default: obj }; } function _createStarExport(obj) { Object.keys(obj) .filter((key) => key !== "default" && key !== "__esModule") .forEach((key) => { if (exports.hasOwnProperty(key)) { return; } Object.defineProperty(exports, key, {enumerable: true, configurable: true, get: () => obj[key]}); }); } function _nullishCoalesce(lhs, rhsFn) { if (lhs != null) { return lhs; } else { return rhsFn(); } } function _optionalChain(ops) { let lastAccessLHS = undefined; let value = ops[0]; let i = 1; while (i < ops.length) { const op = ops[i]; const fn = ops[i + 1]; i += 2; if ((op === 'optionalAccess' || op === 'optionalCall') && value == null) { return undefined; } if (op === 'access' || op === 'optionalAccess') { lastAccessLHS = value; value = fn(value); } else if (op === 'call' || op === 'optionalCall') { value = fn((...args) => value.call(lastAccessLHS, ...args)); lastAccessLHS = undefined; } } return value; }var _plugin = require('tailwindcss/plugin'); var _plugin2 = _interopRequireDefault(_plugin);
var _colors = require('tailwindcss/colors'); var _colors2 = _interopRequireDefault(_colors);
var _defaultTheme = require('tailwindcss/defaultTheme'); var theme = _interopRequireWildcard(_defaultTheme);

var _shades = require('./shades'); var _shades2 = _interopRequireDefault(_shades);

exports.darkest = _shades.darkest; exports.shades = _shades2.default;
var _sizes = require('./sizes'); _createStarExport(_sizes);
 const name = 'ribbon'; exports.name = name
 let uses = 0; exports.uses = uses








var Side; (function (Side) {
  const Top = 'top'; Side["Top"] = Top;
  const Bottom = 'bottom'; Side["Bottom"] = Bottom;
})(Side || (exports.Side = Side = {}));

const defaults = { prefix: 'ribbon', sides: [Side.Top, Side.Bottom], colors: { info: _colors2.default.sky[500], alarm: _colors.red[600] } }

/** A stripe at one side of a box. */
const ribbon = _plugin2.default.withOptions(
  (options = {}) =>
    ({ addComponents, addUtilities, matchUtilities, addVariant, theme: get, e }) => {
      exports.uses++
      const { prefix, sides, ...rest } = { ...defaults, ...options }
      const small = _nullishCoalesce(_optionalChain([options, 'access', _ => _.size, 'optionalAccess', _2 => _2.small]), () => ( '2px'))
      const all = {}
      for (const side of sides) {
        all[`.${prefix}-${side}`] = { [`border-${side}-width`]: small, [`border-${side}-style`]: 'solid' }
      }
      addComponents(all)
      for (const [name, { color, light }] of Object.entries(_shades2.default.call(void 0, { ...rest.colors, ...options.colors }))) {
        addUtilities({ [`.${(_nullishCoalesce(e, () => ( String)))(`${prefix}-${name}`)}`]: { borderColor: color, '&:hover': { borderColor: light } } })
      }
      matchUtilities(
        { [`${prefix}-gap`]: (value) => ({ gap: value, padding: get('ribbon.padding', '1px') }) },
        { values: { ...theme.spacing, none: '0' }, type: ['length', 'any']  },
      )
      addVariant('sided', sides.map((side) => `&[data-side="${side}"]`))
    },
  (options) => ({
    theme: {
      ribbon: { padding: _nullishCoalesce(_optionalChain([options, 'optionalAccess', _3 => _3.size, 'optionalAccess', _4 => _4.large]), () => ( '4px')) },
      extend: { spacing: { ribbon: '0.3rem' }, colors: ({ colors }) => ({ ribbon: colors.red[500] }) },
    },
  }),
)


exports. default = ribbon
