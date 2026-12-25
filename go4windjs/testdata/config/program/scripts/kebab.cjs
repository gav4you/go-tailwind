module.exports = (s) => s.replace(/(?<=[a-z])([A-Z])/g, (_, c) => '-' + c.toLowerCase())
