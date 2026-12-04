<script lang="ts">
  import { SkipForward, X } from 'phosphor-svelte';
  import { t } from '$lib/i18n';
  import type { QueueItem } from '$lib/room';

  // Fullscreen only: the room's player bar is not part of the fullscreen element,
  // so this overlay is the single skip affordance there. It stays available while
  // a video plays and turns into a loud call-to-action once the outro (or the end
  // screen) is showing — the moment people actually want to move on.
  let {
    item,
    remaining = null,
    outro = false,
    pending = false,
    onSkip,
    onDismiss,
  }: {
    item: QueueItem;
    remaining?: number | null;
    outro?: boolean;
    pending?: boolean;
    onSkip: () => void;
    onDismiss: () => void;
  } = $props();

  const seconds = $derived(remaining === null ? null : Math.max(1, Math.ceil(remaining)));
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
    bottom: clamp(4.5rem, 9vh, 6.5rem);
    z-index: 8;
    width: min(460px, calc(100vw - 2rem));
    pointer-events: auto;
    animation: skip-in 0.24s ease-out;
  }
  .skip-card {
    display: flex;
    align-items: center;
    gap: 0.7rem;
    width: 100%;
    padding: 0.6rem 0.7rem;
    text-align: left;
    color: #fff;
    background: rgba(8, 14, 11, 0.78);
    border: 1px solid rgba(255, 255, 255, 0.16);
    border-radius: 14px;
    box-shadow: 0 14px 38px rgba(0, 0, 0, 0.5);
    backdrop-filter: blur(14px);
    cursor: pointer;
    transition:
      transform 0.16s ease,
      border-color 0.16s ease,
      background 0.16s ease;
  }
  .skip-card:hover:not(:disabled),
  .skip-card:focus-visible {
    transform: translateY(-2px);
    border-color: var(--accent-primary, #62e7a2);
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
    color: var(--accent-primary, #62e7a2);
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
    color: var(--accent-primary, #62e7a2);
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
    top: -0.45rem;
    right: -0.45rem;
    display: grid;
    place-items: center;
    width: 1.5rem;
    height: 1.5rem;
    padding: 0;
    border-radius: 999px;
    border: 1px solid rgba(255, 255, 255, 0.22);
    background: rgba(8, 14, 11, 0.9);
    color: #fff;
    cursor: pointer;
  }
  .hide:hover {
    background: rgba(24, 34, 28, 0.95);
  }
  /* Outro / end screen: make the button impossible to miss. */
  .urgent .skip-card {
    padding: 0.85rem 0.9rem;
    border-color: var(--accent-primary, #62e7a2);
    box-shadow:
      0 18px 46px rgba(0, 0, 0, 0.55),
      0 0 0 2px color-mix(in srgb, var(--accent-primary, #62e7a2) 35%, transparent);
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
    background: var(--accent-primary, #62e7a2);
    color: #05160d;
    font-size: 1rem;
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
    .skip-card {
      transition: none;
    }
  }
  @media (max-width: 640px) {
    .skip-overlay {
      right: 0.6rem;
      bottom: 4.2rem;
      width: calc(100vw - 1.2rem);
    }
    .urgent .thumb {
      width: 66px;
      height: 44px;
    }
  }
</style>
