// Has Node forget modules, so that it loads them again.
'use strict'

exports.clearRequireCache = (files) => {
  for (const file of files) delete require.cache[file]
}
