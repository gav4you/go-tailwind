"use strict";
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
Object.defineProperty(exports, "__esModule", { value: true });
exports.default = makeShades;
exports.darkest = darkest;
var mix = function (hex, share) {
    var _a;
    var parts = (_a = hex.replace(/^#/, '').match(/../g)) !== null && _a !== void 0 ? _a : [];
    var _b = __read(parts.map(function (part) { return Math.round(parseInt(part, 16) * (1 - share) + 255 * share); }), 3), _c = _b[0], r = _c === void 0 ? 0 : _c, _d = _b[1], g = _d === void 0 ? 0 : _d, _e = _b[2], b = _e === void 0 ? 0 : _e;
    return "rgb(".concat(r, " ").concat(g, " ").concat(b, ")");
};
function makeShades(colors) {
    var more = [];
    for (var _i = 1; _i < arguments.length; _i++) {
        more[_i - 1] = arguments[_i];
    }
    var _a = __read(more, 1), _b = _a[0], share = _b === void 0 ? 0.5 : _b;
    return Object.fromEntries(Object.entries(colors).map(function (_a) {
        var _b = __read(_a, 2), name = _b[0], color = _b[1];
        return [name, { color: color, light: mix(color, share) }];
    }));
}
function darkest(colors) {
    var _a;
    var found;
    var sum = Infinity;
    for (var key in colors) {
        var total = (colors[key].match(/[\da-f]{2}/gi) || []).reduce(function (all, part) { return all + parseInt(part, 16); }, 0);
        if (total < sum)
            _a = __read([key, total], 2), found = _a[0], sum = _a[1];
    }
    return found;
}
