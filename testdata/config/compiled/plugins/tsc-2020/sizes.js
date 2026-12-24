"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.list = exports.sizes = exports.large = exports.small = void 0;
exports.names = names;
exports.small = '1px';
exports.large = `${2 ** 3}px`;
exports.sizes = new Map([
    ['small', exports.small],
    ['large', exports.large],
]);
function names() {
    return Array.prototype.slice.call(exports.sizes.keys()).concat(Array.from(exports.sizes.keys()));
}
exports.list = [...exports.sizes.entries()].map(([key, value]) => `${key}: ${value}`);
