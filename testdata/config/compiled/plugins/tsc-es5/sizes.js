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
var __spreadArray = (this && this.__spreadArray) || function (to, from, pack) {
    if (pack || arguments.length === 2) for (var i = 0, l = from.length, ar; i < l; i++) {
        if (ar || !(i in from)) {
            if (!ar) ar = Array.prototype.slice.call(from, 0, i);
            ar[i] = from[i];
        }
    }
    return to.concat(ar || Array.prototype.slice.call(from));
};
Object.defineProperty(exports, "__esModule", { value: true });
exports.list = exports.sizes = exports.large = exports.small = void 0;
exports.names = names;
exports.small = '1px';
exports.large = "".concat(Math.pow(2, 3), "px");
exports.sizes = new Map([
    ['small', exports.small],
    ['large', exports.large],
]);
function names() {
    return Array.prototype.slice.call(exports.sizes.keys()).concat(Array.from(exports.sizes.keys()));
}
exports.list = __spreadArray([], __read(exports.sizes.entries()), false).map(function (_a) {
    var _b = __read(_a, 2), key = _b[0], value = _b[1];
    return "".concat(key, ": ").concat(value);
});
