import { writable } from 'svelte/store';

export type AmbilightMode = 'dynamic' | 'dynamic-thumbnail' | 'static' | 'thumbnail' | 'off';

export interface AmbilightConfig {
  mode: AmbilightMode;
  color: string;
  intensity: number; // 0.2 to 1.0
  blur: number; // 24 to 80 px
}

export const AMBILIGHT_MODES: Array<{ value: AmbilightMode; labelKey: string }> = [
  { value: 'dynamic', labelKey: 'ambilight.modeDynamic' },
  { value: 'dynamic-thumbnail', labelKey: 'ambilight.modeAdaptive' },
  { value: 'static', labelKey: 'ambilight.modeStatic' },
  { value: 'thumbnail', labelKey: 'ambilight.modeThumbnail' },
  { value: 'off', labelKey: 'ambilight.modeOff' },
];

export const AMBILIGHT_SWATCHES = [
  { label: 'Cyan Glow', value: '#00e5ff' },
  { label: 'Cyber Purple', value: '#a855f7' },
  { label: 'Sunset Amber', value: '#ff7a00' },
  { label: 'Emerald Mint', value: '#10b981' },
  { label: 'Neon Pink', value: '#f43f5e' },
  { label: 'Warm Gold', value: '#eab308' },
  { label: 'Arctic Frost', value: '#e0f2fe' },
];

export const DEFAULT_AMBILIGHT: AmbilightConfig = {
  mode: 'dynamic',
  color: '#00e5ff',
  intensity: 0.75,
  blur: 52,
};

const storageKey = 'koalaparty.ambilight';

export function initialAmbilight(): AmbilightConfig {
  if (typeof localStorage === 'undefined') return { ...DEFAULT_AMBILIGHT };
  try {
    const raw = localStorage.getItem(storageKey);
    if (!raw) return { ...DEFAULT_AMBILIGHT };
    const parsed = JSON.parse(raw) as Partial<AmbilightConfig>;
    const validModes: AmbilightMode[] = ['dynamic', 'dynamic-thumbnail', 'static', 'thumbnail', 'off'];
    const mode = validModes.includes(parsed.mode as AmbilightMode)
      ? (parsed.mode as AmbilightMode)
      : DEFAULT_AMBILIGHT.mode;
    const color =
      typeof parsed.color === 'string' &&
      /^#([0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/.test(parsed.color)
        ? parsed.color
        : DEFAULT_AMBILIGHT.color;
    const intensity =
      typeof parsed.intensity === 'number' && parsed.intensity >= 0.1 && parsed.intensity <= 1
        ? parsed.intensity
        : DEFAULT_AMBILIGHT.intensity;
    const blur =
      typeof parsed.blur === 'number' && parsed.blur >= 16 && parsed.blur <= 100 ? parsed.blur : DEFAULT_AMBILIGHT.blur;
    return { mode, color, intensity, blur };
  } catch {
    return { ...DEFAULT_AMBILIGHT };
  }
}

export const ambilight = writable<AmbilightConfig>(initialAmbilight());

export function updateAmbilight(patch: Partial<AmbilightConfig>) {
  ambilight.update((current) => {
    const next: AmbilightConfig = { ...current, ...patch };
    if (typeof localStorage !== 'undefined') {
      try {
        localStorage.setItem(storageKey, JSON.stringify(next));
      } catch {
        /* storage unavailable */
      }
    }
    return next;
  });
}

export function resetAmbilight() {
  updateAmbilight(DEFAULT_AMBILIGHT);
}

/**
 * Deterministically generates a harmonious 4-color palette from any string seed (e.g. videoId or title).
 * Used when image pixel data cannot be read due to cross-origin canvas security (CORS).
 */
export function generatePaletteFromSeed(seed: string): [string, string, string, string] {
  let hash = 0;
  for (let i = 0; i < seed.length; i++) {
    hash = (hash << 5) - hash + seed.charCodeAt(i);
    hash |= 0;
  }
  const baseHue = Math.abs(hash) % 360;
  const h1 = baseHue;
  const h2 = (baseHue + 45) % 360;
  const h3 = (baseHue + 160) % 360;
  const h4 = (baseHue + 210) % 360;

  return [`hsl(${h1}, 82%, 58%)`, `hsl(${h2}, 88%, 62%)`, `hsl(${h3}, 80%, 54%)`, `hsl(${h4}, 85%, 60%)`];
}

const rgbToHex = (r: number, g: number, b: number) =>
  '#' + [r, g, b].map((x) => Math.round(x).toString(16).padStart(2, '0')).join('');

function rgbToHsl(r: number, g: number, b: number): [number, number, number] {
  r /= 255;
  g /= 255;
  b /= 255;
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const l = (max + min) / 2;
  if (max === min) return [0, 0, l];
  const d = max - min;
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
  const h = max === r ? (g - b) / d + (g < b ? 6 : 0) : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
  return [h * 60, s, l];
}

/**
 * Turns a sampled average into a colour that actually glows: averaged thumbnail
 * regions are usually muddy (dark scenes, letterboxing, skin tones), and a blurred
 * near-black gradient is invisible. Saturation and lightness are pulled into a
 * luminous band while the hue is kept; truly grey regions stay neutral.
 */
export function vividColor(r: number, g: number, b: number): string {
  const [h, s, l] = rgbToHsl(r, g, b);
  const sat = s < 0.08 ? s * 0.5 : Math.min(0.92, Math.max(0.62, s * 1.4));
  const light = Math.min(0.62, Math.max(0.42, l));
  return `hsl(${Math.round(h)}, ${Math.round(sat * 100)}%, ${Math.round(light * 100)}%)`;
}

/**
 * Averages the four quadrants of an RGBA pixel buffer (top-left, top-right,
 * bottom-left, bottom-right) — far steadier than reading single corner pixels,
 * which a browser's downscaler fills with whatever pixel it happened to pick.
 */
export function quadrantPalette(
  data: ArrayLike<number>,
  width: number,
  height: number,
): [string, string, string, string] {
  const halfW = Math.max(1, Math.floor(width / 2));
  const halfH = Math.max(1, Math.floor(height / 2));
  const quadrant = (x0: number, y0: number) => {
    let r = 0;
    let g = 0;
    let b = 0;
    let n = 0;
    for (let y = y0; y < Math.min(height, y0 + halfH); y++) {
      for (let x = x0; x < Math.min(width, x0 + halfW); x++) {
        const i = (y * width + x) * 4;
        if (data[i + 3] === 0) continue;
        r += data[i];
        g += data[i + 1];
        b += data[i + 2];
        n++;
      }
    }
    return n ? vividColor(r / n, g / n, b / n) : rgbToHex(0, 0, 0);
  };
  return [
    quadrant(0, 0),
    quadrant(width - halfW, 0),
    quadrant(0, height - halfH),
    quadrant(width - halfW, height - halfH),
  ];
}

const paletteCache = new Map<string, Promise<[string, string, string, string]>>();

/**
 * Samples the thumbnail's four quadrants for the adaptive glow. If CORS prevents
 * reading the canvas, falls back to a deterministic harmonious palette. Results
 * are cached per URL, so slider drags or re-renders never refetch the image.
 */
export function extractPalette(url: string, seed = 'default'): Promise<[string, string, string, string]> {
  if (typeof window === 'undefined' || !url || !/^https?:\/\//i.test(url))
    return Promise.resolve(generatePaletteFromSeed(seed));
  const cached = paletteCache.get(url);
  if (cached) return cached;

  const result = new Promise<[string, string, string, string]>((resolve) => {
    const img = new Image();
    img.crossOrigin = 'anonymous';
    img.decoding = 'async';

    const fallback = (evict = false) => {
      if (evict) paletteCache.delete(url);
      resolve(generatePaletteFromSeed(seed || url));
    };

    img.onload = () => {
      try {
        const width = 32;
        const height = 18;
        const canvas = document.createElement('canvas');
        canvas.width = width;
        canvas.height = height;
        const ctx = canvas.getContext('2d', { willReadFrequently: true });
        if (!ctx) return fallback(false);
        ctx.imageSmoothingQuality = 'high';
        ctx.drawImage(img, 0, 0, width, height);
        resolve(quadrantPalette(ctx.getImageData(0, 0, width, height).data, width, height));
      } catch {
        fallback(false);
      }
    };

    img.onerror = () => fallback(true);
    img.src = url;
  });
  paletteCache.set(url, result);
  if (paletteCache.size > 40) paletteCache.delete(paletteCache.keys().next().value as string);
  return result;
}
