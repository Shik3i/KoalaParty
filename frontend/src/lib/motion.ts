/**
 * Lightweight delegated button micro-interaction controller.
 * Adds a brief `.kp-pressed` class on every button/link-button/summary press
 * (pointer or keyboard) so quick taps still play the full spring + icon animation.
 */

const PRESS_CLASS = 'kp-pressed';
const PRESS_MS = 460;

const ICON_ANIM_MAP: Array<[RegExp, string]> = [
  [/settings|einstellungen/i, 'gear'],
  [/sync|shuffle|mischen|repeat|wiederhol|reload|neu laden|undo|rückgängig|reset|zurücksetz/i, 'spin'],
  [/invite|einlad|send|senden|share|teil|create|erstell|join|beitret|skip|überspring|next|weiter/i, 'nudge'],
  [/vote|stimm|up\b|like|save|speicher|add|hinzufüg/i, 'hop'],
  [/bell|remind|erinner|sound|mute|stumm|delete|lösch|remove|entfern|ban|sperr|kick|close|schließ/i, 'wiggle'],
  [/ambilight|sparkle|recap|rückblick|magic/i, 'twinkle'],
  [/sleep|schlaf|theme|dark|dunkel|light|hell|moon|mond/i, 'rock'],
];

const timers = new WeakMap<HTMLElement, ReturnType<typeof setTimeout>>();

function classifyTarget(el: HTMLElement): string | null {
  if (el.dataset.kpAnim) return el.dataset.kpAnim;
  // Detect pure emoji buttons (quick reactions)
  const text = el.textContent?.trim() ?? '';
  if (text && text.length <= 4 && !el.querySelector('svg') && /\p{Extended_Pictographic}/u.test(text)) {
    return 'emoji';
  }
  const label = `${el.getAttribute('aria-label') ?? ''} ${el.getAttribute('title') ?? ''} ${text}`;
  for (const [pattern, anim] of ICON_ANIM_MAP) {
    if (pattern.test(label)) return anim;
  }
  return null;
}

function triggerPress(el: HTMLElement) {
  if (el.matches(':disabled, .modal-scrim, .no-spring')) return;
  const anim = classifyTarget(el);
  if (anim && !el.dataset.kpAnim) el.dataset.kpAnim = anim;

  const existing = timers.get(el);
  if (existing) clearTimeout(existing);

  el.classList.remove(PRESS_CLASS);
  // Force reflow only when re-triggering the same pressed button quickly.
  void el.offsetWidth;
  el.classList.add(PRESS_CLASS);

  timers.set(
    el,
    setTimeout(() => {
      el.classList.remove(PRESS_CLASS);
      timers.delete(el);
    }, PRESS_MS),
  );
}

export function installButtonMotion(): () => void {
  if (typeof document === 'undefined' || window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) {
    return () => {};
  }

  const onPointerDown = (event: PointerEvent) => {
    const target = (event.target as Element | null)?.closest<HTMLElement>('button, .button, summary');
    if (target) triggerPress(target);
  };

  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key !== 'Enter' && event.key !== ' ') return;
    const target = (event.target as Element | null)?.closest<HTMLElement>('button, .button, summary');
    if (target) triggerPress(target);
  };

  // Hover classification so semantic hover transforms (gear turn, nudge, etc.) work before the first click.
  const onPointerOver = (event: PointerEvent) => {
    const target = (event.target as Element | null)?.closest<HTMLElement>('button, .button, summary');
    if (!target || target.dataset.kpAnim || target.matches(':disabled, .modal-scrim, .no-spring')) return;
    const anim = classifyTarget(target);
    if (anim) target.dataset.kpAnim = anim;
  };

  document.addEventListener('pointerdown', onPointerDown, { passive: true });
  document.addEventListener('keydown', onKeyDown, { passive: true });
  document.addEventListener('pointerover', onPointerOver, { passive: true });

  return () => {
    document.removeEventListener('pointerdown', onPointerDown);
    document.removeEventListener('keydown', onKeyDown);
    document.removeEventListener('pointerover', onPointerOver);
  };
}
