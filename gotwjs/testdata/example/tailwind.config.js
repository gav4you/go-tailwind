const fs = require('fs')
const colors = JSON.parse(fs.readFileSync(__dirname + '/colors.json', 'utf8'))

module.exports = {
  content: ['./*.html'],
  theme: { extend: { colors } },
}
