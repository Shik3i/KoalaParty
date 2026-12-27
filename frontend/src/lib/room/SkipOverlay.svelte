<script lang="ts">
  import SkipForward from 'phosphor-svelte/lib/SkipForward';
  import X from 'phosphor-svelte/lib/X';
  import { t } from '#lib/i18n';
  import type { QueueItem } from '#lib/room';

  // Fullscreen only: the room's player bar is not part of the fullscreen element,
  // so this overlay is the single skip affordance there. It stays available while
  // a video plays and turns into a loud call-to-action once the outro (or the end
  // screen) is showing — the moment people actually want to move on.
  let {
    item,
    remaining = null,
    windowSeconds = null,
    outro = false,
    pending = false,
    onSkip,
    onDismiss,
  }: {
    item: QueueItem;
    remaining?: number | null;
    windowSeconds?: number | null;
    outro?: boolean;
    pending?: boolean;
    onSkip: () => void;
    onDismiss: () => void;
  } = $props();

  const seconds = $derived(remaining === null ? null : Math.max(1, Math.ceil(remaining)));
  // Share of the end window still left, drives the countdown bar (1 → 0).
  const progress = $derived(
    remaining === null || !windowSeconds ? null : Math.min(1, Math.max(0, remaining / windowSeconds)),
  );
  const urgent = $derived(outro || (seconds !== null && seconds <= 20));
  const caption = $derived(
    outro ? $t('player.outroDetected') : seconds !== null ? $t('player.nextIn', { seconds }) : $t('player.upNext'),
  );
</script>

<div class="skip-overlay" class:urgent>
  <button
    type="button"
    class="skip-card"
    aria-label={$t('player.skipTo', { title: item.media.title })}
    title={$t('player.skipTo', { title: item.media.title })}
    onclick={onSkip}
    disabled={pending}
  >
    <span class="thumb" aria-hidden="true">
      {#if item.media.thumbnail}
        <img src={item.media.thumbnail} alt="" />
      {:else}
        <SkipForward size={26} weight="fill" />
      {/if}
    </span>
    <span class="text">
      <small>{caption}</small>
      <b>{item.media.title}</b>
    </span>
    <span class="action">
      <SkipForward size={20} weight="fill" />
      <span>{$t('player.skipNow')}</span>
    </span>
    {#if urgent && progress !== null}
      <span class="countdown" aria-hidden="true" style:transform="scaleX({progress})"></span>
    {/if}
  </button>
  <button
    class="hide"
    type="button"
    aria-label={$t('player.skipHide')}
    title={$t('player.skipHide')}
    onclick={onDismiss}
  >
    <X size={13} weight="bold" />
  </button>
</div>

<style>
  .skip-overlay {
    position: absolute;
    right: clamp(0.75rem, 2vw, 1.6rem);
    /* Clear of YouTube's own control row and its fullscreen/"more videos" buttons,
       which sit in the bottom ~150 px of the embed. */
    bottom: clamp(10rem, 18vh, 12rem);
    z-index: 8;
    width: min(460px, calc(100vw - 2rem));
    pointer-events: auto;
    animation: skip-in 0.24s ease-out;
    /* The card is always dark (it sits on video), but light themes use a deep accent:
       lift it towards white so text and the call-to-action keep their contrast. */
    --skip-accent: color-mix(in oklab, var(--accent-primary, #62e7a2) 62%, #fff);
  }
  .skip-card {
    display: flex;
    align-items: center;
    gap: 0.7rem;
    width: 100%;
    padding: 0.6rem 0.7rem;
    text-align: left;
    color: #fff;
    background: rgba(8, 14, 11, 0.88);
    border: 1px solid rgba(255, 255, 255, 0.16);
    border-radius: 14px;
    box-shadow: 0 14px 38px rgba(0, 0, 0, 0.5);
    backdrop-filter: blur(14px);
    cursor: pointer;
    position: relative;
    overflow: hidden;
    transition:
      transform 0.16s ease,
      border-color 0.16s ease,
      background 0.16s ease,
      padding 0.2s ease;
  }
  .skip-card:hover:not(:disabled),
  .skip-card:focus-visible {
    transform: translateY(-2px);
    border-color: var(--skip-accent);
    background: rgba(10, 18, 13, 0.9);
  }
  .skip-card:disabled {
    cursor: default;
    opacity: 0.7;
  }
  .thumb {
    display: grid;
    place-items: center;
    width: 62px;
    height: 40px;
    flex: 0 0 auto;
    overflow: hidden;
    border-radius: 8px;
    background: rgba(255, 255, 255, 0.1);
    color: var(--skip-accent);
    transition:
      width 0.2s ease,
      height 0.2s ease;
  }
  .thumb img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .text {
    display: grid;
    gap: 0.1rem;
    min-width: 0;
    flex: 1;
  }
  .text small {
    font-size: 0.68rem;
    font-weight: 800;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--skip-accent);
  }
  .text b {
    font-size: 0.92rem;
    font-weight: 650;
    line-height: 1.25;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .action {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    flex: 0 0 auto;
    padding: 0.55rem 0.8rem;
    border-radius: 10px;
    background: rgba(255, 255, 255, 0.12);
    font-size: 0.85rem;
    font-weight: 700;
  }
  .hide {
    position: absolute;
    top: -0.55rem;
    right: -0.55rem;
    display: grid;
    place-items: center;
    width: 1.75rem;
    height: 1.75rem;
    padding: 0;
    border-radius: 999px;
    border: 1px solid rgba(255, 255, 255, 0.22);
    background: rgba(8, 14, 11, 0.9);
    color: #fff;
    cursor: pointer;
  }
  .hide:hover,
  .hide:focus-visible {
    background: rgba(24, 34, 28, 0.95);
    border-color: rgba(255, 255, 255, 0.5);
  }
  /* Invisible hit area so the small round button stays easy to tap. */
  .hide::after {
    content: '';
    position: absolute;
    inset: -0.5rem;
  }
  .countdown {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    height: 3px;
    background: var(--skip-accent);
    transform-origin: left center;
    transition: transform 0.5s linear;
  }
  /* Outro / end screen: make the button impossible to miss. */
  .urgent .skip-card {
    padding: 0.85rem 0.9rem;
    border-color: var(--skip-accent);
    box-shadow:
      0 18px 46px rgba(0, 0, 0, 0.55),
      0 0 0 2px color-mix(in srgb, var(--skip-accent) 35%, transparent);
    animation: skip-glow 2.4s ease-in-out infinite;
  }
  .urgent .thumb {
    width: 104px;
    height: 64px;
  }
  .urgent .text small {
    font-size: 0.74rem;
  }
  .urgent .text b {
    font-size: 1.05rem;
  }
  .urgent .action {
    padding: 0.8rem 1.15rem;
    background: var(--skip-accent);
    color: #05160d;
    font-size: 1rem;
  }
  @keyframes skip-glow {
    50% {
      box-shadow:
        0 18px 46px rgba(0, 0, 0, 0.55),
        0 0 0 4px color-mix(in srgb, var(--skip-accent) 22%, transparent),
        0 0 32px color-mix(in srgb, var(--skip-accent) 30%, transparent);
    }
  }
  @keyframes skip-in {
    from {
      opacity: 0;
      transform: translateY(10px);
    }
    to {
      opacity: 1;
      transform: none;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .skip-overlay {
      animation: none;
    }
    .skip-card,
    .thumb,
    .countdown {
      transition: none;
    }
    .urgent .skip-card {
      animation: none;
    }
  }
  @media (max-width: 640px) {
    .skip-overlay {
      right: 0.6rem;
      bottom: 7rem;
      width: calc(100vw - 1.2rem);
    }
    .urgent .thumb {
      width: 66px;
      height: 44px;
    }
  }
</style>
