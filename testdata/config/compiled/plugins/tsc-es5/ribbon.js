"use strict";
var __assign = (this && this.__assign) || function () {
    __assign = Object.assign || function(t) {
        for (var s, i = 1, n = arguments.length; i < n; i++) {
            s = arguments[i];
            for (var p in s) if (Object.prototype.hasOwnProperty.call(s, p))
                t[p] = s[p];
        }
        return t;
    };
    return __assign.apply(this, arguments);
};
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
var __rest = (this && this.__rest) || function (s, e) {
    var t = {};
    for (var p in s) if (Object.prototype.hasOwnProperty.call(s, p) && e.indexOf(p) < 0)
        t[p] = s[p];
    if (s != null && typeof Object.getOwnPropertySymbols === "function")
        for (var i = 0, p = Object.getOwnPropertySymbols(s); i < p.length; i++) {
            if (e.indexOf(p[i]) < 0 && Object.prototype.propertyIsEnumerable.call(s, p[i]))
                t[p[i]] = s[p[i]];
        }
    return t;
};
var __values = (this && this.__values) || function(o) {
    var s = typeof Symbol === "function" && Symbol.iterator, m = s && o[s], i = 0;
    if (m) return m.call(o);
    if (o && typeof o.length === "number") return {
        next: function () {
            if (o && i >= o.length) o = void 0;
            return { value: o && o[i++], done: !o };
        }
    };
    throw new TypeError(s ? "Object is not iterable." : "Symbol.iterator is not defined.");
};
var __read = (this && this.__read) || function (o, n) {
    var m = typeof Symbol === "function" && o[Symbol.iterator];
    if (!m) return o;
    var i = m.call(o), r, ar = [], e;
    try {
        while ((n === void 0 || n-- > 0) && !(r = i.next()).done) ar.push(r.value);
    }
    catch (error) { e = { error: error }; }
    finally {
        try {
            if (r && !r.done && (m = i["return"])) m.call(i);
        }
        finally { if (e) throw e.error; }
    }
    return ar;
};
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
exports.Side = exports.uses = exports.name = exports.shades = exports.darkest = void 0;
var plugin_1 = __importDefault(require("tailwindcss/plugin"));
var colors_1 = __importStar(require("tailwindcss/colors"));
var theme = __importStar(require("tailwindcss/defaultTheme"));
var shades_1 = __importStar(require("./shades"));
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
var defaults = { prefix: 'ribbon', sides: [Side.Top, Side.Bottom], colors: { info: colors_1.default.sky[500], alarm: colors_1.red[600] } };
/** A stripe at one side of a box. */
var ribbon = plugin_1.default.withOptions(function (options) {
    if (options === void 0) { options = {}; }
    return function (_a) {
        var e_1, _b, _c, e_2, _d, _e, _f;
        var _g, _h;
        var addComponents = _a.addComponents, addUtilities = _a.addUtilities, matchUtilities = _a.matchUtilities, addVariant = _a.addVariant, get = _a.theme, e = _a.e;
        exports.uses++;
        var _j = __assign(__assign({}, defaults), options), prefix = _j.prefix, sides = _j.sides, rest = __rest(_j, ["prefix", "sides"]);
        var small = (_h = (_g = options.size) === null || _g === void 0 ? void 0 : _g.small) !== null && _h !== void 0 ? _h : '2px';
        var all = {};
        try {
            for (var sides_1 = __values(sides), sides_1_1 = sides_1.next(); !sides_1_1.done; sides_1_1 = sides_1.next()) {
                var side = sides_1_1.value;
                all[".".concat(prefix, "-").concat(side)] = (_c = {}, _c["border-".concat(side, "-width")] = small, _c["border-".concat(side, "-style")] = 'solid', _c);
            }
        }
        catch (e_1_1) { e_1 = { error: e_1_1 }; }
        finally {
            try {
                if (sides_1_1 && !sides_1_1.done && (_b = sides_1.return)) _b.call(sides_1);
            }
            finally { if (e_1) throw e_1.error; }
        }
        addComponents(all);
        try {
            for (var _k = __values(Object.entries((0, shades_1.default)(__assign(__assign({}, rest.colors), options.colors)))), _l = _k.next(); !_l.done; _l = _k.next()) {
                var _m = __read(_l.value, 2), name_1 = _m[0], _o = _m[1], color = _o.color, light = _o.light;
                addUtilities((_e = {}, _e[".".concat((e !== null && e !== void 0 ? e : String)("".concat(prefix, "-").concat(name_1)))] = { borderColor: color, '&:hover': { borderColor: light } }, _e));
            }
        }
        catch (e_2_1) { e_2 = { error: e_2_1 }; }
        finally {
            try {
                if (_l && !_l.done && (_d = _k.return)) _d.call(_k);
            }
            finally { if (e_2) throw e_2.error; }
        }
        matchUtilities((_f = {}, _f["".concat(prefix, "-gap")] = function (value) { return ({ gap: value, padding: get('ribbon.padding', '1px') }); }, _f), { values: __assign(__assign({}, theme.spacing), { none: '0' }), type: ['length', 'any'] });
        addVariant('sided', sides.map(function (side) { return "&[data-side=\"".concat(side, "\"]"); }));
    };
}, function (options) {
    var _a, _b;
    return ({
        theme: {
            ribbon: { padding: (_b = (_a = options === null || options === void 0 ? void 0 : options.size) === null || _a === void 0 ? void 0 : _a.large) !== null && _b !== void 0 ? _b : '4px' },
            extend: { spacing: { ribbon: '0.3rem' }, colors: function (_a) {
                    var colors = _a.colors;
                    return ({ ribbon: colors.red[500] });
                } },
        },
    });
});
exports.default = ribbon;
