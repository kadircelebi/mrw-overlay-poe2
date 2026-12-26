import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile, readdir } from 'node:fs/promises';
import ts from 'typescript';

// The craft window keeps its state in module-level variables (item, share,
// tier …). An inner variable of the same name hides that state from the lines
// around it: a "share" for a tier's odds once made every tier look locked by
// a shareable craft.
const dir = new URL('../public/craft/', import.meta.url);
const names = n => ts.isIdentifier(n) ? [n.text] : n.elements.flatMap(e => e.name ? names(e.name) : []);

function hidden(file, text) {
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
  const state = new Set(source.statements
    .filter(s => ts.isVariableStatement(s) && s.declarationList.flags & ts.NodeFlags.Let)
    .flatMap(s => s.declarationList.declarations.flatMap(d => names(d.name))));
  const found = [];
  const walk = (node, inner) => {
    if (inner && (ts.isVariableDeclaration(node) || ts.isParameter(node))) for (const name of names(node.name)) {
      if (state.has(name)) found.push(`${file}:${source.getLineAndCharacterOfPosition(node.getStart()).line + 1} ${name}`);
    }
    const deeper = inner || ts.isFunctionLike(node) || ts.isBlock(node);
    ts.forEachChild(node, child => walk(child, deeper));
  };
  walk(source, false);
  return found;
}

test('no inner variable hides the state of the craft window', async () => {
  const files = (await readdir(dir)).filter(f => f.endsWith('.mjs'));
  assert.ok(files.includes('app.mjs'));
  const found = (await Promise.all(files.map(async f => hidden(f, await readFile(new URL(f, dir), 'utf8'))))).flat();
  assert.deepEqual(found, []);
});

test('the check sees one that does', () => {
  assert.deepEqual(hidden('a.mjs', 'let share = null, open = 1;\nfunction f(rows) {\n  for (const row of rows) { const share = row.w; use(share); }\n}'), ['a.mjs:3 share']);
  assert.deepEqual(hidden('a.mjs', 'let open = 1;\nconst f = ({ open }) => open;'), ['a.mjs:2 open']);
  assert.deepEqual(hidden('a.mjs', 'let share = null;\nfunction f() { const part = 1; return share || part; }'), []);
});
