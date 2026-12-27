<script lang="ts">
  import ArrowsIn from 'phosphor-svelte/lib/ArrowsIn';
  import ArrowsOut from 'phosphor-svelte/lib/ArrowsOut';
  import CornersIn from 'phosphor-svelte/lib/CornersIn';
  import CornersOut from 'phosphor-svelte/lib/CornersOut';
  import Pause from 'phosphor-svelte/lib/Pause';
  import PictureInPicture from 'phosphor-svelte/lib/PictureInPicture';
  import Play from 'phosphor-svelte/lib/Play';
  import SkipForward from 'phosphor-svelte/lib/SkipForward';
  import Sparkle from 'phosphor-svelte/lib/Sparkle';
  import Moon from 'phosphor-svelte/lib/Moon';
  import SpeakerHigh from 'phosphor-svelte/lib/SpeakerHigh';
  import SpeakerLow from 'phosphor-svelte/lib/SpeakerLow';
  import SpeakerSlash from 'phosphor-svelte/lib/SpeakerSlash';
  import { t } from '#lib/i18n';
  import { formatDuration, type Snapshot } from '#lib/room';
  import AmbilightPopover from './AmbilightPopover.svelte';
  import SleepTimerPopover from './SleepTimerPopover.svelte';
  import { sleepTimer } from '#lib/sleepTimer';
  import { volume, muted, setVolume, toggleMute } from '#lib/volume';

  let {
    room,
    caps,
    commandPending,
    position,
    duration,
    rate,
    playing,
    heat,
    miniPlayer,
    fullscreen,
    theater,
    onTogglePlay,
    onSeek,
    onRate,
    onSkip,
    onVoteSkip,
    onFullscreen,
    onTheater,
    onMiniPlayer,
  }: {
    room: Snapshot;
    caps: Record<string, boolean>;
    commandPending: boolean;
    position: number;
    duration: number;
    rate: number;
    playing: boolean;
    heat: Record<number, number>;
    miniPlayer: boolean;
    fullscreen: boolean;
    theater: boolean;
    onTogglePlay: () => void;
    onSeek: (position: number) => void;
    onRate: (rate: number) => void;
    onSkip: () => void;
    onVoteSkip: () => void;
    onFullscreen: () => void;
    onTheater: () => void;
    onMiniPlayer: () => void;
  } = $props();

  const HEAT_BUCKET = 5;
  let ambilightOpen = $state(false);
  let sleepOpen = $state(false);

  function onSleepTrigger() {
    if (playing && caps['playback.play_pause']) {
      onTogglePlay();
    }
  }
  const pct = $derived(duration > 0 ? Math.min(100, (position / duration) * 100) : 0);
  // Reaction density along the timeline: where the room laughed, cheered or gasped.
  const heatBars = $derived.by(() => {
    if (duration <= 0) return [];
    const entries = Object.entries(heat).map(([bucket, count]) => [Number(bucket), count] as const);
    const peak = Math.max(1, ...entries.map(([, count]) => count));
    return entries
      .filter(([bucket]) => bucket * HEAT_BUCKET < duration)
      .map(([bucket, count]) => ({
        left: ((bucket * HEAT_BUCKET) / duration) * 100,
        width: Math.max(0.6, (HEAT_BUCKET / duration) * 100),
        height: 30 + (count / peak) * 70,
        count,
        time: formatDuration(bucket * HEAT_BUCKET),
      }));
  });
</script>

<div class="player-bar">
  <button
    class="play-toggle"
    aria-label={playing ? $t('player.pause') : $t('player.play')}
    onclick={onTogglePlay}
    disabled={commandPending || !caps['playback.play_pause'] || !room.playback.media}
  >
    {#if playing}<Pause size={18} weight="fill" />{:else}<Play size={18} weight="fill" />{/if}
  </button>
  <div class="volume-control" class:muted={$muted || $volume === 0}>
    <button
      type="button"
      class="secondary icon-button volume-btn"
      aria-label={$muted || $volume === 0 ? $t('player.unmute') : $t('player.mute')}
      title={$muted || $volume === 0 ? $t('player.unmute') : $t('player.mute')}
      onclick={toggleMute}
    >
      {#if $muted || $volume === 0}
        <SpeakerSlash size={17} weight="bold" />
      {:else if $volume < 50}
        <SpeakerLow size={17} weight="bold" />
      {:else}
        <SpeakerHigh size={17} weight="bold" />
      {/if}
    </button>
    <div class="volume-slider-wrap">
      <input
        type="range"
        class="volume-slider"
        min="0"
        max="100"
        step="1"
        value={$muted ? 0 : $volume}
        style="--vol-pct: {$muted ? 0 : $volume}%"
        aria-label={$t('player.volume')}
        oninput={(e) => setVolume(Number(e.currentTarget.value))}
      />
    </div>
  </div>
  <div class="scrubber-area">
    {#if room.playback.media}<div
        class="scrubber"
        role="progressbar"
        aria-label={$t('player.progress')}
        aria-valuemin="0"
        aria-valuemax={Math.max(1, Math.round(duration || position || 1))}
        aria-valuenow={Math.min(Math.max(0, Math.round(position)), Math.max(1, Math.round(duration || position || 1)))}
        aria-valuetext={duration > 0
          ? $t('player.progressOf', { position: formatDuration(position), duration: formatDuration(duration) })
          : formatDuration(position)}
      >
        {#if heatBars.length}<div class="heat" aria-hidden="true">
            {#each heatBars as bar (bar.left)}<span
                style={`left:${bar.left}%;width:${bar.width}%;height:${bar.height}%`}
                title={$t('player.heat', { count: bar.count, time: bar.time })}
              ></span>{/each}
          </div>{/if}
        <div class="scrubber-track">
          <div class="scrubber-fill" style="width:{pct}%"></div>
          <span class="scrubber-thumb" style="left:{pct}%" aria-hidden="true"></span>
          {#if caps['playback.seek'] && duration > 0}<input
              class="scrubber-input"
              type="range"
              min="0"
              max={Math.floor(duration)}
              step="1"
              value={Math.floor(Math.min(position, duration))}
              aria-label={$t('player.seekEveryone')}
              onchange={(event) => onSeek(Number(event.currentTarget.value))}
            />{/if}
        </div>
        <div class="scrubber-time">
          <span>{formatDuration(position)}</span><span>{duration > 0 ? formatDuration(duration) : '–:--'}</span>
        </div>
      </div>{:else}<p class="idle-note">{$t('player.idle')}</p>{/if}
  </div>
  {#if room.playback.media && !miniPlayer}<select
      class="speed-control"
      aria-label={$t('player.speed')}
      title={$t('player.speedHint')}
      value={rate}
      disabled={commandPending || !caps['playback.play_pause']}
      onchange={(event) => onRate(Number(event.currentTarget.value))}
    >
      {#each [0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2] as option}<option value={option}>{option}×</option>{/each}
    </select>{/if}
  {#if room.playback.media}{#if caps['queue.skip']}<button
        class="secondary bar-button"
        aria-label={$t('player.skipNext')}
        title={$t('player.skipNext')}
        onclick={onSkip}
        disabled={commandPending}
      >
        <SkipForward size={17} weight="fill" /><span class="bar-label">{$t('player.skip')}</span>
      </button>{:else if caps['queue.vote']}<button
        class="secondary bar-button"
        class:active={room.playback.skipVoted}
        aria-pressed={room.playback.skipVoted}
        title={$t('player.voteSkipHint')}
        onclick={onVoteSkip}
      >
        <SkipForward size={17} weight="fill" /><span>
          {$t('player.voteSkip', { votes: room.playback.skipVotes, needed: room.playback.skipNeeded })}
        </span>
      </button>{/if}{/if}
  <span class="bar-divider" aria-hidden="true"></span>
  <button
    class="ghost bar-button view-btn"
    aria-label={fullscreen ? $t('player.exitFullscreen') : $t('player.fullscreen')}
    title={$t('player.fullscreenHint')}
    onclick={onFullscreen}
  >
    {#if fullscreen}<CornersIn size={17} weight="bold" />{:else}<CornersOut size={17} weight="bold" />{/if}
  </button><button
    class="ghost bar-button view-btn theater-toggle"
    class:active={theater}
    aria-pressed={theater}
    aria-label={theater ? $t('player.exitTheater') : $t('player.theater')}
    title={theater ? $t('player.exitTheater') : $t('player.theater')}
    onclick={onTheater}
  >
    {#if theater}<ArrowsIn size={17} weight="bold" />{:else}<ArrowsOut size={17} weight="bold" />{/if}
  </button>
  <div class="ambilight-anchor">
    <button
      class="ghost bar-button view-btn"
      class:active={ambilightOpen}
      aria-pressed={ambilightOpen}
      aria-label={$t('ambilight.title')}
      title={$t('ambilight.title')}
      data-kp-anim="twinkle"
      onclick={() => (ambilightOpen = !ambilightOpen)}
    >
      <Sparkle size={17} weight={ambilightOpen ? 'fill' : 'bold'} />
    </button>
    {#if ambilightOpen}
      <AmbilightPopover onClose={() => (ambilightOpen = false)} />
    {/if}
  </div>
  <div class="sleep-anchor">
    <button
      class="ghost bar-button view-btn"
      class:active={sleepOpen || $sleepTimer.mode !== 'off'}
      aria-pressed={sleepOpen || $sleepTimer.mode !== 'off'}
      aria-label={$t('player.sleepTimer')}
      title={$t('player.sleepTimer')}
      data-kp-anim="rock"
      onclick={() => (sleepOpen = !sleepOpen)}
    >
      <Moon size={17} weight={$sleepTimer.mode !== 'off' ? 'fill' : 'bold'} />
    </button>
    {#if sleepOpen}
      <SleepTimerPopover onTrigger={onSleepTrigger} onClose={() => (sleepOpen = false)} />
    {/if}
  </div>
  <button
    class="ghost bar-button view-btn"
    class:active={miniPlayer}
    aria-pressed={miniPlayer}
    aria-label={miniPlayer ? $t('player.dock') : $t('player.mini')}
    title={miniPlayer ? $t('player.dock') : $t('player.mini')}
    onclick={onMiniPlayer}
  >
    <PictureInPicture size={17} weight={miniPlayer ? 'fill' : 'bold'} />
  </button>
</div>

<style>
  .ambilight-anchor,
  .sleep-anchor {
    position: relative;
    display: flex;
    align-items: center;
  }
  .player-bar {
    display: flex;
    align-items: center;
    gap: 0.42rem;
    position: relative;
    z-index: 5;
    padding: 0.42rem 0.55rem;
    border-radius: var(--radius-md);
    background: var(--surface-panel);
    border: 1px solid var(--border-subtle);
  }
  .play-toggle {
    flex: 0 0 auto;
    width: 2.5rem;
    height: 2.5rem;
    padding: 0;
    border-radius: 50%;
    box-shadow: none;
  }
  .bar-divider {
    width: 1px;
    height: 1.35rem;
    background: var(--border-subtle);
    margin-inline: 0.12rem;
    flex: 0 0 auto;
  }
  .volume-control {
    display: inline-flex;
    align-items: center;
    gap: 0.15rem;
    position: relative;
  }
  .volume-btn {
    padding: 0.46rem;
    border-radius: var(--radius-sm);
    background: transparent;
    border-color: transparent;
    color: var(--text-secondary);
  }
  .volume-btn:hover {
    background: var(--surface-hover);
    color: var(--text-primary);
  }
  .volume-slider-wrap {
    width: 0;
    opacity: 0;
    overflow: hidden;
    transition:
      width 220ms var(--ease-smooth, cubic-bezier(0.22, 1, 0.36, 1)),
      opacity 180ms ease;
    display: flex;
    align-items: center;
  }
  .volume-control:hover .volume-slider-wrap,
  .volume-control:focus-within .volume-slider-wrap {
    width: 90px;
    opacity: 1;
    margin-right: 0.3rem;
    padding-inline: 4px;
    overflow: visible;
  }
  .volume-slider {
    width: 82px;
    height: 18px;
    margin: 0;
    padding: 0;
    border: 0;
    background: transparent;
    box-shadow: none;
    accent-color: var(--accent-primary);
    cursor: pointer;
    appearance: none;
    -webkit-appearance: none;
  }
  .volume-slider::-webkit-slider-runnable-track {
    height: 4px;
    border-radius: 999px;
    background: linear-gradient(
      to right,
      var(--accent-primary) var(--vol-pct, 100%),
      var(--surface-hover) var(--vol-pct, 100%)
    );
  }
  .volume-slider::-webkit-slider-thumb {
    -webkit-appearance: none;
    appearance: none;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--accent-primary);
    border: 2px solid var(--surface-panel);
    box-shadow: 0 1px 4px rgba(0, 0, 0, 0.28);
    margin-top: -4px;
    transition: transform 160ms var(--ease-spring, cubic-bezier(0.34, 1.56, 0.64, 1));
  }
  .volume-slider:hover::-webkit-slider-thumb,
  .volume-slider:focus-visible::-webkit-slider-thumb {
    transform: scale(1.22);
  }
  .volume-slider::-moz-range-track {
    height: 4px;
    border-radius: 999px;
    background: var(--surface-hover);
  }
  .volume-slider::-moz-range-progress {
    height: 4px;
    border-radius: 999px;
    background: var(--accent-primary);
  }
  .volume-slider::-moz-range-thumb {
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--accent-primary);
    border: 2px solid var(--surface-panel);
    box-shadow: 0 1px 4px rgba(0, 0, 0, 0.28);
  }
  .scrubber-area {
    flex: 1;
    min-width: 0;
    padding: 0 0.4rem;
  }
  .scrubber {
    position: relative;
  }
  .heat {
    position: absolute;
    left: 0;
    right: 0;
    bottom: calc(100% - 0.85rem);
    height: 1rem;
    pointer-events: none;
  }
  .heat span {
    position: absolute;
    bottom: 0;
    border-radius: 3px 3px 0 0;
    background: linear-gradient(to top, color-mix(in srgb, var(--accent-primary) 72%, transparent), transparent);
    opacity: 0.78;
  }
  .scrubber-track {
    position: relative;
    height: 5px;
    border-radius: 999px;
    background: var(--surface-hover);
    transition: height 140ms ease;
  }
  .scrubber-fill {
    height: 100%;
    border-radius: 999px;
    background: linear-gradient(90deg, var(--accent-primary), var(--accent-hover));
    transition: width 0.5s linear;
  }
  .scrubber-thumb {
    position: absolute;
    top: 50%;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--accent-primary);
    border: 2px solid var(--surface-panel);
    box-shadow: 0 1px 4px rgba(0, 0, 0, 0.28);
    transform: translate(-50%, -50%) scale(0);
    pointer-events: none;
    transition: transform 160ms var(--ease-spring, cubic-bezier(0.34, 1.56, 0.64, 1));
  }
  .scrubber-area:hover .scrubber-thumb,
  .scrubber-area:focus-within .scrubber-thumb {
    transform: translate(-50%, -50%) scale(1);
  }
  .scrubber-input {
    position: absolute;
    inset: -9px 0;
    width: 100%;
    height: calc(100% + 18px);
    opacity: 0;
    cursor: pointer;
    margin: 0;
    padding: 0;
  }
  @media (pointer: coarse) {
    .scrubber-input {
      inset: -19px 0;
      height: calc(100% + 38px);
    }
  }
  .scrubber-area:hover .scrubber-track {
    height: 7px;
  }
  .scrubber-time {
    display: flex;
    justify-content: space-between;
    margin-top: 0.3rem;
    font-size: 0.69rem;
    color: var(--text-muted);
    font-variant-numeric: tabular-nums;
  }
  .idle-note {
    margin: 0;
    font-size: 0.8rem;
    color: var(--text-muted);
  }
  .bar-button {
    position: relative;
    flex: 0 0 auto;
    padding: 0.44rem 0.52rem;
    border-radius: var(--radius-sm);
  }
  .view-btn.active {
    color: var(--accent-primary);
    background: var(--accent-muted);
  }
  .view-btn.active::after {
    content: '';
    position: absolute;
    bottom: 2px;
    left: 50%;
    width: 4px;
    height: 4px;
    border-radius: 50%;
    background: var(--accent-primary);
    transform: translateX(-50%);
  }
  .bar-button.active:not(.view-btn) {
    color: var(--accent-primary);
    border-color: var(--accent-primary);
  }
  .speed-control {
    flex: 0 0 4.3rem;
    width: 4.3rem;
    padding: 0.36rem 0.35rem;
    border-radius: var(--radius-sm);
    border: 1px solid transparent;
    background: transparent;
    color: var(--text-secondary);
    font: inherit;
    font-size: 0.8rem;
    font-weight: 660;
    cursor: pointer;
    text-align: center;
  }
  .speed-control:hover {
    background: var(--surface-hover);
    border-color: var(--border-subtle);
    color: var(--text-primary);
  }
  .speed-control:disabled {
    cursor: default;
    opacity: 0.5;
  }
  @media (max-width: 1180px) {
    .bar-label {
      display: none;
    }
  }
  @media (max-width: 580px) {
    .volume-slider-wrap,
    .bar-divider {
      display: none !important;
    }
    .player-bar {
      gap: 0.25rem;
      padding: 0.38rem 0.42rem;
    }
    .play-toggle {
      width: 2.35rem;
      height: 2.35rem;
    }
    .bar-button {
      padding: 0.42rem 0.44rem;
    }
    .theater-toggle {
      display: none;
    }
    .speed-control {
      flex-basis: 3.9rem;
      width: 3.9rem;
    }
  }
  @media (max-width: 400px) {
    .player-bar {
      gap: 0.16rem;
    }
    .bar-button {
      padding: 0.38rem 0.36rem;
    }
  }
</style>
