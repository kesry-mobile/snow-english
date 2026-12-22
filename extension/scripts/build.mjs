#!/usr/bin/env node
/**
 * 构建扩展：
 * - esbuild 打包 background.ts（ESM service worker）、content.ts / popup.ts / options.ts（IIFE）；
 * - 复制 manifest.json、HTML、CSS；
 * - 生成 icons/；
 * - 校验 manifest 引用的产物是否齐全。
 *
 * 输出目录：extension/dist（可直接在 chrome://extensions 加载已解压的扩展程序）。
 */

import { build } from 'esbuild';
import { cp, mkdir, readFile, rm, stat } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { generateIcons } from './gen-icons.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const srcDir = path.join(root, 'src');
const distDir = path.join(root, 'dist');

async function main() {
  const manifest = JSON.parse(await readFile(path.join(root, 'manifest.json'), 'utf8'));
  const pkg = JSON.parse(await readFile(path.join(root, 'package.json'), 'utf8'));
  if (manifest.version !== pkg.version) {
    throw new Error(
      `版本不一致：manifest.json=${manifest.version}，package.json=${pkg.version}（需保持一致）`,
    );
  }

  await rm(distDir, { recursive: true, force: true });
  await mkdir(distDir, { recursive: true });

  const shared = {
    bundle: true,
    platform: 'browser',
    target: 'chrome120',
    charset: 'utf8',
    legalComments: 'none',
    logLevel: 'info',
    minify: false,
    sourcemap: false,
    loader: { '.css': 'text' },
  };

  await Promise.all([
    build({
      ...shared,
      entryPoints: [path.join(srcDir, 'background.ts')],
      outfile: path.join(distDir, 'background.js'),
      format: 'esm',
    }),
    build({
      ...shared,
      entryPoints: [path.join(srcDir, 'content.ts')],
      outfile: path.join(distDir, 'content.js'),
      format: 'iife',
    }),
    build({
      ...shared,
      entryPoints: [path.join(srcDir, 'popup', 'popup.ts')],
      outfile: path.join(distDir, 'popup.js'),
      format: 'iife',
    }),
    build({
      ...shared,
      entryPoints: [path.join(srcDir, 'options', 'options.ts')],
      outfile: path.join(distDir, 'options.js'),
      format: 'iife',
    }),
  ]);

  const copies = [
    ['manifest.json', 'manifest.json'],
    ['src/content.css', 'content.css'],
    ['src/popup/popup.html', 'popup.html'],
    ['src/popup/popup.css', 'popup.css'],
    ['src/options/options.html', 'options.html'],
    ['src/options/options.css', 'options.css'],
  ];
  for (const [from, to] of copies) {
    await cp(path.join(root, from), path.join(distDir, to));
  }

  await generateIcons(path.join(distDir, 'icons'));

  const expected = [
    'manifest.json',
    'background.js',
    'content.js',
    'content.css',
    'popup.html',
    'popup.css',
    'popup.js',
    'options.html',
    'options.css',
    'options.js',
    'icons/icon16.png',
    'icons/icon32.png',
    'icons/icon48.png',
    'icons/icon128.png',
  ];
  const missing = [];
  for (const file of expected) {
    try {
      await stat(path.join(distDir, file));
    } catch {
      missing.push(file);
    }
  }
  if (missing.length > 0) {
    throw new Error(`构建产物缺少文件：${missing.join(', ')}`);
  }

  console.log(`[build] extension v${manifest.version} built to ${distDir}`);
  console.log(`[build] files: ${expected.join(', ')}`);
}

main().catch((error) => {
  console.error('[build] 失败：', error);
  process.exitCode = 1;
});
