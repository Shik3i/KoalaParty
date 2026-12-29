<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { api } from '#lib/api';
  import { forgetRoom, recentRooms as loadRecentRooms, reconcileRecentRooms, type RecentRoom } from '#lib/recentRooms';
  import KoalaSyncPromo from '#lib/KoalaSyncPromo.svelte';
  import LiveDemo from '#lib/LiveDemo.svelte';
  import { errorText, t } from '#lib/i18n';
  import { formatDuration, parseYouTubeInput } from '#lib/room';
  import Compass from 'phosphor-svelte/lib/Compass';
  import Broadcast from 'phosphor-svelte/lib/Broadcast';
  import InfinityIcon from 'phosphor-svelte/lib/Infinity';
  import UserCircle from 'phosphor-svelte/lib/UserCircle';
  import FilmSlate from 'phosphor-svelte/lib/FilmSlate';
  import ListPlus from 'phosphor-svelte/lib/ListPlus';
  import ShieldCheck from 'phosphor-svelte/lib/ShieldCheck';
  import GithubLogo from 'phosphor-svelte/lib/GithubLogo';
  import ArrowRight from 'phosphor-svelte/lib/ArrowRight';
  import Check from 'phosphor-svelte/lib/Check';
  import Minus from 'phosphor-svelte/lib/Minus';
  import QrCode from 'phosphor-svelte/lib/QrCode';
  import ChatsCircle from 'phosphor-svelte/lib/ChatsCircle';
  import ClockCounterClockwise from 'phosphor-svelte/lib/ClockCounterClockwise';
  import X from 'phosphor-svelte/lib/X';
  let roomCode = '';
  let creating = false;
  let error = '';
  const fmtRecentTime = (seconds: number) => formatDuration(seconds);
  let recentRooms: RecentRoom[] = [];
  let roomPreviews = new Map<string, { participants: number; status: string; position: number; thumbnail: string }>();
  $: hasInput = roomCode.trim().length > 0;
  onMount(async () => {
    if (new URLSearchParams(location.search).get('create') === '1') {
      history.replaceState(history.state, '', '/');
      void createRoom();
      return;
    }
    recentRooms = loadRecentRooms();
    if (!recentRooms.length) return;
    try {
      const previews = await api<
        Array<RecentRoom & { participants: number; status: string; position: number; thumbnail: string }>
      >('/api/rooms/previews', { method: 'POST', body: JSON.stringify({ ids: recentRooms.map((room) => room.id) }) });
      recentRooms = reconcileRecentRooms(previews);
      roomPreviews = new Map(previews.map((preview) => [preview.id, preview]));
    } catch {
      // Local shortcuts remain useful while the server is temporarily unavailable.
    }
  });
  async function createRoom(add = '') {
    creating = true;
    error = '';
    try {
      const room = await api<{ id: string }>('/api/rooms', { method: 'POST' });
      let copied = false;
      try {
        await navigator.clipboard.writeText(`${location.origin}/room/${room.id}`);
        copied = true;
      } catch {
        /* clipboard blocked */
      }
      try {
        sessionStorage.setItem('koalaparty.created', JSON.stringify({ id: room.id.toUpperCase(), copied }));
      } catch {
        /* sessionStorage unavailable */
      }
      await goto(`/room/${room.id}${add ? `?add=${encodeURIComponent(add)}` : ''}`);
    } catch (e) {
      error = errorText(e);
    } finally {
      creating = false;
    }
  }
  function joinOrCreate() {
    error = '';
    const value = roomCode.trim();
    if (!value) {
      createRoom();
      return;
    }
    const video = parseYouTubeInput(value);
    if (video.videos.length || video.playlistId) {
      createRoom(value);
      return;
    }
    let pathname: string;
    try {
      if (/^https?:\/\//i.test(value)) pathname = new URL(value).pathname;
      else pathname = value.split(/[?#]/)[0];
    } catch {
      pathname = value.split(/[?#]/)[0];
    }
    const short = pathname.match(/(?:^|\/)r\/([a-z0-9-]{3,32})\/?$/i);
    if (short) {
      goto(`/r/${short[1].toLowerCase()}`);
      return;
    }
    const match = pathname.match(/(?:room\/)?([A-Z2-7]{16})\/?$/i);
    if (!match) {
      error = $t('home.invalidInput');
      return;
    }
    goto(`/room/${match[1].toUpperCase()}`);
  }
</script>

<svelte:head><title>KoalaParty — {$t('home.title')}</title></svelte:head>
<main class="landing">
  <div class="hero-glow" aria-hidden="true"></div>
  <section class="hero">
    <div class="eyebrow">{$t('home.eyebrow')}</div>
    <h1>{$t('home.headline1')}<br /><span>{$t('home.headline2')}</span></h1>
    <p class="lede">{$t('home.lede')}</p>
    <div class="actions">
      <button type="button" class="hero-cta" onclick={() => createRoom()} disabled={creating}>
        {creating ? $t('home.creating') : $t('home.create')}<ArrowRight size={17} weight="bold" />
      </button>
      <a class="button ghost hero-cta" href="/discover"><Compass size={17} weight="bold" />{$t('home.browse')}</a>
    </div>
    <p class="warning">{$t('home.anonWarning')}</p>
  </section>
  <aside class="join panel">
    <div class="join-head">
      <img class="room-mark" src="/icons/koalaparty-192.png" alt="" />
      <div>
        <h2>{$t('home.joinTitle')}</h2>
        <p class="muted">{$t('home.joinBody')}</p>
      </div>
    </div>
    <form
      onsubmit={(e) => {
        e.preventDefault();
        joinOrCreate();
      }}
    >
      <label>
        {$t('home.joinLabel')}<input
          bind:value={roomCode}
          placeholder={$t('home.joinPlaceholder')}
          autocomplete="off"
        />
      </label><button type="submit" class:secondary={!hasInput} disabled={creating}>
        {creating
          ? $t('home.creating')
          : !hasInput
            ? $t('home.create')
            : parseYouTubeInput(roomCode).videos.length || parseYouTubeInput(roomCode).playlistId
              ? $t('home.startWithVideo')
              : $t('home.join')}<ArrowRight size={16} weight="bold" />
      </button>
    </form>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <div class="signals">
      <span><Broadcast size={14} weight="bold" />{$t('home.signalSync')}</span><span>
        <InfinityIcon size={14} weight="bold" />{$t('home.signalPermanent')}
      </span><span><UserCircle size={14} weight="bold" />{$t('home.signalAccount')}</span>
    </div>
  </aside>
</main>
{#if recentRooms.length > 0}
  <section class="recent" aria-labelledby="recent-rooms-title">
    <div class="section-heading">
      <div>
        <span class="eyebrow"><ClockCounterClockwise size={14} weight="bold" />{$t('home.recentEyebrow')}</span>
        <h2 id="recent-rooms-title">{$t('home.recentTitle')}</h2>
      </div>
    </div>
    <div class="recent-grid">
      {#each recentRooms as room (room.id)}
        <article class="recent-room panel">
          <a href={`/room/${room.id}`} aria-label={$t('home.openRoom', { room: room.label })}>
            <span class="room-code">{room.id}</span>
            <strong>{room.label}</strong>
            <span class="recent-title">{room.title || $t('home.readyToWatch')}</span>
            {#if roomPreviews.has(room.id)}{@const preview = roomPreviews.get(room.id)!}<span class="recent-meta">
                {$t(preview.status === 'playing' ? 'home.previewPlaying' : 'home.previewPaused', {
                  count: preview.participants,
                  time: fmtRecentTime(preview.position),
                })}
              </span>{/if}
          </a>
          <button
            class="ghost icon-button forget-btn"
            type="button"
            aria-label={$t('home.forgetRoom', { room: room.label })}
            title={$t('home.forget')}
            onclick={() => (recentRooms = forgetRoom(room.id))}
          >
            <X size={15} weight="bold" />
          </button>
        </article>
      {/each}
    </div>
  </section>
{/if}
<section class="showcase" aria-labelledby="showcase-title">
  <div class="showcase-copy">
    <span class="eyebrow">{$t('home.showcaseEyebrow')}</span>
    <h2 id="showcase-title">{$t('home.showcaseTitle')}</h2>
    <ol class="steps">
      <li>
        <span class="step-icon"><ListPlus size={19} weight="duotone" /></span>
        <div><b>{$t('home.step1')}</b><span>{$t('home.step1Body')}</span></div>
      </li>
      <li>
        <span class="step-icon"><QrCode size={19} weight="duotone" /></span>
        <div><b>{$t('home.step2')}</b><span>{$t('home.step2Body')}</span></div>
      </li>
      <li>
        <span class="step-icon"><ChatsCircle size={19} weight="duotone" /></span>
        <div><b>{$t('home.step3')}</b><span>{$t('home.step3Body')}</span></div>
      </li>
    </ol>
  </div>
  <LiveDemo />
</section>
<section class="compare" aria-labelledby="compare-title">
  <div class="compare-head">
    <h2 id="compare-title">{$t('home.compareTitle')}</h2>
    <p class="muted">{$t('home.compareBody')}</p>
  </div>
  <div class="compare-table" role="table" aria-label={$t('home.compareTitle')}>
    <div class="row head" role="row">
      <span role="columnheader"></span><span role="columnheader">KoalaParty</span><span role="columnheader">
        {$t('home.compareOthers')}
      </span>
    </div>
    {#each ['account', 'ads', 'tracking', 'chat', 'countdown', 'open'] as const as row (row)}<div
        class="row"
        role="row"
      >
        <span role="rowheader" class="metric">{$t(`home.compare.${row}`)}</span>
        <span role="cell" class="yes">
          <Check size={16} weight="bold" /><span class="sr-only">{$t('home.yes')}</span>
        </span>
        <span role="cell" class="other">
          <Minus size={15} weight="bold" /><small>{$t(`home.compare.${row}.others`)}</small>
        </span>
      </div>{/each}
  </div>
</section>
<section class="features-wrap" aria-label="Highlights">
  <div class="features">
    <article>
      <FilmSlate size={20} weight="duotone" /><b>{$t('home.feature1')}</b><span>{$t('home.feature1Body')}</span>
    </article>
    <article>
      <ListPlus size={20} weight="duotone" /><b>{$t('home.feature2')}</b><span>{$t('home.feature2Body')}</span>
    </article>
    <article>
      <ShieldCheck size={20} weight="duotone" /><b>{$t('home.feature3')}</b><span>{$t('home.feature3Body')}</span>
    </article>
    <article>
      <GithubLogo size={20} weight="duotone" /><b>{$t('home.feature4')}</b><span>{$t('home.feature4Body')}</span>
    </article>
  </div>
</section>
<KoalaSyncPromo />

<style>
  .landing {
    position: relative;
    overflow: clip;
    max-width: 1080px;
    margin: auto;
    padding: clamp(3rem, 8vw, 6rem) clamp(1rem, 4vw, 2.5rem) clamp(2.5rem, 6vw, 4.5rem);
    display: grid;
    grid-template-columns: 1.08fr 0.92fr;
    gap: clamp(2rem, 5vw, 4.5rem);
    align-items: center;
    min-height: min(640px, calc(100svh - 60px));
  }
  .hero-glow {
    position: absolute;
    inset: -25% -10% auto -10%;
    height: 60%;
    z-index: -1;
    pointer-events: none;
    background: radial-gradient(
      42% 55% at 24% 34%,
      color-mix(in srgb, var(--accent-primary) 13%, transparent),
      transparent 72%
    );
    filter: blur(46px);
    opacity: 0.85;
  }
  .eyebrow {
    text-transform: uppercase;
    letter-spacing: 0.1em;
    font-size: 0.72rem;
    font-weight: 760;
    color: var(--accent-primary);
    margin-bottom: 0.85rem;
  }
  .hero h1 {
    font-size: clamp(2.7rem, 6vw, 4.9rem);
    font-weight: 820;
    letter-spacing: -0.04em;
    line-height: 1.02;
    margin-bottom: 1.05rem;
  }
  .hero h1 span {
    color: var(--accent-primary);
  }
  .lede {
    max-width: 520px;
    font-size: clamp(0.98rem, 1.55vw, 1.12rem);
    color: var(--text-secondary);
    line-height: 1.6;
  }
  .actions {
    display: flex;
    gap: 0.55rem;
    flex-wrap: wrap;
    margin: 1.75rem 0 1.25rem;
  }
  .hero-cta {
    padding: 0.72rem 1.25rem;
    font-size: 0.94rem;
    border-radius: 999px;
  }
  .warning {
    font-size: 0.8rem;
    color: var(--text-muted);
    max-width: 490px;
    line-height: 1.5;
  }
  .join {
    padding: clamp(1.35rem, 2.8vw, 1.9rem);
    position: relative;
    overflow: hidden;
    min-width: 0;
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-panel);
    background: color-mix(in srgb, var(--surface-panel) 92%, transparent);
    transition: border-color 220ms ease;
  }
  .join:hover {
    border-color: var(--border-strong);
  }
  .join-head {
    display: flex;
    align-items: center;
    gap: 0.85rem;
    margin-bottom: 1.1rem;
  }
  .join h2 {
    font-size: 1.12rem;
    margin: 0 0 0.2rem;
  }
  .join .muted {
    font-size: 0.86rem;
    line-height: 1.45;
    margin: 0;
  }
  .room-mark {
    display: block;
    width: 2.6rem;
    height: 2.6rem;
    object-fit: contain;
    flex: 0 0 auto;
  }
  .join form {
    display: grid;
    gap: 0.75rem;
  }
  .join input {
    font-size: 0.88rem;
  }
  .join input::placeholder {
    font-size: 0.82rem;
  }
  .signals {
    border-top: 1px solid color-mix(in srgb, var(--border-subtle) 75%, transparent);
    margin-top: 1.25rem;
    padding-top: 0.85rem;
    display: flex;
    flex-wrap: wrap;
    gap: 0.45rem 0.9rem;
    color: var(--text-muted);
    font-size: 0.74rem;
  }
  .signals span {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
  }
  .signals :global(svg) {
    color: var(--accent-primary);
  }
  /* Showcase: open breathing room with one single focal mockup */
  .showcase {
    max-width: 1080px;
    margin: clamp(3rem, 7vw, 5.5rem) auto;
    padding: clamp(2.5rem, 6vw, 4.5rem) clamp(1rem, 4vw, 2.5rem) 0;
    border-top: 1px solid color-mix(in srgb, var(--border-subtle) 65%, transparent);
    display: grid;
    grid-template-columns: 0.82fr 1.18fr;
    gap: clamp(2rem, 5vw, 4rem);
    align-items: center;
  }
  .showcase h2,
  .compare h2 {
    font-size: clamp(1.5rem, 2.8vw, 2.1rem);
    letter-spacing: -0.03em;
    margin: 0.2rem 0 1.25rem;
  }
  .steps {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    gap: 1.15rem;
  }
  .steps li {
    display: flex;
    gap: 0.85rem;
    align-items: flex-start;
  }
  .steps li div {
    display: grid;
    gap: 0.16rem;
  }
  .steps li b {
    font-size: 0.95rem;
  }
  .steps li span:not(.step-icon) {
    color: var(--text-muted);
    font-size: 0.88rem;
    line-height: 1.5;
  }
  .step-icon {
    flex: 0 0 auto;
    width: 2.2rem;
    height: 2.2rem;
    display: grid;
    place-content: center;
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--accent-muted) 75%, transparent);
    color: var(--accent-primary);
  }
  /* Comparison: pure borderless hairline list — ZERO outer box */
  .compare {
    max-width: 1080px;
    margin: clamp(3.5rem, 7vw, 6rem) auto 0;
    padding: clamp(2.5rem, 6vw, 4.5rem) clamp(1rem, 4vw, 2.5rem) 0;
    border-top: 1px solid color-mix(in srgb, var(--border-subtle) 65%, transparent);
    display: grid;
    grid-template-columns: 0.72fr 1.28fr;
    gap: clamp(1.5rem, 5vw, 4rem);
    align-items: start;
  }
  .compare-head h2 {
    margin: 0 0 0.65rem;
  }
  .compare-head p {
    margin: 0;
    font-size: 0.94rem;
    line-height: 1.6;
    max-width: 24rem;
  }
  .compare-table {
    text-align: left;
  }
  .compare-table .row {
    display: grid;
    grid-template-columns: minmax(0, 1.2fr) 0.45fr minmax(0, 1fr);
    align-items: center;
    gap: 0.8rem;
    padding: 0.85rem 0;
    border-bottom: 1px solid color-mix(in srgb, var(--border-subtle) 75%, transparent);
    font-size: 0.9rem;
  }
  .compare-table .row.head {
    padding-top: 0;
    padding-bottom: 0.7rem;
    font-weight: 700;
    font-size: 0.72rem;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--text-muted);
    border-bottom-color: var(--border-subtle);
  }
  .compare-table .row:last-child {
    border-bottom: 0;
  }
  .compare-table .metric {
    font-weight: 560;
    color: var(--text-primary);
  }
  .compare-table .yes {
    color: var(--success);
  }
  .compare-table .other {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    color: var(--text-muted);
  }
  .compare-table small {
    font-size: 0.82rem;
  }
  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }
  /* Features: open, borderless 4-column editorial strip (fixes grey side-pillars) */
  .features-wrap {
    max-width: 1080px;
    margin: clamp(3rem, 6vw, 5rem) auto clamp(2.5rem, 5vw, 4rem);
    padding: 0 clamp(1rem, 4vw, 2.5rem);
  }
  .features {
    border-top: 1px solid color-mix(in srgb, var(--border-subtle) 65%, transparent);
    padding-top: clamp(2.2rem, 5vw, 3.2rem);
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: clamp(1.25rem, 3vw, 2.2rem);
  }
  .features article {
    display: grid;
    gap: 0.45rem;
    align-content: start;
  }
  .features article :global(svg) {
    color: var(--accent-primary);
    margin-bottom: 0.15rem;
  }
  .features b {
    font-size: 0.94rem;
    font-weight: 680;
  }
  .features span {
    color: var(--text-muted);
    font-size: 0.86rem;
    line-height: 1.55;
  }
  /* Recent rooms */
  .recent {
    max-width: 1080px;
    margin: 0 auto 2rem;
    padding: 0 clamp(1rem, 4vw, 2.5rem);
  }
  .section-heading {
    display: flex;
    align-items: end;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 0.9rem;
  }
  .section-heading .eyebrow {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    margin-bottom: 0.25rem;
  }
  .section-heading h2 {
    margin: 0;
    font-size: 1.25rem;
  }
  .recent-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
    gap: 0.65rem;
  }
  .recent-room {
    position: relative;
    padding: 0;
    overflow: hidden;
    transition:
      transform 220ms var(--ease-spring, cubic-bezier(0.34, 1.56, 0.64, 1)),
      border-color 180ms ease;
  }
  .recent-room:hover {
    transform: translateY(-2px);
    border-color: color-mix(in srgb, var(--accent-primary) 45%, var(--border-subtle));
  }
  .recent-room > a {
    display: grid;
    gap: 0.28rem;
    min-height: 112px;
    padding: 1rem 2.6rem 1rem 1.05rem;
    color: inherit;
    text-decoration: none;
  }
  .recent-room > a:hover strong {
    color: var(--accent-primary);
  }
  .room-code {
    color: var(--text-muted);
    font-family: ui-monospace, SFMono-Regular, monospace;
    font-size: 0.7rem;
    letter-spacing: 0.05em;
  }
  .recent-title {
    color: var(--text-muted);
    font-size: 0.84rem;
    line-height: 1.4;
  }
  .recent-meta {
    color: var(--accent-primary);
    font-size: 0.74rem;
    font-weight: 660;
  }
  .forget-btn {
    position: absolute;
    top: 0.55rem;
    right: 0.55rem;
    padding: 0.35rem;
    color: var(--text-muted);
  }
  @media (max-width: 860px) {
    .landing {
      grid-template-columns: minmax(0, 1fr);
      padding-top: 2.2rem;
      min-height: auto;
    }
    .landing > * {
      min-width: 0;
    }
    .features {
      grid-template-columns: 1fr 1fr;
    }
    .showcase,
    .compare {
      grid-template-columns: minmax(0, 1fr);
    }
    .compare-table .row {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .compare-table .row > :nth-child(3) {
      grid-column: 1 / -1;
      margin-top: -0.35rem;
    }
    .compare-table .row.head > :nth-child(3) {
      display: none;
    }
    .section-heading {
      align-items: start;
    }
  }
  @media (max-width: 480px) {
    .landing {
      padding-top: 1.6rem;
      gap: 1.4rem;
    }
    .hero h1 {
      font-size: clamp(2.35rem, 14vw, 3.6rem);
    }
    .join {
      border-radius: var(--radius-md);
    }
    .join-head {
      align-items: flex-start;
    }
    .features {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
