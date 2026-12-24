// Prints what the jobs of a night found, as Markdown for the page of the run.
// When something differs, issue.md gets what an issue has to say about it.
//
//   node report.mjs <folder with the folders of hunt.mjs> <address of the run>
import fs from 'node:fs'
import path from 'node:path'

const [, , folder, run] = process.argv
const rows = []
const found = []
for (const machine of fs.readdirSync(folder).sort()) {
  for (const { title, compared, differences } of JSON.parse(fs.readFileSync(path.join(folder, machine, 'result.json')))) {
    const different = differences.reduce((sum, d) => sum + d.different, 0)
    rows.push(`| ${title} | ${machine} | ${compared.toLocaleString('en-US')} | ${different ? `**${different}**` : '0'} |`)
    if (different) found.push({ title, machine, different, ...differences[0] })
  }
}
console.log('| What | Job | Cases | Different, or a crash |\n| --- | --- | ---: | ---: |\n' + rows.join('\n'))

if (found.length) {
  const text = found.map(({ title, machine, different, repeat, output }) =>
    `**${title}** (${machine}): ${different}. To see them again, after \`npm ci\` in \`reference\` and \`reference/tailwind4\`:\n\n` +
    `~~~~~~sh\n${repeat}\n~~~~~~\n\n<details><summary>The first of them</summary>\n\n~~~~~~\n${output}\n~~~~~~\n\n</details>\n`)
  fs.writeFileSync('issue.md', `### ${new Date().toISOString().slice(0, 10)}\n\n[This run](${run}) found input that the engines treat differently from the real tools, or that crashes them. Its files have all of it.\n\n${text.join('\n')}`)
}
