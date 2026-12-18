<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import { t } from '$lib/i18n';
  import { initialMascot, mascotReducer, type MascotEvent, type MascotState } from '$lib/mascot';

  // Events in, koala out. The page passes the playback status and every reaction it receives.
  let { status, reaction = null }: { status: string; reaction?: { id: string; emoji: string } | null } = $props();

  let koala: MascotState = $state.raw(initialMascot());
  // untrack: an effect reacts to its input, not to the koala it changes.
  function send(event: MascotEvent) {
    untrack(() => {
      koala = mascotReducer(koala, event);
    });
  }
  let lastReaction = '';

  $effect(() => {
    send({ type: 'playback', status, at: Date.now() });
  });
  $effect(() => {
    if (reaction && reaction.id !== lastReaction) {
      lastReaction = reaction.id;
      send({ type: 'reaction', emoji: reaction.emoji, at: Date.now() });
    }
  });
  const timer = setInterval(() => send({ type: 'tick', at: Date.now() }), 500);
  onDestroy(() => clearInterval(timer));
</script>

<div class="mascot" data-mood={koala.mood} role="img" aria-label={$t(`mascot.${koala.mood}`)}>
  <span class="mascot-koala" aria-hidden="true">🐨</span>
  {#if koala.mood === 'sleepy'}<span class="mascot-badge" aria-hidden="true">💤</span>{/if}
  {#if koala.mood === 'laughing'}<span class="mascot-badge" aria-hidden="true">😂</span>{/if}
  {#if koala.mood === 'cheering'}<span class="mascot-badge" aria-hidden="true">🎉</span>{/if}
  {#if koala.mood === 'surprised'}<span class="mascot-badge" aria-hidden="true">❗</span>{/if}
  {#if koala.mood === 'waiting'}<span class="mascot-badge" aria-hidden="true">⏳</span>{/if}
</div>

<style>
  .mascot {
    position: absolute;
    left: 0.75rem;
    bottom: 0.75rem;
    font-size: 2rem;
    line-height: 1;
    pointer-events: none;
    filter: drop-shadow(0 1px 2px rgb(0 0 0 / 0.5));
    transition: transform 0.2s ease;
  }
  .mascot-badge {
    position: absolute;
    top: -0.6rem;
    right: -0.8rem;
    font-size: 1rem;
  }
  .mascot[data-mood='watching'] .mascot-koala {
    display: inline-block;
    transform: rotate(-4deg);
  }
  .mascot[data-mood='cheering'] .mascot-koala,
  .mascot[data-mood='laughing'] .mascot-koala {
    display: inline-block;
    animation: mascot-bounce 0.5s ease-in-out 3;
  }
  .mascot[data-mood='sleepy'] {
    opacity: 0.7;
  }
  @keyframes mascot-bounce {
    50% {
      transform: translateY(-0.35rem);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .mascot-koala {
      animation: none !important;
    }
  }
</style>
