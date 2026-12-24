"use strict";
var __createBinding = (this && this.__createBinding) || (Object.create ? (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() { return m[k]; } };
    }
    Object.defineProperty(o, k2, desc);
}) : (function(o, m, k, k2) {
    if (k2 === undefined) k2 = k;
    o[k2] = m[k];
}));
var __setModuleDefault = (this && this.__setModuleDefault) || (Object.create ? (function(o, v) {
    Object.defineProperty(o, "default", { enumerable: true, value: v });
}) : function(o, v) {
    o["default"] = v;
});
var __importStar = (this && this.__importStar) || (function () {
    var ownKeys = function(o) {
        ownKeys = Object.getOwnPropertyNames || function (o) {
            var ar = [];
            for (var k in o) if (Object.prototype.hasOwnProperty.call(o, k)) ar[ar.length] = k;
            return ar;
        };
        return ownKeys(o);
    };
    return function (mod) {
        if (mod && mod.__esModule) return mod;
        var result = {};
        if (mod != null) for (var k = ownKeys(mod), i = 0; i < k.length; i++) if (k[i] !== "default") __createBinding(result, mod, k[i]);
        __setModuleDefault(result, mod);
        return result;
    };
})();
var __exportStar = (this && this.__exportStar) || function(m, exports) {
    for (var p in m) if (p !== "default" && !Object.prototype.hasOwnProperty.call(exports, p)) __createBinding(exports, m, p);
};
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
exports.Side = exports.uses = exports.name = exports.shades = exports.darkest = void 0;
const plugin_1 = __importDefault(require("tailwindcss/plugin"));
const colors_1 = __importStar(require("tailwindcss/colors"));
const theme = __importStar(require("tailwindcss/defaultTheme"));
const shades_1 = __importStar(require("./shades"));
exports.shades = shades_1.default;
Object.defineProperty(exports, "darkest", { enumerable: true, get: function () { return shades_1.darkest; } });
__exportStar(require("./sizes"), exports);
exports.name = 'ribbon';
exports.uses = 0;
var Side;
(function (Side) {
    Side["Top"] = "top";
    Side["Bottom"] = "bottom";
})(Side || (exports.Side = Side = {}));
const defaults = { prefix: 'ribbon', sides: [Side.Top, Side.Bottom], colors: { info: colors_1.default.sky[500], alarm: colors_1.red[600] } };
/** A stripe at one side of a box. */
const ribbon = plugin_1.default.withOptions((options = {}) => ({ addComponents, addUtilities, matchUtilities, addVariant, theme: get, e }) => {
    exports.uses++;
    const { prefix, sides, ...rest } = { ...defaults, ...options };
    const small = options.size?.small ?? '2px';
    const all = {};
    for (const side of sides) {
        all[`.${prefix}-${side}`] = { [`border-${side}-width`]: small, [`border-${side}-style`]: 'solid' };
    }
    addComponents(all);
    for (const [name, { color, light }] of Object.entries((0, shades_1.default)({ ...rest.colors, ...options.colors }))) {
        addUtilities({ [`.${(e ?? String)(`${prefix}-${name}`)}`]: { borderColor: color, '&:hover': { borderColor: light } } });
    }
    matchUtilities({ [`${prefix}-gap`]: (value) => ({ gap: value, padding: get('ribbon.padding', '1px') }) }, { values: { ...theme.spacing, none: '0' }, type: ['length', 'any'] });
    addVariant('sided', sides.map((side) => `&[data-side="${side}"]`));
}, (options) => ({
    theme: {
        ribbon: { padding: options?.size?.large ?? '4px' },
        extend: { spacing: { ribbon: '0.3rem' }, colors: ({ colors }) => ({ ribbon: colors.red[500] }) },
    },
}));
exports.default = ribbon;
