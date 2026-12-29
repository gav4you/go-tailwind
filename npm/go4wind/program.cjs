// Finds the program go4wind. It is written in Go, and npm installs the package that has it
// for this system next to this one. Nothing is downloaded or run while npm installs.
'use strict'

const system = `${process.platform}-${process.arch}`
const file = process.platform === 'win32' ? 'go4wind.exe' : 'go4wind'

exports.go4wind = process.env.GO4WIND_BINARY || find()

function find() {
  try {
    return require.resolve(`@go4wind/${system}/${file}`)
  } catch {
    return 'go4wind' // the one on the PATH, if there is one
  }
}

exports.notFound = (command) =>
  command === exports.go4wind
    ? `go4wind: there is no program for ${system}. It is in the package @go4wind/${system}, which npm leaves out
with --omit=optional, or when node_modules comes from another system. Install the packages here again,
or name the program in the variable GO4WIND_BINARY. Systems without a package can build it with Go:
  go install github.com/gav4you/go4wind/cmd/go4wind@latest`
    : `go4wind: the program ${command} was not found`
