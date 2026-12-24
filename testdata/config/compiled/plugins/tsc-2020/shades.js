"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
exports.default = makeShades;
exports.darkest = darkest;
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
