const colors = { brand: process.env.BRAND_COLOR ?? '#663399' }

module.exports = {
  content: ['./*.html'],
  theme: { extend: { colors } },
}
