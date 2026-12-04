<script lang="ts">
  import { ambilight, extractPalette } from '$lib/ambilight';

  let {
    thumbnail = null,
    videoId = null,
    playing = false,
  }: {
    thumbnail?: string | null;
    videoId?: string | null;
    playing?: boolean;
  } = $props();

  let palette = $state<[string, string, string, string]>(['#00e5ff', '#a855f7', '#ff7a00', '#10b981']);

  // Only the mode matters for sampling: dragging the intensity/blur sliders must
  // not re-run the effect (and refetch the thumbnail) on every input event.
  const adaptive = $derived($ambilight.mode === 'dynamic-thumbnail');
  // JSON string quoting is valid CSS string syntax and keeps quotes in a URL from
  // breaking out of url().
  const thumbnailUrl = $derived(thumbnail ? `url(${JSON.stringify(thumbnail)})` : '');

  $effect(() => {
    if (!adaptive) return;
    let active = true;
    void extractPalette(thumbnail || '', videoId || 'koala').then((colors) => {
      if (active) palette = colors;
    });
    return () => {
      active = false;
    };
  });
</script>

{#if $ambilight.mode !== 'off'}
  <div
    class="ambient-container"
    class:paused={!playing}
    aria-hidden="true"
    style="--blur: {$ambilight.blur}px; --opacity: {$ambilight.intensity};"
  >
    {#if $ambilight.mode === 'thumbnail' && thumbnail}
      {#key thumbnail}
        <div class="ambient ambient-thumb" style:background-image={thumbnailUrl}></div>
      {/key}
    {:else if $ambilight.mode === 'static'}
      <div class="ambient ambient-static" class:playing style="--color: {$ambilight.color};"></div>
    {:else if $ambilight.mode === 'dynamic-thumbnail'}
      <div
        class="ambient ambient-adaptive"
        class:playing
        style="--c1: {palette[0]}; --c2: {palette[1]}; --c3: {palette[2]}; --c4: {palette[3]};"
      ></div>
    {:else}
      <!-- Dynamic Aurora -->
      <div class="ambient ambient-aurora" class:playing>
        <div class="aurora-blob aurora-1"></div>
        <div class="aurora-blob aurora-2"></div>
        <div class="aurora-blob aurora-3"></div>
      </div>
    {/if}
  </div>
{/if}

<style>
  /* Registered so palette changes between videos cross-fade instead of jumping
     (gradients themselves are not interpolable, typed custom properties are). */
  @property --c1 {
    syntax: '<color>';
    inherits: false;
    initial-value: #00e5ff;
  }
  @property --c2 {
    syntax: '<color>';
    inherits: false;
    initial-value: #a855f7;
  }
  @property --c3 {
    syntax: '<color>';
    inherits: false;
    initial-value: #ff7a00;
  }
  @property --c4 {
    syntax: '<color>';
    inherits: false;
    initial-value: #10b981;
  }

  .ambient-container {
    /* The glow needs room to fade out: a masked element is clipped to its own box,
       so blur spill-over past the edge would end in a hard rectangular line. */
    --spread: calc(var(--blur, 52px) * 1.25);
    position: absolute;
    inset: calc(var(--spread) * -1);
    z-index: -1;
    pointer-events: none;
    user-select: none;
    overflow: visible;
    opacity: 1;
    transition: opacity 0.9s ease;
  }

  /* Paused: the glow settles down instead of competing with the paused frame. */
  .ambient-container.paused {
    opacity: 0.6;
  }

  .ambient {
    position: absolute;
    inset: 0;
    filter: blur(var(--blur, 52px)) saturate(1.6);
    opacity: var(--opacity, 0.75);
    transform: scale(1.04) translateZ(0);
    backface-visibility: hidden;
    /* Soft rounded-rectangle falloff that reaches zero exactly at the box edge. */
    --fade-x: linear-gradient(to right, transparent, #000 var(--spread), #000 calc(100% - var(--spread)), transparent);
    --fade-y: linear-gradient(to bottom, transparent, #000 var(--spread), #000 calc(100% - var(--spread)), transparent);
    mask-image: var(--fade-x), var(--fade-y);
    mask-composite: intersect;
    -webkit-mask-image: var(--fade-x), var(--fade-y);
    -webkit-mask-composite: source-in;
    transition: opacity 0.4s ease;
  }

  /* 1. Thumbnail mode */
  .ambient-thumb {
    background-size: cover;
    background-position: center;
    animation: glowIn 0.9s ease both;
  }

  /* 2. Static Custom Color */
  .ambient-static {
    background: radial-gradient(
      ellipse at center,
      var(--color) 0%,
      color-mix(in srgb, var(--color) 70%, transparent) 45%,
      transparent 80%
    );
  }

  .ambient-static.playing {
    animation: breathe 7s ease-in-out infinite alternate;
  }

  /* 3. Adaptive Video-Thumbnail Mode */
  .ambient-adaptive {
    background:
      radial-gradient(circle at 10% 15%, var(--c1) 0%, transparent 62%),
      radial-gradient(circle at 90% 15%, var(--c2) 0%, transparent 62%),
      radial-gradient(circle at 15% 85%, var(--c3) 0%, transparent 62%),
      radial-gradient(circle at 85% 85%, var(--c4) 0%, transparent 62%);
    transition:
      --c1 1.4s ease,
      --c2 1.4s ease,
      --c3 1.4s ease,
      --c4 1.4s ease,
      opacity 0.6s ease;
  }

  /* Transform-only motion: animating filter would re-rasterise the whole blurred
     layer every frame. */
  .ambient-adaptive.playing {
    will-change: transform;
    animation: pulseAdaptive 9s ease-in-out infinite alternate;
  }

  @keyframes pulseAdaptive {
    0% {
      transform: scale(1.03) rotate(0deg);
    }
    50% {
      transform: scale(1.08) rotate(1deg);
    }
    100% {
      transform: scale(1.03) rotate(-1deg);
    }
  }

  @keyframes breathe {
    from {
      transform: scale(1.02);
    }
    to {
      transform: scale(1.07);
    }
  }

  @keyframes glowIn {
    from {
      opacity: 0;
    }
  }

  /* 4. Dynamic Aurora Mode */
  .aurora-blob {
    position: absolute;
    inset: -15%;
    border-radius: 50%;
    mix-blend-mode: screen;
    animation-play-state: paused;
  }

  .aurora-1 {
    background: radial-gradient(circle at 25% 30%, #00e5ff 0%, transparent 65%);
    animation: floatBlob1 14s ease-in-out infinite alternate paused;
  }

  .aurora-2 {
    background: radial-gradient(circle at 75% 70%, #a855f7 0%, transparent 65%);
    animation: floatBlob2 18s ease-in-out infinite alternate paused;
  }

  .aurora-3 {
    background: radial-gradient(circle at 60% 25%, #ff5722 0%, transparent 65%);
    animation: floatBlob3 12s ease-in-out infinite alternate paused;
  }

  .ambient-aurora.playing .aurora-blob {
    will-change: transform;
    animation-play-state: running;
  }

  @keyframes floatBlob1 {
    0% {
      transform: translate(0, 0) scale(1);
    }
    50% {
      transform: translate(6%, 5%) scale(1.12);
    }
    100% {
      transform: translate(-4%, 8%) scale(0.95);
    }
  }

  @keyframes floatBlob2 {
    0% {
      transform: translate(0, 0) scale(1);
    }
    50% {
      transform: translate(-8%, -6%) scale(1.18);
    }
    100% {
      transform: translate(5%, -4%) scale(1.05);
    }
  }

  @keyframes floatBlob3 {
    0% {
      transform: translate(0, 0) scale(1);
    }
    50% {
      transform: translate(5%, -7%) scale(1.08);
    }
    100% {
      transform: translate(-6%, 4%) scale(1.15);
    }
  }

  /* Light themes: screen-blended neon on white reads as a dirty halo; keep it softer. */
  :global([data-theme='light']) .ambient {
    filter: blur(var(--blur, 52px)) saturate(1.35);
    opacity: calc(var(--opacity, 0.75) * 0.8);
  }

  @media (prefers-color-scheme: light) {
    :global(:root:not([data-theme='dark'])) .ambient {
      filter: blur(var(--blur, 52px)) saturate(1.35);
      opacity: calc(var(--opacity, 0.75) * 0.8);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .ambient,
    .aurora-blob {
      animation: none !important;
    }
    .ambient-adaptive {
      transition: opacity 0.6s ease;
    }
  }
</style>
