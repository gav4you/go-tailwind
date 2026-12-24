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
    get large () {
        return large;
    },
    get list () {
        return list;
    },
    get names () {
        return names;
    },
    get sizes () {
        return sizes;
    },
    get small () {
        return small;
    }
});
const small = '1px';
const large = `${2 ** 3}px`;
const sizes = new Map([
    [
        'small',
        small
    ],
    [
        'large',
        large
    ]
]);
function names() {
    return Array.prototype.slice.call(sizes.keys()).concat(Array.from(sizes.keys()));
}
const list = [
    ...sizes.entries()
].map(([key, value])=>`${key}: ${value}`);
