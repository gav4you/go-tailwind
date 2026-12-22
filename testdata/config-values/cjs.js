exports.a = 1
module.exports.b = 2
exports.nested = { c: module.exports.a + exports.b }
