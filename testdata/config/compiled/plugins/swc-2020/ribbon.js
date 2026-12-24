"use strict";
Object.defineProperty(exports, "__esModule", {
    value: true
});
function _export(target, all) {
    for(var name in all)Object.defineProperty(target, name, {
        enumerable: true,
        get: Object.getOwnPropertyDescriptor(all, name).get
    });
}
_export(exports, {
    get Side () {
        return Side;
    },
    get darkest () {
        return _shades.darkest;
    },
    get default () {
        return _default;
    },
    get name () {
        return name;
    },
    get shades () {
        return _shades.default;
    },
    get uses () {
        return uses;
    }
});
const _plugin = /*#__PURE__*/ _interop_require_default(require("tailwindcss/plugin"));
const _colors = /*#__PURE__*/ _interop_require_wildcard(require("tailwindcss/colors"));
const _defaultTheme = /*#__PURE__*/ _interop_require_wildcard(require("tailwindcss/defaultTheme"));
const _shades = /*#__PURE__*/ _interop_require_wildcard(require("./shades"));
_export_star(require("./sizes"), exports);
function _export_star(from, to) {
    Object.keys(from).forEach(function(k) {
        if (k !== "default" && !Object.prototype.hasOwnProperty.call(to, k)) {
            Object.defineProperty(to, k, {
                enumerable: true,
                get: function() {
                    return from[k];
                }
            });
        }
    });
    return from;
}
function _interop_require_default(obj) {
    return obj && obj.__esModule ? obj : {
        default: obj
    };
}
function _getRequireWildcardCache(nodeInterop) {
    if (typeof WeakMap !== "function") return null;
    var cacheBabelInterop = new WeakMap();
    var cacheNodeInterop = new WeakMap();
    return (_getRequireWildcardCache = function(nodeInterop) {
        return nodeInterop ? cacheNodeInterop : cacheBabelInterop;
    })(nodeInterop);
}
function _interop_require_wildcard(obj, nodeInterop) {
    if (!nodeInterop && obj && obj.__esModule) return obj;
    if (obj === null || typeof obj !== "object" && typeof obj !== "function") return {
        default: obj
    };
    var cache = _getRequireWildcardCache(nodeInterop);
    if (cache && cache.has(obj)) return cache.get(obj);
    var newObj = {
        __proto__: null
    };
    var hasPropertyDescriptor = Object.defineProperty && Object.getOwnPropertyDescriptor;
    for(var key in obj){
        if (key !== "default" && Object.prototype.hasOwnProperty.call(obj, key)) {
            var desc = hasPropertyDescriptor ? Object.getOwnPropertyDescriptor(obj, key) : null;
            if (desc && (desc.get || desc.set)) Object.defineProperty(newObj, key, desc);
            else newObj[key] = obj[key];
        }
    }
    newObj.default = obj;
    if (cache) cache.set(obj, newObj);
    return newObj;
}
const name = 'ribbon';
let uses = 0;
var Side = /*#__PURE__*/ function(Side) {
    Side["Top"] = "top";
    Side["Bottom"] = "bottom";
    return Side;
}({});
const defaults = {
    prefix: 'ribbon',
    sides: [
        "top",
        "bottom"
    ],
    colors: {
        info: _colors.default.sky[500],
        alarm: _colors.red[600]
    }
};
/** A stripe at one side of a box. */ const ribbon = _plugin.default.withOptions((options = {})=>({ addComponents, addUtilities, matchUtilities, addVariant, theme: get, e })=>{
        uses++;
        const { prefix, sides, ...rest } = {
            ...defaults,
            ...options
        };
        const small = options.size?.small ?? '2px';
        const all = {};
        for (const side of sides){
            all[`.${prefix}-${side}`] = {
                [`border-${side}-width`]: small,
                [`border-${side}-style`]: 'solid'
            };
        }
        addComponents(all);
        for (const [name, { color, light }] of Object.entries((0, _shades.default)({
            ...rest.colors,
            ...options.colors
        }))){
            addUtilities({
                [`.${(e ?? String)(`${prefix}-${name}`)}`]: {
                    borderColor: color,
                    '&:hover': {
                        borderColor: light
                    }
                }
            });
        }
        matchUtilities({
            [`${prefix}-gap`]: (value)=>({
                    gap: value,
                    padding: get('ribbon.padding', '1px')
                })
        }, {
            values: {
                ..._defaultTheme.spacing,
                none: '0'
            },
            type: [
                'length',
                'any'
            ]
        });
        addVariant('sided', sides.map((side)=>`&[data-side="${side}"]`));
    }, (options)=>({
        theme: {
            ribbon: {
                padding: options?.size?.large ?? '4px'
            },
            extend: {
                spacing: {
                    ribbon: '0.3rem'
                },
                colors: ({ colors })=>({
                        ribbon: colors.red[500]
                    })
            }
        }
    }));
const _default = ribbon;
