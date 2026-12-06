// js.mjs reads every browser module under web/ and prints its functions and
// call edges as JSON on stdout. The Go generator (main.go) runs it and
// renders the Markdown, so both languages share one output format.
//
// Usage: node tools/codemap/js.mjs [repoRoot]
//
// Edges are static and name based: a call or a reference to a known
// function (a top-level function, an imported one, or this.method inside a
// class) counts. Functions passed as values count too, because event
// handlers such as onclick: onTonightClick are the main way the UI wires
// up. Calls through objects the parser cannot see (obj.fn(), callbacks
// stored in maps) are not resolved.

import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join, relative, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import * as acorn from 'acorn';
import * as walk from 'acorn-walk';

const SKIP_DIRS = new Set(['node_modules', 'vendor', 'flags', 'fonts', 'icons']);

/**
 * Lists .js files under dir in sorted order so the output is stable.
 * @param {string} dir
 * @return {!Array<string>}
 */
function jsFiles(dir) {
  const out = [];
  const entries = readdirSync(dir, { withFileTypes: true })
      .sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  for (const e of entries) {
    const p = join(dir, e.name);
    if (e.isDirectory()) {
      if (!SKIP_DIRS.has(e.name)) out.push(...jsFiles(p));
    } else if (e.name.endsWith('.js') && !e.name.endsWith('.test.js')) {
      out.push(p);
    }
  }
  return out;
}

/**
 * Parses as a module first; classic worker scripts fall back to script mode.
 * @param {string} src
 * @param {!Array} comments
 * @return {!Object}
 */
function parseSource(src, comments) {
  const opts = { ecmaVersion: 'latest', locations: true, onComment: comments };
  try {
    return acorn.parse(src, { ...opts, sourceType: 'module' });
  } catch {
    comments.length = 0;
    return acorn.parse(src, { ...opts, sourceType: 'script' });
  }
}

/**
 * Cleans comment text: drops JSDoc stars and @tags, joins lines.
 * @param {!Array<!Object>} block consecutive acorn comments
 * @return {string}
 */
function commentText(block) {
  const lines = [];
  for (const c of block) {
    for (let line of c.value.split('\n')) {
      line = line.replace(/^\s*\*?\s?/, '').trimEnd();
      if (line.startsWith('@')) break;
      lines.push(line);
    }
  }
  return lines.join('\n').trim();
}

/**
 * Returns the comment block that ends right above pos with only
 * whitespace between, which is the codebase's doc comment position.
 * @param {string} src
 * @param {!Array<!Object>} comments sorted by start
 * @param {number} pos
 * @return {string}
 */
function docAbove(src, comments, pos) {
  const block = [];
  let end = pos;
  for (let i = comments.length - 1; i >= 0; i--) {
    const c = comments[i];
    if (c.end > end) continue;
    const gap = src.slice(c.end, end);
    // A blank line ends the block: the comment belongs to something else.
    if (!/^\s*$/.test(gap) || (gap.match(/\n/g) || []).length > 1) break;
    block.unshift(c);
    end = c.start;
  }
  return commentText(block);
}

/**
 * Returns the file header comment: the comments before the first
 * statement, when a blank line separates them from it.
 * @param {string} src
 * @param {!Object} ast
 * @param {!Array<!Object>} comments
 * @return {string}
 */
function headerComment(src, ast, comments) {
  const first = ast.body[0] ? ast.body[0].start : src.length;
  const lead = comments.filter((c) => c.end <= first);
  if (lead.length === 0) return '';
  const block = [lead[0]];
  for (let i = 1; i < lead.length; i++) {
    if (!/^\s*$/.test(src.slice(lead[i - 1].end, lead[i].start)) ||
        /\n\s*\n/.test(src.slice(lead[i - 1].end, lead[i].start))) break;
    block.push(lead[i]);
  }
  return commentText(block);
}

/**
 * Collects the named functions a module defines at top level, with the
 * AST node whose body owns nested closures.
 * @param {!Object} ast
 * @return {!Array<{name: string, node: !Object, docPos: number}>}
 */
function topFunctions(ast) {
  const out = [];
  for (const stmt of ast.body) {
    const decl = stmt.type.startsWith('Export') && stmt.declaration ?
      stmt.declaration : stmt;
    const docPos = stmt.start;
    if (decl.type === 'FunctionDeclaration' && decl.id) {
      out.push({ name: decl.id.name, node: decl, docPos });
    } else if (decl.type === 'VariableDeclaration') {
      for (const d of decl.declarations) {
        const init = d.init;
        if (d.id.type === 'Identifier' && init &&
            (init.type === 'ArrowFunctionExpression' ||
             init.type === 'FunctionExpression')) {
          out.push({ name: d.id.name, node: init,
            docPos: decl.declarations.length === 1 ? docPos : d.start });
        }
      }
    } else if (decl.type === 'ClassDeclaration' && decl.id) {
      for (const m of decl.body.body) {
        if (m.type === 'MethodDefinition' && m.key.type === 'Identifier') {
          out.push({ name: `${decl.id.name}.${m.key.name}`, node: m.value,
            docPos: m.start, className: decl.id.name });
        }
      }
    }
  }
  return out;
}

/**
 * Maps each local import name to the id of the module it comes from.
 * @param {!Object} ast
 * @param {string} fileModule module id of this file
 * @return {{named: !Map<string, string>, spaces: !Map<string, string>}}
 */
function importsOf(ast, fileModule) {
  const named = new Map();
  const spaces = new Map();
  for (const stmt of ast.body) {
    if (stmt.type !== 'ImportDeclaration') continue;
    const src = stmt.source.value;
    if (!src.startsWith('.')) continue;
    const target = join(dirname(fileModule), src).replace(/\.js$/, '')
        .split(sep).join('/');
    for (const s of stmt.specifiers) {
      if (s.type === 'ImportNamespaceSpecifier') {
        spaces.set(s.local.name, target);
      } else if (s.type === 'ImportSpecifier') {
        named.set(s.local.name, `${target}.${s.imported.name}`);
      } else {
        named.set(s.local.name, `${target}.default`);
      }
    }
  }
  return { named, spaces };
}

/**
 * Returns the ids a function body calls or passes as a value.
 * @param {!Object} fnNode
 * @param {function(string): (string|undefined)} resolveName
 * @param {!Map<string, string>} spaces
 * @param {string|undefined} className
 * @param {string} moduleId
 * @return {!Set<string>}
 */
function edgesOf(fnNode, resolveName, spaces, className, moduleId) {
  const out = new Set();
  const add = (id) => { if (id) out.add(id); };
  walk.fullAncestor(fnNode.body, (node, _state, ancestors) => {
    if (node.type === 'Identifier') {
      const parent = ancestors[ancestors.length - 2];
      // Skip property keys and member names: obj.name is not the function name.
      if (parent && parent.type === 'MemberExpression' &&
          parent.property === node && !parent.computed) return;
      if (parent && parent.type === 'Property' && parent.key === node &&
          !parent.shorthand) return;
      add(resolveName(node.name));
    } else if (node.type === 'MemberExpression' && !node.computed &&
        node.property.type === 'Identifier') {
      if (node.object.type === 'Identifier' && spaces.has(node.object.name)) {
        add(`${spaces.get(node.object.name)}.${node.property.name}`);
      } else if (node.object.type === 'ThisExpression' && className) {
        add(`${moduleId}.${className}.${node.property.name}`);
      }
    }
  });
  return out;
}

/**
 * Reads all modules and returns packages and functions with edges.
 * @param {string} root repo root
 * @return {{pkgs: !Array, funcs: !Array}}
 */
function webGraph(root) {
  const webDir = join(root, 'web');
  const pkgs = [];
  const funcs = new Map();
  const pending = [];
  for (const file of jsFiles(webDir)) {
    const src = readFileSync(file, 'utf8');
    const comments = [];
    const ast = parseSource(src, comments);
    const rel = relative(root, file).split(sep).join('/');
    const moduleId = rel.replace(/\.js$/, '');
    pkgs.push({ path: moduleId, lang: 'js', doc: headerComment(src, ast, comments) });
    const { named, spaces } = importsOf(ast, moduleId);
    const tops = topFunctions(ast);
    const local = new Set(tops.map((t) => t.name));
    const resolveName = (name) => (local.has(name) ? `${moduleId}.${name}` :
      named.get(name));
    for (const t of tops) {
      const id = `${moduleId}.${t.name}`;
      funcs.set(id, {
        id, pkg: moduleId, name: t.name, file: rel,
        line: t.node.loc.start.line, doc: docAbove(src, comments, t.docPos),
        calls: [], calledBy: [],
      });
      pending.push({ id, edges: edgesOf(t.node, resolveName, spaces,
          t.className, moduleId) });
    }
  }
  for (const { id, edges } of pending) {
    for (const to of [...edges].sort()) {
      if (to === id || !funcs.has(to)) continue;
      funcs.get(id).calls.push(to);
      funcs.get(to).calledBy.push(id);
    }
  }
  const list = [...funcs.values()].sort((a, b) => (a.id < b.id ? -1 : 1));
  for (const f of list) f.calledBy.sort();
  return { pkgs, funcs: list };
}

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(process.argv[2] || join(here, '..', '..'));
process.stdout.write(JSON.stringify(webGraph(root)));
