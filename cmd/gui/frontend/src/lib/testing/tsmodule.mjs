import { readFile } from 'node:fs/promises';
import ts from 'typescript';

// loadTs transpiles a TypeScript module and imports it from a data URL.
// Its sibling imports ('./name') load the same way, so a module that
// imports lib/palette.ts works in a plain node test.
export async function loadTs(url) {
  return import(await dataUrl(url));
}

async function dataUrl(url) {
  const source = await readFile(url, 'utf8');
  let { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } });
  for (const [, quote, name] of [...outputText.matchAll(/from (['"])\.\/([\w-]+)\1/g)]) {
    const dep = await dataUrl(new URL(`./${name}.ts`, url));
    outputText = outputText.replaceAll(`from ${quote}./${name}${quote}`, `from ${quote}${dep}${quote}`);
  }
  return `data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`;
}
