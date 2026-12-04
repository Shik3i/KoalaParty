import { describe, expect, it, beforeEach } from 'vitest';
import { get } from 'svelte/store';
import {
  ambilight,
  DEFAULT_AMBILIGHT,
  generatePaletteFromSeed,
  initialAmbilight,
  quadrantPalette,
  resetAmbilight,
  updateAmbilight,
  vividColor,
} from './ambilight';

describe('ambilight state & persistence', () => {
  beforeEach(() => {
    localStorage.clear();
    resetAmbilight();
  });

  it('loads default config when storage is empty', () => {
    const config = initialAmbilight();
    expect(config).toEqual(DEFAULT_AMBILIGHT);
  });

  it('safely handles corrupt storage data', () => {
    localStorage.setItem('koalaparty.ambilight', '{invalid json');
    const config = initialAmbilight();
    expect(config).toEqual(DEFAULT_AMBILIGHT);
  });

  it('updates state and persists to localStorage', () => {
    updateAmbilight({ mode: 'static', color: '#a855f7', intensity: 0.9, blur: 40 });
    const current = get(ambilight);
    expect(current.mode).toBe('static');
    expect(current.color).toBe('#a855f7');
    expect(current.intensity).toBe(0.9);
    expect(current.blur).toBe(40);

    const stored = JSON.parse(localStorage.getItem('koalaparty.ambilight') || '{}');
    expect(stored.mode).toBe('static');
    expect(stored.color).toBe('#a855f7');
  });

  it('generates consistent harmonious 4-color palettes from seed', () => {
    const p1 = generatePaletteFromSeed('dQw4w9WgXcQ');
    const p2 = generatePaletteFromSeed('dQw4w9WgXcQ');
    expect(p1).toEqual(p2);
    expect(p1).toHaveLength(4);
    expect(p1[0]).toMatch(/^hsl\(\d+,\s*82%,\s*58%\)$/);
  });
});

describe('adaptive palette sampling', () => {
  const hsl = (value: string) =>
    value
      .match(/^hsl\((\d+), (\d+)%, (\d+)%\)$/)!
      .slice(1)
      .map(Number);

  it('lifts dark, muddy averages into a visible glow while keeping the hue', () => {
    const [h, s, l] = hsl(vividColor(40, 10, 10));
    expect(h).toBe(0);
    expect(s).toBeGreaterThanOrEqual(62);
    expect(l).toBeGreaterThanOrEqual(42);
  });

  it('keeps grey regions neutral and clamps glaring whites', () => {
    const [, s, l] = hsl(vividColor(250, 250, 250));
    expect(s).toBeLessThan(8);
    expect(l).toBeLessThanOrEqual(66);
  });

  it('averages each quadrant independently', () => {
    const width = 4;
    const height = 2;
    const data = new Uint8ClampedArray(width * height * 4);
    for (let y = 0; y < height; y++) {
      for (let x = 0; x < width; x++) {
        const i = (y * width + x) * 4;
        // left half red, right half blue
        data.set(x < 2 ? [200, 0, 0, 255] : [0, 0, 200, 255], i);
      }
    }
    const [tl, tr, bl, br] = quadrantPalette(data, width, height).map((c) => hsl(c)[0]);
    expect(tl).toBe(0);
    expect(bl).toBe(0);
    expect(tr).toBe(240);
    expect(br).toBe(240);
  });
});
