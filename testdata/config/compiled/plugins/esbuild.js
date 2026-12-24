var __create = Object.create;
var __defProp = Object.defineProperty;
var __getOwnPropDesc = Object.getOwnPropertyDescriptor;
var __getOwnPropNames = Object.getOwnPropertyNames;
var __getProtoOf = Object.getPrototypeOf;
var __hasOwnProp = Object.prototype.hasOwnProperty;
var __export = (target, all) => {
  for (var name2 in all)
    __defProp(target, name2, { get: all[name2], enumerable: true });
};
var __copyProps = (to, from, except, desc) => {
  if (from && typeof from === "object" || typeof from === "function") {
    for (let key of __getOwnPropNames(from))
      if (!__hasOwnProp.call(to, key) && key !== except)
        __defProp(to, key, { get: () => from[key], enumerable: !(desc = __getOwnPropDesc(from, key)) || desc.enumerable });
  }
  return to;
};
var __toESM = (mod, isNodeMode, target) => (target = mod != null ? __create(__getProtoOf(mod)) : {}, __copyProps(
  // If the importer is in node compatibility mode or this is not an ESM
  // file that has been converted to a CommonJS file using a Babel-
  // compatible transform (i.e. "__esModule" has not been set), then set
  // "default" to the CommonJS "module.exports" for node compatibility.
  isNodeMode || !mod || !mod.__esModule ? __defProp(target, "default", { value: mod, enumerable: true }) : target,
  mod
));
var __toCommonJS = (mod) => __copyProps(__defProp({}, "__esModule", { value: true }), mod);

// src/ribbon.ts
var ribbon_exports = {};
__export(ribbon_exports, {
  Side: () => Side,
  darkest: () => darkest,
  default: () => ribbon_default,
  large: () => large,
  list: () => list,
  name: () => name,
  names: () => names,
  shades: () => makeShades,
  sizes: () => sizes,
  small: () => small,
  uses: () => uses
});
module.exports = __toCommonJS(ribbon_exports);
var import_plugin = __toESM(require("tailwindcss/plugin"));
var import_colors = __toESM(require("tailwindcss/colors"));
var theme = __toESM(require("tailwindcss/defaultTheme"));

// src/shades.ts
var mix = (hex, share) => {
  const parts = hex.replace(/^#/, "").match(/../g) ?? [];
  const [r = 0, g = 0, b = 0] = parts.map((part) => Math.round(parseInt(part, 16) * (1 - share) + 255 * share));
  return `rgb(${r} ${g} ${b})`;
};
function makeShades(colors2, ...more) {
  const [share = 0.5] = more;
  return Object.fromEntries(Object.entries(colors2).map(([name2, color]) => [name2, { color, light: mix(color, share) }]));
}
function darkest(colors2) {
  let found;
  let sum = Infinity;
  for (const key in colors2) {
    const total = (colors2[key].match(/[\da-f]{2}/gi) || []).reduce((all, part) => all + parseInt(part, 16), 0);
    if (total < sum) [found, sum] = [key, total];
  }
  return found;
}

// src/sizes.ts
var small = "1px";
var large = `${2 ** 3}px`;
var sizes = /* @__PURE__ */ new Map([
  ["small", small],
  ["large", large]
]);
function names() {
  return Array.prototype.slice.call(sizes.keys()).concat(Array.from(sizes.keys()));
}
var list = [...sizes.entries()].map(([key, value]) => `${key}: ${value}`);

// src/ribbon.ts
var name = "ribbon";
var uses = 0;
var Side = /* @__PURE__ */ ((Side2) => {
  Side2["Top"] = "top";
  Side2["Bottom"] = "bottom";
  return Side2;
})(Side || {});
var defaults = { prefix: "ribbon", sides: ["top" /* Top */, "bottom" /* Bottom */], colors: { info: import_colors.default.sky[500], alarm: import_colors.red[600] } };
var ribbon = import_plugin.default.withOptions(
  (options = {}) => ({ addComponents, addUtilities, matchUtilities, addVariant, theme: get, e }) => {
    uses++;
    const { prefix, sides, ...rest } = { ...defaults, ...options };
    const small2 = options.size?.small ?? "2px";
    const all = {};
    for (const side of sides) {
      all[`.${prefix}-${side}`] = { [`border-${side}-width`]: small2, [`border-${side}-style`]: "solid" };
    }
    addComponents(all);
    for (const [name2, { color, light }] of Object.entries(makeShades({ ...rest.colors, ...options.colors }))) {
      addUtilities({ [`.${(e ?? String)(`${prefix}-${name2}`)}`]: { borderColor: color, "&:hover": { borderColor: light } } });
    }
    matchUtilities(
      { [`${prefix}-gap`]: (value) => ({ gap: value, padding: get("ribbon.padding", "1px") }) },
      { values: { ...theme.spacing, none: "0" }, type: ["length", "any"] }
    );
    addVariant("sided", sides.map((side) => `&[data-side="${side}"]`));
  },
  (options) => ({
    theme: {
      ribbon: { padding: options?.size?.large ?? "4px" },
      extend: { spacing: { ribbon: "0.3rem" }, colors: ({ colors: colors2 }) => ({ ribbon: colors2.red[500] }) }
    }
  })
);
var ribbon_default = ribbon;
// Annotate the CommonJS export names for ESM import in node:
0 && (module.exports = {
  Side,
  darkest,
  large,
  list,
  name,
  names,
  shades,
  sizes,
  small,
  uses
});
