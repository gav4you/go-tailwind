"""replay.py <tree> <rows.jsonl> <part> <parts> <procs>: plants mistakes again that no test noticed once, one at a time as an
overlay of go test, and says which test notices each now. A line is found by its text, because it can have moved."""
import json, os, subprocess, sys, tempfile, shutil, time
from concurrent.futures import ThreadPoolExecutor
tree, file, part, parts, procs = os.path.abspath(sys.argv[1]), sys.argv[2], *map(int, sys.argv[3:6])
EDITOR = '^(TestEditor.*|TestFinder.*|TestLanguageServer.*|TestProjectFolder|TestSearchesForProjects|TestChangedProjects|TestOwnProjectStays|TestTwoConfigs|FuzzEditor|TestQuestions)$'
ASSISTANT = '^(TestMCP.*|TestMistakesWrite|TestProjectFolder|TestSearchesForProjects|TestOwnProjectStays|TestTwoConfigs|FuzzAssistant|TestQuestions)$'
def steps(file):
    d, name = os.path.split(file)
    own, all_ = ['./' + d], ['./go4wind']
    if d == 'go4wind':
        if name.startswith('mcpserver'): return [['-run', ASSISTANT, './go4wind'], all_]
        if name.startswith('languageserver'): return [['-run', EDITOR, './go4wind'], all_]
        return [all_, ['./internal/cli', './cmd/go4wind']]
    if d == 'tailwind': return [own] + ([['./tailwind4']] if name.startswith('js') else []) + [all_]
    if d == 'tailwind4': return [own, all_]
    if d == 'internal/jsread': return [[*own, './tailwind', './tailwind4'], all_]
    if d == 'internal/jsmodule': return [[*own, './tailwind4'], all_]
    if d == 'internal/cli': return [[*own, './cmd/go4wind'], all_]
    if d == 'internal/svgo': return [[*own, './tailwind'], all_]
    if d in ('go4windhttp', 'go4windmerge'): return [['./' + d + '/...'], all_]
    if d in ('internal/intellisense', 'internal/lsp', 'internal/mcp', 'internal/lightningcss'): return [own, all_]
    return [own, ['./go4wind', './internal/cli']]
rows = [json.loads(l) for l in open(file)][part::parts]
def plant(r):
    if not os.path.exists(f"{tree}/{r['File']}"): return None
    lines = open(f"{tree}/{r['File']}", encoding='utf-8').read().split('\n')
    want = r['Text'].split('\n')[0].strip()
    near = sorted((abs(i + 1 - r['Line']), i) for i, l in enumerate(lines) if want and l.strip().startswith(want[:140]))
    if not near: return None
    i = near[0][1]
    text = '\n'.join(lines[i:]).encode()
    at, old, new = r['Column'] - 1, r['Old'].encode(), r['New'].encode()
    if not text[at:].startswith(old):
        near_at = [k for k in range(len(lines[i].encode())) if text[k:].startswith(old)]
        if not near_at: return None
        at = min(near_at, key=lambda k: abs(k - at))
    text = text[:at] + new + text[at + len(old):]
    return '\n'.join(lines[:i]) + ('\n' if i else '') + text.decode(), i + 1
def run(r):
    p, start = plant(r), time.time()
    if p is None: return {**r, 'Now': 'not found'}
    d = tempfile.mkdtemp(prefix='replay-')
    try:
        open(d + '/changed.go', 'w').write(p[0])
        json.dump({'Replace': {f"{tree}/{r['File']}": d + '/changed.go'}}, open(d + '/overlay.json', 'w'))
        env = dict(os.environ, GOMAXPROCS='2', GOMEMLIMIT='2GiB')
        for step in steps(r['File']):
            q = subprocess.run(['prlimit', '--data=6000000000', 'go', 'test', '-overlay', d + '/overlay.json', '-vet=off', '-count=1', '-timeout', '9m', *step], cwd=tree, capture_output=True, text=True, env=env)
            if q.returncode:
                t = q.stdout + q.stderr
                fails = [l.strip() for l in t.split('\n') if l.strip().startswith('--- FAIL')]
                said = fails[-1] if fails else t.strip()[:300]
                if 'build failed' in t: said = 'compiler: ' + t.strip()[:300]
                return {**r, 'At': p[1], 'Now': said, 'Seconds': round(time.time() - start)}
        return {**r, 'At': p[1], 'Now': '', 'Seconds': round(time.time() - start)}
    finally:
        shutil.rmtree(d)
unnoticed = 0
with ThreadPoolExecutor(procs) as pool:
    for r in pool.map(run, rows):
        unnoticed += r['Now'] == ''
        print(json.dumps(r), flush=True)
print(len(rows), 'planted,', unnoticed, 'not noticed')
