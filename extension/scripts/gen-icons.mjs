#!/usr/bin/env node
/**
 * 生成扩展图标（16/32/48/128 PNG），纯 Node 实现，不依赖 canvas/sharp。
 *
 * 图形：蓝色渐变圆角方块 + 白色六角雪花。
 * 用法：
 *   node scripts/gen-icons.mjs [输出目录]      # 默认 extension/dist/icons
 * 也可被 scripts/build.mjs 作为模块导入：generateIcons(outDir)。
 */

import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import zlib from 'node:zlib';

export const ICON_SIZES = [16, 32, 48, 128];

// 归一化坐标下的雪花几何参数
const CENTER = 0.5;
const ARM_RADIUS = 0.285;
const BRANCH_POINTS = [0.6, 0.84];
const BRANCH_LENGTH = 0.16;
const BRANCH_ANGLE = (55 * Math.PI) / 180;
const CENTER_DOT_RADIUS = 0.042;

// 圆角方块（归一化坐标）
const MARGIN = 0.055;
const CORNER_RADIUS = 0.23;

// 背景渐变色：#3b82f6 → #1d4ed8
const TOP_LEFT = [59, 130, 246];
const BOTTOM_RIGHT = [29, 78, 216];

const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let n = 0; n < 256; n += 1) {
    let c = n;
    for (let k = 0; k < 8; k += 1) {
      c = (c & 1) !== 0 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    }
    table[n] = c >>> 0;
  }
  return table;
})();

function crc32(buffer) {
  let crc = 0xffffffff;
  for (let i = 0; i < buffer.length; i += 1) {
    crc = CRC_TABLE[(crc ^ buffer[i]) & 0xff] ^ (crc >>> 8);
  }
  return (crc ^ 0xffffffff) >>> 0;
}

function pngChunk(type, data) {
  const typeBuffer = Buffer.from(type, 'ascii');
  const length = Buffer.alloc(4);
  length.writeUInt32BE(data.length, 0);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(Buffer.concat([typeBuffer, data])), 0);
  return Buffer.concat([length, typeBuffer, data, crc]);
}

/** 把 RGBA 像素编码为 PNG（8-bit RGBA，无隔行，filter 0）。 */
export function encodePng(width, height, rgba) {
  const stride = width * 4;
  const raw = Buffer.alloc((stride + 1) * height);
  for (let y = 0; y < height; y += 1) {
    raw[y * (stride + 1)] = 0;
    rgba.copy(raw, y * (stride + 1) + 1, y * stride, (y + 1) * stride);
  }

  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 6; // color type: RGBA
  ihdr[10] = 0; // compression
  ihdr[11] = 0; // filter
  ihdr[12] = 0; // interlace

  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    pngChunk('IHDR', ihdr),
    pngChunk('IDAT', zlib.deflateSync(raw, { level: 9 })),
    pngChunk('IEND', Buffer.alloc(0)),
  ]);
}

function insideRoundedRect(px, py) {
  const min = MARGIN;
  const max = 1 - MARGIN;
  if (px < min || px > max || py < min || py > max) return false;
  const dx = Math.max(min + CORNER_RADIUS - px, 0, px - (max - CORNER_RADIUS));
  const dy = Math.max(min + CORNER_RADIUS - py, 0, py - (max - CORNER_RADIUS));
  return dx * dx + dy * dy <= CORNER_RADIUS * CORNER_RADIUS;
}

function distanceToSegment(px, py, ax, ay, bx, by) {
  const vx = bx - ax;
  const vy = by - ay;
  const wx = px - ax;
  const wy = py - ay;
  const lengthSquared = vx * vx + vy * vy;
  let t = lengthSquared === 0 ? 0 : (wx * vx + wy * vy) / lengthSquared;
  t = Math.max(0, Math.min(1, t));
  const cx = ax + t * vx;
  const cy = ay + t * vy;
  return Math.hypot(px - cx, py - cy);
}

function buildSnowflakeSegments(branchPoints) {
  const segments = [];
  for (let i = 0; i < 6; i += 1) {
    const angle = ((-90 + i * 60) * Math.PI) / 180;
    const endX = CENTER + Math.cos(angle) * ARM_RADIUS;
    const endY = CENTER + Math.sin(angle) * ARM_RADIUS;
    segments.push([CENTER, CENTER, endX, endY]);

    for (const point of branchPoints) {
      const baseX = CENTER + Math.cos(angle) * ARM_RADIUS * point;
      const baseY = CENTER + Math.sin(angle) * ARM_RADIUS * point;
      for (const sign of [-1, 1]) {
        const branchAngle = angle + sign * BRANCH_ANGLE;
        segments.push([
          baseX,
          baseY,
          baseX + Math.cos(branchAngle) * BRANCH_LENGTH,
          baseY + Math.sin(branchAngle) * BRANCH_LENGTH,
        ]);
      }
    }
  }
  return segments;
}

function isSnowflake(px, py, segments, strokeHalfWidth) {
  if (Math.hypot(px - CENTER, py - CENTER) <= CENTER_DOT_RADIUS) return true;
  for (const [ax, ay, bx, by] of segments) {
    if (distanceToSegment(px, py, ax, ay, bx, by) <= strokeHalfWidth) return true;
  }
  return false;
}

/** 渲染 size×size 的 RGBA 像素（4×4 超采样抗锯齿）。 */
function renderIcon(size) {
  const supersample = 4;
  const samples = supersample * supersample;
  const small = size <= 16;
  // 16px 下省略分枝、加粗线条，保证小尺寸下仍是清晰的六角雪花。
  const branchPoints = small ? [] : BRANCH_POINTS;
  const strokeHalfWidth = small ? 0.04 : 0.027;
  const segments = buildSnowflakeSegments(branchPoints);

  const pixels = Buffer.alloc(size * size * 4);
  for (let y = 0; y < size; y += 1) {
    for (let x = 0; x < size; x += 1) {
      let r = 0;
      let g = 0;
      let b = 0;
      let covered = 0;
      for (let sy = 0; sy < supersample; sy += 1) {
        for (let sx = 0; sx < supersample; sx += 1) {
          const px = (x + (sx + 0.5) / supersample) / size;
          const py = (y + (sy + 0.5) / supersample) / size;
          if (!insideRoundedRect(px, py)) continue;

          const t = (px + py) / 2;
          let cr = TOP_LEFT[0] + (BOTTOM_RIGHT[0] - TOP_LEFT[0]) * t;
          let cg = TOP_LEFT[1] + (BOTTOM_RIGHT[1] - TOP_LEFT[1]) * t;
          let cb = TOP_LEFT[2] + (BOTTOM_RIGHT[2] - TOP_LEFT[2]) * t;
          if (isSnowflake(px, py, segments, strokeHalfWidth)) {
            cr = 255;
            cg = 255;
            cb = 255;
          }
          r += cr;
          g += cg;
          b += cb;
          covered += 1;
        }
      }

      const index = (y * size + x) * 4;
      if (covered > 0) {
        pixels[index] = Math.round(r / covered);
        pixels[index + 1] = Math.round(g / covered);
        pixels[index + 2] = Math.round(b / covered);
      }
      pixels[index + 3] = Math.round((covered / samples) * 255);
    }
  }
  return pixels;
}

/** 生成图标到 outDir，返回写入的文件路径列表。 */
export async function generateIcons(outDir) {
  await mkdir(outDir, { recursive: true });
  const files = [];
  for (const size of ICON_SIZES) {
    const rgba = renderIcon(size);
    const png = encodePng(size, size, rgba);
    const file = path.join(outDir, `icon${size}.png`);
    await writeFile(file, png);
    files.push(file);
  }
  return files;
}

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const isMain =
  Boolean(process.argv[1]) &&
  import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href;

if (isMain) {
  const outDir = process.argv[2]
    ? path.resolve(process.argv[2])
    : path.resolve(scriptDir, '..', 'dist', 'icons');
  const files = await generateIcons(outDir);
  console.log(`[icons] generated ${files.length} icons in ${outDir}`);
}
