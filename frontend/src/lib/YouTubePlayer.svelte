<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import Play from 'phosphor-svelte/lib/Play';
  import Warning from 'phosphor-svelte/lib/Warning';
  import Hourglass from 'phosphor-svelte/lib/Hourglass';
  import SkipForward from 'phosphor-svelte/lib/SkipForward';
  import SpeakerHigh from 'phosphor-svelte/lib/SpeakerHigh';
  import {
    softDriftThreshold,
    driftAction,
    nudgeDone,
    nudgeRateFor,
    nextSeekLead,
    activeSponsorSegment,
    mergeSponsorSegments,
    resolveProgrammaticSeek,
    sponsorSegmentKey,
    HARD_SEEK_COOLDOWN_MS,
    PROGRAMMATIC_SEEK_SETTLE_MS,
    SPONSOR_SKIP_COOLDOWN_MS,
    type ProgrammaticSeek,
    isCurrentVideoError,
    isLocalTimelineJump,
    isRetryablePlayerError,
    isStableTimelineState,
    isUnboundedTimeline,
    isWrappedEndedPlayback,
    normalizedDuration,
    PLAYER_STATE,
    playerErrorMessage,
    shouldRecoverPlayback,
    stateChangeAction,
    timelineJump,
    timelineRecoveryJump,
  } from '#lib/playerSync';
  import { createDiagnosticEvent, type DiagnosticEvent } from '#lib/diagnostics';
  import { loadYouTubeAPI } from '#lib/youtubeApi';
  import { t, tNow } from '#lib/i18n';
  import type { SponsorSegment } from '#lib/room';
  import { volume, muted } from '#lib/volume';
  import { get } from 'svelte/store';
  import { suppressCaptionsEnabled } from '#lib/preferences';
  let {
    enabled = false,
    videoId = null,
    mediaId = null,
    playbackRevision = 0,
    syncRequest = 0,
    status = 'paused',
    position = 0,
    positionAt = 0,
    rate = 1,
    segments = [],
    canControl = true,
    canSeek = true,
    hasQueue = false,
    onPlay = () => {},
    onPause = () => {},
    onSeek = () => {},
    onRate = () => {},
    onSponsorSkip = () => {},
    onEnded = () => {},
    onSkip = undefined,
    onDuration = () => {},
    onDiagnostics = () => {},
    onDiagnosticEvent = () => {},
    onPresence = () => {},
    showEmpty = true,
    preload = false,
  }: {
    enabled?: boolean;
    videoId?: string | null;
    mediaId?: string | null;
    playbackRevision?: number;
    syncRequest?: number;
    status?: string;
    position?: number;
    positionAt?: number;
    rate?: number;
    segments?: SponsorSegment[];
    canControl?: boolean;
    canSeek?: boolean;
    hasQueue?: boolean;
    onPlay?: (position: number) => void;
    onPause?: (position: number) => void;
    onSeek?: (position: number) => void;
    onRate?: (rate: number, position: number) => void;
    onSponsorSkip?: (segment: SponsorSegment) => void;
    onEnded?: (mediaId: string, position: number, duration: number) => void;
    onSkip?: ((mediaId: string) => void) | undefined;
    onDuration?: (duration: number) => void;
    onDiagnostics?: (diagnostics: { drift: number; state: string; correctedAt: number | null }) => void;
    onDiagnosticEvent?: (event: DiagnosticEvent) => void;
    onPresence?: (state: 'playing' | 'paused' | 'buffering' | 'blocked' | 'idle') => void;
    showEmpty?: boolean;
    // A countdown is running: load and buffer the paused video so everyone can
    // start the moment it ends.
    preload?: boolean;
  } = $props();
  let host: HTMLDivElement;
  // Tell the room what this viewer's player is doing so others can see who is
  // still buffering or needs to tap for sound.
  $effect(() => {
    onPresence(
      !videoId
        ? 'idle'
        : autoplayBlocked
          ? 'blocked'
          : playerState === BUFFERING
            ? 'buffering'
            : playerState === PLAYING
              ? 'playing'
              : 'paused',
    );
  });
  let player = $state<any>(null);
  let disposed = false;
  let loading = $state(false);
  let failed = $state(false);
  let ready = $state(false);
  let lastVideo: string | null = null;
  let lastMediaId = $state<string | null>(null);
  let confirmedVideo: string | null = null;
  let playerError = $state('');
  let playerErrorCode = $state<number | null>(null);
  let playerState = $state<number | null>(null);

  // The server is authoritative. `status`/`position`/`positionAt` describe the last
  // confirmed playback change: at `positionAt` (client clock) the media was at
  // `position`, advancing since then only while `status === 'playing'`. We never
  // re-baseline on unrelated snapshots, so the expected position stays correct.
  const { PLAYING, PAUSED, BUFFERING } = PLAYER_STATE;
  const POLL_MS = 500;
  const READY_TIMEOUT_MS = 15_000;
  const START_TIMEOUT_MS = 10_000;
  const TIMELINE_RECOVERY_MS = 1_200;
  const SEEK_JUMP = 1.5; // discontinuity in the player's own timeline => local scrub
  const DRIFT_MAX = 1.8; // divergence from the expected server position => realign
  let guardUntil = 0; // suppress the monitor right after we drive the player
  let localSeekUntil = 0; // suppress drift correction while our own seek round-trips
  let localControlUntil = 0; // do not undo a local play/pause while its command is in flight
  let softDriftSince: number | null = null; // when a moderate drift was first seen
  let lastSoftCorrection = 0;
  let lastHardSeekAt = 0;
  let pendingSeek: ProgrammaticSeek | null = null;
  // eslint-disable-next-line svelte/prefer-svelte-reactivity -- non-reactive internal cooldown map
  const skippedSegments = new Map<string, number>();
  let seekLead = 0; // learned buffering lag for seeks while playing
  let measureSeekResidual = false;
  let prevTime = 0; // last observed media time (for discontinuity detection)
  let prevWall = 0; // wall clock at prevTime
  let previousTimelineState: number | null = null;
  let timelineRecoveryUntil = 0;
  const BACKGROUND_RETRY_MS = 4_000;
  let backgroundRetryAt = 0; // next allowed playVideo retry while the tab is hidden

  $effect(() => {
    if (!player || !ready) return;
    try {
      if ($muted || $volume === 0) {
        player.mute?.();
      } else {
        player.unMute?.();
        player.setVolume?.($volume);
      }
    } catch {}
  });
  let monitor: ReturnType<typeof setTimeout> | null = null;
  // Browsers can block autoplay with sound until the tab has a user gesture. Never
  // work around that by muting media: retry with sound, then ask for one explicit
  // play gesture if the browser still refuses it.
  let autoplayTimer: ReturnType<typeof setTimeout> | null = null;
  let readyTimer: ReturnType<typeof setTimeout> | null = null;
  let watchdogTimer: ReturnType<typeof setTimeout> | null = null;
  let retryTimer: ReturnType<typeof setTimeout> | null = null;
  let autoplayGeneration = 0;
  let watchdogGeneration = 0;
  let retryGeneration = 0;
  let retryCount = 0;
  let loadToken = 0;
  let playerGeneration = 0;
  let autoplayBlocked = $state(false);
  let correctedAt: number | null = null;
  let endedMediaId: string | null = null;
  let initialLoadPosition: number | null = null;
  let initialLoadRevision = 0;
  let handledSyncRequest = 0;
  // Buffering a video that waits for a countdown: loaded, then paused at once.
  let preloading = false;
  let preloadTarget = 0;
  // A temporary speed-up or slow-down that catches up a small drift.
  let nudgeRate = 0;
  let nudgeStart = 0;
  let nudgeStartDrift = 0;
  // Set once this player ignored a rate request repeatedly; small drift is then sought away.
  let nudgeUnsupported = false;
  let nudgeFailures = 0;
  let lastBufferedFraction = 0;
  let playingSinceZeroDuration = 0;
  let lastDiagKey = '';
  let lastSnapTarget = -1;
  let lastSnapLanded = -1;
  let snapBackoffUntil = 0;
  let captionsSuppressedVideo = '';

  function suppressCaptions(force = false) {
    if (!player || !get(suppressCaptionsEnabled)) return;
    if (!force && lastVideo && captionsSuppressedVideo === lastVideo) return;
    try {
      player.unloadModule?.('captions');
      player.unloadModule?.('cc');
      player.setOption?.('captions', 'track', {});
      player.setOption?.('cc', 'track', {});
    } catch {
      /* harmless if module not ready */
    }
  }

  function emitDiagnostic(event: string, details: Record<string, string | number | boolean | null> = {}) {
    onDiagnosticEvent(
      createDiagnosticEvent('player', event, {
        videoId: lastVideo,
        mediaId: lastMediaId,
        playbackRevision,
        status,
        ready,
        playerState,
        online: typeof navigator === 'undefined' ? null : navigator.onLine,
        visible: typeof document === 'undefined' ? null : document.visibilityState === 'visible',
        ...details,
      }),
    );
  }

  function clearRecoveryTimers() {
    autoplayGeneration += 1;
    watchdogGeneration += 1;
    retryGeneration += 1;
    if (autoplayTimer) clearTimeout(autoplayTimer);
    if (readyTimer) clearTimeout(readyTimer);
    if (watchdogTimer) clearTimeout(watchdogTimer);
    if (retryTimer) clearTimeout(retryTimer);
    autoplayTimer = null;
    readyTimer = null;
    watchdogTimer = null;
    retryTimer = null;
  }

  function isVisible(): boolean {
    return typeof document === 'undefined' || document.visibilityState === 'visible';
  }
  function currentTime(): number {
    return player?.getCurrentTime?.() ?? 0;
  }
  function guard(ms = 1200) {
    // Never shorten an existing, longer guard: a short guard (e.g. applying the rate
    // or retrying autoplay) must not cut the 3s video-load window short.
    guardUntil = Math.max(guardUntil, Date.now() + ms);
  }
  function programmaticSeekTo(target: number, guardMs = 1800) {
    const now = Date.now();
    const clamped = Math.max(0, target);
    pendingSeek = { target: clamped, expiresAt: now + PROGRAMMATIC_SEEK_SETTLE_MS };
    guard(guardMs);
    player.seekTo(clamped, true);
    prevTime = clamped;
    prevWall = now;
  }
  function markSegmentsCovered(target: number, until = Date.now() + SPONSOR_SKIP_COOLDOWN_MS) {
    if (!segments.length) return;
    for (const seg of mergeSponsorSegments(segments)) {
      if (target >= seg.start && target <= seg.end + 4) {
        skippedSegments.set(sponsorSegmentKey(seg), until);
        skippedSegments.set(sponsorSegmentKey({ start: seg.rawStart, end: seg.rawEnd }), until);
      }
    }
  }
  // Where the media should be right now according to the server. While playing the
  // media advances `rate` seconds per wall-clock second, so scale elapsed time by it.
  function expectedPosition(): number {
    if (status !== 'playing') return Math.max(0, position);
    return Math.max(0, position + ((Date.now() - positionAt) / 1000) * (rate || 1));
  }

  // Ask the player to start, then verify it actually did. Autoplay retries always
  // preserve sound; a browser rejection requires an explicit viewer gesture.
  function requestPlay() {
    if (status !== 'playing' || currentMediaEnded()) {
      autoplayBlocked = false;
      return;
    }
    // Starting playback is our own programmatic action. Guard the resulting state
    // changes so a blocked autoplay (reported as PAUSED) is not relayed to the room
    // as a real pause — otherwise pressing play on an already-loaded video would stop
    // it for everyone whose tab has no user gesture yet.
    guard();
    player.playVideo?.();
    scheduleAutoplayCheck();
    scheduleStartWatchdog('play_request');
  }

  function currentMediaEnded(): boolean {
    return !!lastMediaId && endedMediaId === lastMediaId;
  }

  function reportNaturalEnd(endPosition: number, duration: number, event = 'ended') {
    if (!lastMediaId || endedMediaId === lastMediaId) return;
    endedMediaId = lastMediaId;
    autoplayBlocked = false;
    emitDiagnostic(event);
    clearRecoveryTimers();
    onEnded(lastMediaId, endPosition, duration);
  }

  function recoverPlayback(reason: string) {
    const state = player?.getPlayerState?.();
    if (Date.now() < localControlUntil) {
      emitDiagnostic('recovery_skipped', { reason, state: state ?? null, localCommandPending: true });
      return;
    }
    if (!shouldRecoverPlayback(status, !!lastVideo, state, currentMediaEnded())) {
      emitDiagnostic('recovery_skipped', { reason, state: state ?? null });
      return;
    }
    emitDiagnostic('recovery_requested', { reason, state: state ?? null });
    requestPlay();
  }

  function forceResync(reason: string) {
    if (!player || !ready || !lastVideo) return;
    if (currentMediaEnded()) {
      emitDiagnostic('recovery_skipped', { reason, state: PLAYER_STATE.ENDED });
      return;
    }
    localSeekUntil = 0;
    localControlUntil = 0;
    measureSeekResidual = false;
    const target = expectedPosition();
    const drift = currentTime() - target;
    applyRate();
    if (Math.abs(drift) > 0.25) {
      programmaticSeekTo(target, 1800);
      correctedAt = Date.now();
    } else {
      guard();
    }
    emitDiagnostic('forced_resync', { reason, drift });
    if (status === 'playing') recoverPlayback(reason);
    else if (!preloading && player.getPlayerState?.() !== PAUSED && player.getPlayerState?.() !== PLAYER_STATE.ENDED) {
      player.pauseVideo?.();
    }
    onDiagnostics({ drift: 0, state: status === 'playing' ? 'playing' : 'paused', correctedAt });
  }

  function scheduleStartWatchdog(reason: string) {
    if (watchdogTimer) clearTimeout(watchdogTimer);
    if (status !== 'playing' || !lastVideo) return;
    const token = loadToken;
    const generation = ++watchdogGeneration;
    watchdogTimer = setTimeout(() => {
      watchdogTimer = null;
      if (
        disposed ||
        generation !== watchdogGeneration ||
        token !== loadToken ||
        !player ||
        status !== 'playing' ||
        !lastVideo
      )
        return;
      const state = player.getPlayerState?.();
      if (state === PLAYING || state === PAUSED || autoplayBlocked) return;
      // Background starts are slow, not broken: re-arm instead of reloading the
      // video or showing an error nobody sees. The monitor retries meanwhile.
      if (!isVisible()) {
        scheduleStartWatchdog(reason);
        return;
      }
      if (state === BUFFERING) {
        const loaded = Number(player.getVideoLoadedFraction?.() ?? 0);
        if (Number.isFinite(loaded) && loaded > lastBufferedFraction + 0.01) {
          lastBufferedFraction = loaded;
          scheduleStartWatchdog('buffering_progress');
          return;
        }
      }
      emitDiagnostic('stalled', { reason, state: state ?? null });
      if (retryCount < 1) {
        retryCurrentVideo('start_watchdog');
      } else {
        playerError = tNow('playerError.notStarted');
        playerErrorCode = null;
      }
    }, START_TIMEOUT_MS);
  }

  function scheduleAutoplayCheck() {
    if (autoplayTimer) clearTimeout(autoplayTimer);
    const generation = ++autoplayGeneration;
    // A single snapshot is fragile: a slow network shows BUFFERING before PLAYING,
    // while a blocked autoplay stays UNSTARTED/CUED/PAUSED. Poll a few times and
    // retry only with sound; KoalaParty must never mute the viewer's media.
    const check = (attempt: number) => {
      autoplayTimer = null;
      if (disposed || generation !== autoplayGeneration || !player || status !== 'playing') return;
      const state = player.getPlayerState?.();
      if (state === PLAYING) {
        autoplayBlocked = false;
        return;
      }
      if (state === BUFFERING && attempt < 3) {
        autoplayTimer = setTimeout(() => check(attempt + 1), 500);
        return;
      }
      // loadVideoById can briefly retain ENDED/CUED/PAUSED from the previous media.
      // Retry the new item explicitly, but never revive the media that truly ended.
      if (attempt < 3 && !currentMediaEnded()) {
        guard();
        emitDiagnostic('autoplay_retry_unmuted', { state: state ?? null });
        player.playVideo?.();
        autoplayTimer = setTimeout(() => check(attempt + 1), 600);
        return;
      }
      if (currentMediaEnded()) return;
      // A hidden tab is not an autoplay refusal: YouTube's own timers are
      // throttled there and the start simply takes longer. The monitor keeps
      // retrying in the background; the gesture prompt is only for visible tabs.
      if (!isVisible()) {
        emitDiagnostic('autoplay_deferred_hidden', { state: state ?? null });
        return;
      }
      autoplayBlocked = true;
      emitDiagnostic('autoplay_requires_gesture', { state: state ?? null });
    };
    autoplayTimer = setTimeout(() => check(0), 450);
  }

  function retryCurrentVideo(reason = 'manual') {
    if (!player || !ready || !lastVideo) {
      retryInitialization();
      return;
    }
    retryCount += 1;
    loadToken += 1;
    clearRecoveryTimers();
    playerError = '';
    playerErrorCode = null;
    confirmedVideo = null;
    endedMediaId = null;
    captionsSuppressedVideo = '';
    guard(3000);
    emitDiagnostic('retry', { reason, retryCount });
    const request = { videoId: lastVideo, startSeconds: Math.max(0, expectedPosition()) };
    initialLoadPosition = request.startSeconds;
    initialLoadRevision = playbackRevision;
    if (status === 'playing') {
      player.loadVideoById(request);
      scheduleAutoplayCheck();
      scheduleStartWatchdog('retry');
    } else {
      player.cueVideoById(request);
    }
    suppressCaptions(true);
  }
  function resumeAutoplay() {
    autoplayBlocked = false;
    if (status !== 'playing' || currentMediaEnded()) return;
    emitDiagnostic('autoplay_gesture');
    requestPlay();
  }
  // Bring the player's playback speed in line with the authoritative rate. Guarded so
  // the resulting onPlaybackRateChange is recognised as our own and not relayed back.
  function applyRate() {
    nudgeRate = 0;
    const target = rate || 1;
    if (Math.abs((player.getPlaybackRate?.() ?? 1) - target) > 0.01) {
      guard();
      player.setPlaybackRate?.(target);
    }
  }

  function loadedAtEnd(): boolean {
    const duration = normalizedDuration(player?.getDuration?.() ?? 0);
    return (
      initialLoadPosition !== null &&
      duration > 0 &&
      initialLoadPosition >= duration - Math.max(1, Math.min(5, duration * 0.01))
    );
  }
  function iframeVideoIs(id: string | null) {
    return !!id && player?.getVideoData?.()?.video_id === id;
  }
  // A preloading video pauses once its first data arrived (or it started): it
  // keeps downloading while paused and starts without delay after the countdown.
  // Pausing at the very first BUFFERING signal would cancel the download.
  let preloadTimer: ReturnType<typeof setInterval> | null = null;
  function startPreloadWatch() {
    stopPreloadWatch();
    const startedAt = Date.now();
    preloadTimer = setInterval(() => {
      if (!preloading || !player || Date.now() - startedAt > 8000) {
        stopPreloadWatch();
        return;
      }
      const state = player.getPlayerState?.();
      const loaded = player.getVideoLoadedFraction?.() ?? 0;
      if (iframeVideoIs(lastVideo) && (state === PLAYING || (state === BUFFERING && loaded > 0))) finishPreload();
    }, 50);
  }
  function stopPreloadWatch() {
    if (preloadTimer) clearInterval(preloadTimer);
    preloadTimer = null;
  }
  function finishPreload() {
    preloading = false;
    stopPreloadWatch();
    guard(1500);
    player.pauseVideo?.();
    if (Math.abs(currentTime() - preloadTarget) > 0.3) {
      programmaticSeekTo(preloadTarget, 1800);
    } else {
      prevTime = preloadTarget;
      prevWall = Date.now();
    }
    emitDiagnostic('preloaded');
  }

  function endNudge() {
    if (!nudgeRate) return;
    nudgeRate = 0;
    guard();
    player?.setPlaybackRate?.(rate || 1);
  }

  type YTWindow = Window & { YT?: any };
  async function loadAPI() {
    await loadYouTubeAPI();
  }
  async function initialize() {
    if (!enabled || !videoId || disposed) return;
    const initializationVideo = videoId;
    const generation = ++playerGeneration;
    loading = true;
    failed = false;
    emitDiagnostic('initialize_started');
    try {
      await loadAPI();
    } catch {
      if (disposed || generation !== playerGeneration) return;
      loading = false;
      failed = true;
      playerError = tNow('playerError.loadFailed');
      emitDiagnostic('initialize_failed', { message: playerError });
      return;
    }
    if (disposed || generation !== playerGeneration || !enabled || videoId !== initializationVideo) {
      loading = false;
      return;
    }
    const w = window as YTWindow;
    try {
      const mount = document.createElement('div');
      // The IFrame API owns and replaces this mount node; reset only its dedicated host.
      // eslint-disable-next-line svelte/no-dom-manipulating
      host.replaceChildren(mount);
      player = new w.YT.Player(mount, {
        host: 'https://www.youtube-nocookie.com',
        // cc_load_policy: 0 stops us forcing captions on. Whether captions still appear
        // then depends on the viewer's own YouTube/browser caption preference, which we
        // cannot override; unloadModule below is a best-effort hide on top of that.
        playerVars: { origin: location.origin, rel: 0, cc_load_policy: 0, iv_load_policy: 3 },
        events: {
          onReady: () => {
            if (generation !== playerGeneration || disposed) return;
            if (readyTimer) clearTimeout(readyTimer);
            readyTimer = null;
            loading = false;
            failed = false;
            // No `allow` rewrite here: a permissions policy is fixed when the iframe
            // loads, and the IFrame API already grants autoplay and picture-in-picture.
            // Ensure origin referrer is sent so YouTube embeds pass error 153 verification.
            try {
              player.getIframe?.()?.setAttribute('referrerpolicy', 'strict-origin-when-cross-origin');
            } catch {}
            suppressCaptions(true);
            ready = true;
            try {
              if ($muted || $volume === 0) player.mute?.();
              else {
                player.unMute?.();
                player.setVolume?.($volume);
              }
            } catch {}
            emitDiagnostic('ready');
            sync();
          },
          onApiChange: () => {
            if (generation !== playerGeneration || disposed) return;
            suppressCaptions();
          },
          onAutoplayBlocked: () => {
            if (generation !== playerGeneration || disposed) return;
            emitDiagnostic('autoplay_blocked');
            autoplayBlocked = status === 'playing' && !currentMediaEnded();
          },
          onStateChange: (e: any) => {
            if (generation === playerGeneration && !disposed) {
              if (e?.data === PLAYING || e?.data === BUFFERING) {
                suppressCaptions();
                if (e?.data === PLAYING && lastVideo) {
                  captionsSuppressedVideo = lastVideo;
                }
              }
              handleStateChange(e.data);
            }
          },
          onPlaybackRateChange: (e: any) => {
            if (generation === playerGeneration && !disposed) handleRateChange(e.data);
          },
          onError: (e: any) => {
            if (generation !== playerGeneration || disposed) return;
            const iframeVideo = player?.getVideoData?.()?.video_id ?? '';
            // The IFrame API exposes no event-local video ID. Ignore an error when
            // the iframe is still reporting a different media item; that is a late
            // callback from the previous load and must not cover the replacement.
            // During the first error callback getVideoData() can still be empty, so
            // an empty ID is accepted for the current request and remains visible
            // until a successful PLAYING event clears it.
            if (!isCurrentVideoError(lastVideo, iframeVideo)) return;
            const code = Number(e?.data);
            playerErrorCode = Number.isFinite(code) ? code : null;
            emitDiagnostic('error', { code: playerErrorCode });
            if (isRetryablePlayerError(code) && (status === 'playing' || code === 2) && retryCount < 1) {
              playerError = tNow('playerError.retrying');
              if (retryTimer) clearTimeout(retryTimer);
              const retry = ++retryGeneration;
              retryTimer = setTimeout(() => {
                retryTimer = null;
                if (retry === retryGeneration) retryCurrentVideo('player_error');
              }, 450);
            } else {
              playerError = playerErrorMessage(code);
            }
          },
        },
      });
      readyTimer = setTimeout(() => {
        readyTimer = null;
        if (generation !== playerGeneration || ready || disposed) return;
        failed = true;
        loading = false;
        playerError = tNow('playerError.initTimeout');
        emitDiagnostic('ready_timeout');
        player?.destroy?.();
        player = null;
      }, READY_TIMEOUT_MS);
    } catch {
      loading = false;
      failed = true;
      player = null;
      playerError = tNow('playerError.initFailed');
      emitDiagnostic('initialize_failed', { message: playerError });
    }
  }
  // React to the local viewer operating the native player chrome and forward the
  // gesture to the server. If the viewer lacks the capability, snap the player
  // back to the authoritative state instead of emitting.
  function handleStateChange(state: number) {
    playerState = state;
    if (preloading && state === PLAYING && iframeVideoIs(lastVideo)) {
      finishPreload();
      return;
    }
    const iframeVideo = player?.getVideoData?.()?.video_id ?? '';
    if (iframeVideo === lastVideo && (state === PLAYING || state === PAUSED)) {
      confirmedVideo = lastVideo;
    }
    if (state === PLAYING) {
      autoplayBlocked = false;
      playerError = '';
      playerErrorCode = null;
      retryCount = 0;
      if (watchdogTimer) clearTimeout(watchdogTimer);
      watchdogTimer = null;
      watchdogGeneration += 1;
      endedMediaId = null;
      emitDiagnostic('playing');
    } else if (state === BUFFERING && status === 'playing') {
      timelineRecoveryUntil = Math.max(timelineRecoveryUntil, Date.now() + TIMELINE_RECOVERY_MS);
      emitDiagnostic('buffering');
      scheduleStartWatchdog('buffering');
    }
    const action = stateChangeAction({
      state,
      serverStatus: status,
      guarded: Date.now() < guardUntil,
      ready,
      hasVideo: !!lastVideo,
      // A video loaded at its very end may report ENDED before it ever played;
      // that is still this media's natural end.
      videoMatches: iframeVideo === lastVideo && (confirmedVideo === lastVideo || loadedAtEnd()),
      currentTime: currentTime(),
      duration: normalizedDuration(player?.getDuration?.() ?? 0),
      canControl,
    });
    switch (action) {
      case 'ended':
        reportNaturalEnd(currentTime(), normalizedDuration(player?.getDuration?.() ?? 0));
        return;
      case 'emit-play':
        localControlUntil = Date.now() + 4000;
        onPlay(currentTime());
        return;
      case 'emit-pause':
        localControlUntil = Date.now() + 4000;
        onPause(currentTime());
        return;
      case 'snap-pause':
        guard();
        player.pauseVideo?.();
        return;
      case 'snap-play':
        guard();
        player.playVideo?.();
        return;
    }
  }
  // The local viewer changed playback speed through the native player menu. Forward it
  // if they may control playback, otherwise snap back to the authoritative rate. A
  // change inside the guard window is our own setPlaybackRate echo and is ignored.
  function handleRateChange(newRate: number) {
    if (!ready || !lastVideo || Date.now() < guardUntil) return;
    if (nudgeRate && Math.abs(newRate - nudgeRate) < 0.01) return;
    if (Math.abs(newRate - (rate || 1)) < 0.01) return;
    if (canControl) onRate(newRate, currentTime());
    else {
      guard();
      player.setPlaybackRate?.(rate || 1);
    }
  }
  function startMonitor() {
    stopMonitor();
    prevTime = currentTime();
    prevWall = Date.now();
    scheduleMonitor();
  }
  function scheduleMonitor() {
    if (!player || !ready || !lastVideo || disposed) return;
    const delay = document.visibilityState === 'visible' ? POLL_MS : 2_000;
    monitor = setTimeout(() => {
      monitor = null;
      try {
        tick();
      } catch (error) {
        emitDiagnostic('monitor_error', { message: error instanceof Error ? error.message : 'unknown' });
      } finally {
        scheduleMonitor();
      }
    }, delay);
  }
  function stopMonitor() {
    if (monitor) clearTimeout(monitor);
    monitor = null;
  }
  function retryInitialization() {
    clearRecoveryTimers();
    loadToken += 1;
    playerGeneration += 1;
    player?.destroy?.();
    // Rebuild the dedicated third-party mount after destroy() removed its iframe.
    // eslint-disable-next-line svelte/no-dom-manipulating
    host?.replaceChildren();
    player = null;
    ready = false;
    loading = false;
    failed = false;
    playerError = '';
    playerErrorCode = null;
    emitDiagnostic('initialize_retry');
    void initialize();
  }
  // YouTube exposes no "seeked" event. We distinguish a local scrub (a discontinuity
  // in the player's OWN timeline) from ordinary drift (divergence from the server's
  // expected position). The first is broadcast; the second is silently corrected.
  let reportedDuration = 0;
  function tick() {
    if (!player || !ready || !lastVideo) return;
    const now = Date.now();
    const t = currentTime();
    const state = player.getPlayerState?.();
    const previousState = previousTimelineState;
    previousTimelineState = state;
    if (state === BUFFERING) {
      timelineRecoveryUntil = Math.max(timelineRecoveryUntil, now + TIMELINE_RECOVERY_MS);
    }
    const rawDuration = player.getDuration?.() ?? 0;
    const duration = normalizedDuration(rawDuration);
    if (duration > 0 && Math.abs(duration - reportedDuration) > 0.5) {
      reportedDuration = duration;
      onDuration(duration);
    }
    if (currentMediaEnded()) return;
    // Live streams expose an absolute timeline (for example several million
    // seconds since the stream began), not the room-relative VOD position. A
    // drift correction against that value seeks the live stream back to 0 every
    // polling interval, which looks like a two-second loop to every viewer.
    if (isUnboundedTimeline(rawDuration, t)) {
      prevTime = t;
      prevWall = now;
      onDiagnostics({ drift: 0, state: 'live', correctedAt });
      return;
    }
    if (rawDuration === 0 && state === PLAYING) {
      if (!playingSinceZeroDuration) playingSinceZeroDuration = now;
      if (now - playingSinceZeroDuration >= 3_000) {
        prevTime = t;
        prevWall = now;
        onDiagnostics({ drift: 0, state: 'live', correctedAt });
        return;
      }
    } else {
      playingSinceZeroDuration = 0;
    }
    if (now < guardUntil) {
      // Programmatic seeks set their target baseline before entering BUFFERING.
      // Keep it until YouTube reports a stable timeline again; buffering may
      // temporarily expose 0 or another unrelated position.
      if (isStableTimelineState(state)) {
        const res = resolveProgrammaticSeek(pendingSeek, t, true, now);
        if (res.status === 'settled') {
          pendingSeek = null;
          prevTime = t;
          prevWall = now;
        } else if (res.status === 'none') {
          prevTime = t;
          prevWall = now;
        }
      }
      return;
    }
    if (pendingSeek) {
      const res = resolveProgrammaticSeek(pendingSeek, t, isStableTimelineState(state), now);
      if (res.status === 'settled') {
        // Our programmatic seek landed on a keyframe within tolerance: adopt the
        // actual landed position so the next poll never emits a phantom user seek.
        pendingSeek = null;
        prevTime = t;
        prevWall = now;
        return;
      }
      if (res.status === 'pending') return;
      // Expired without landing near target: if YouTube keeps snapping back to the
      // same keyframe (large GOP), back off briefly instead of thrashing.
      if (Math.abs(t - pendingSeek.target) > DRIFT_MAX) {
        if (Math.abs(pendingSeek.target - lastSnapTarget) < 2 && Math.abs(t - lastSnapLanded) < 1) {
          snapBackoffUntil = now + 15_000;
        }
        lastSnapTarget = pendingSeek.target;
        lastSnapLanded = t;
      }
      pendingSeek = null;
      prevTime = t;
      prevWall = now;
      return;
    }
    // In a hidden tab a start can stall in UNSTARTED/CUED/PAUSED (throttled
    // iframe, deferred autoplay) and no state change ever arrives to recover
    // it. Retry slowly until the room's video actually plays, instead of
    // waiting for the viewer to open the tab again.
    if (
      !isVisible() &&
      now >= backgroundRetryAt &&
      now >= localControlUntil &&
      shouldRecoverPlayback(status, true, state, false)
    ) {
      backgroundRetryAt = now + BACKGROUND_RETRY_MS;
      emitDiagnostic('background_retry', { state: state ?? null });
      requestPlay();
      return;
    }
    // A load beyond the end can stay BUFFERING at zero indefinitely. The
    // requested load anchor (not an ordinary seek) and matching metadata let
    // us finish it before waiting for a stable timeline that never arrives.
    if (
      initialLoadPosition !== null &&
      player.getVideoData?.()?.video_id === lastVideo &&
      isWrappedEndedPlayback(status, t, initialLoadPosition, duration)
    ) {
      initialLoadPosition = null;
      guard();
      player.pauseVideo?.();
      reportNaturalEnd(duration, duration, 'ended_after_reload');
      return;
    }
    if (isStableTimelineState(state) && duration > 0 && player.getVideoData?.()?.video_id === lastVideo) {
      initialLoadPosition = null;
    }
    const playing = state === PLAYING;
    const expectedNow = expectedPosition();
    // SponsorBlock: while BOTH the viewer and the room are playing (and any countdown
    // has finished), jump atomically over any merged segment the current time falls in.
    // Every segment has a cooldown + keyframe-safe settling window so a keyframe snap
    // or a stale race can NEVER ping-pong or re-trigger the same segment in a loop.
    if (playing && status === 'playing' && (!positionAt || now >= positionAt) && segments.length) {
      const seg = activeSponsorSegment(segments, t, skippedSegments, now);
      if (seg && expectedNow >= seg.start - 5 && expectedNow < seg.end - 0.4) {
        const rawEnd = duration > 0 ? Math.min(seg.end, duration) : seg.end;
        const skipUntil = now + SPONSOR_SKIP_COOLDOWN_MS;
        skippedSegments.set(sponsorSegmentKey(seg), skipUntil);
        skippedSegments.set(sponsorSegmentKey({ start: seg.rawStart, end: seg.rawEnd }), skipUntil);
        measureSeekResidual = false;
        programmaticSeekTo(rawEnd, 2500);
        onSponsorSkip({ start: seg.rawStart, end: seg.rawEnd, category: seg.category });
        return;
      }
    }
    // Preserve the last stable sample while YouTube buffers. A native seek also
    // enters BUFFERING, so overwriting the baseline here makes the seek invisible
    // and lets drift correction snap the viewer back to the old server position.
    if (!isStableTimelineState(state)) return;
    const elapsed = (now - prevWall) / 1000;
    const recovering = previousState === BUFFERING || now < timelineRecoveryUntil;
    const jump = recovering
      ? timelineRecoveryJump(t, prevTime, elapsed, playing, rate || 1)
      : timelineJump(t, prevTime, elapsed, playing, rate || 1);
    prevTime = t;
    prevWall = now;
    if (isLocalTimelineJump(state, jump, SEEK_JUMP)) {
      measureSeekResidual = false;
      if (canSeek) {
        onSeek(t);
        localSeekUntil = now + 4000;
      } else {
        programmaticSeekTo(expectedPosition(), 1800);
      }
      return;
    }
    // Give a genuine buffering recovery time to settle before applying drift
    // correction. Local seeks have already been emitted above.
    if (recovering) return;
    if (now < localSeekUntil || (state !== PLAYING && state !== PAUSED)) return;
    const expected = expectedPosition();
    if (isWrappedEndedPlayback(status, t, expected, duration)) {
      guard();
      player.pauseVideo?.();
      reportNaturalEnd(duration, duration, 'ended_after_reload');
      return;
    }
    const drift = t - expected;
    if (measureSeekResidual && state === PLAYING) {
      measureSeekResidual = false;
      seekLead = nextSeekLead(seekLead, drift);
    }
    const diagState =
      state === BUFFERING ? 'buffering' : state === PLAYING ? 'playing' : state === PAUSED ? 'paused' : 'loading';
    const diagKey = `${diagState}:${Math.round(drift * 10)}:${correctedAt ?? ''}`;
    if (diagKey !== lastDiagKey) {
      lastDiagKey = diagKey;
      onDiagnostics({ drift, state: diagState, correctedAt });
    }
    // Tiers are chosen by the room's state: a viewer whose autoplay is blocked is
    // locally paused while the room plays and must not be re-aligned every poll.
    const roomPlaying = status === 'playing';
    let seekInstead = false;
    if (nudgeRate) {
      // The iframe applies and reports a new rate asynchronously, so a player
      // that ignored the request is recognised a moment later, not right away.
      if (now - nudgeStart > 1200 && Math.abs((player.getPlaybackRate?.() ?? nudgeRate) - nudgeRate) > 0.01) {
        emitDiagnostic('nudge_unsupported', { drift });
        nudgeFailures += 1;
        if (nudgeFailures >= 3) nudgeUnsupported = true;
        endNudge();
        seekInstead = true;
      } else {
        nudgeFailures = 0;
        if (nudgeDone(drift, nudgeStartDrift, roomPlaying && state === PLAYING, now - nudgeStart)) {
          emitDiagnostic('nudge_ended', { drift });
          endNudge();
          lastSoftCorrection = now;
        }
        if (Math.abs(drift) <= DRIFT_MAX) return;
        endNudge();
      }
    }
    const canNudge = !nudgeUnsupported;
    softDriftSince = roomPlaying && Math.abs(drift) > softDriftThreshold(canNudge) ? (softDriftSince ?? now) : null;
    if (
      seekInstead ||
      driftAction({
        drift,
        playing: roomPlaying,
        now,
        softSince: softDriftSince,
        lastSoftCorrection,
        nudge: canNudge,
      }) === 'correct'
    ) {
      if (roomPlaying && Math.abs(drift) <= DRIFT_MAX) lastSoftCorrection = now;
      // A small drift while playing is caught up by a brief speed change; a
      // player that does not accept it seeks instead.
      const nudge =
        !seekInstead && !nudgeUnsupported && roomPlaying && state === PLAYING && Math.abs(drift) <= DRIFT_MAX
          ? nudgeRateFor(drift, rate || 1)
          : null;
      if (nudge) {
        softDriftSince = null;
        guard(600);
        player.setPlaybackRate?.(nudge);
        nudgeRate = nudge;
        nudgeStart = now;
        nudgeStartDrift = drift;
        correctedAt = now;
        emitDiagnostic('nudge_started', { drift, rate: nudge });
        return;
      }
      softDriftSince = null;
      if (Math.abs(drift) > DRIFT_MAX && (now - lastHardSeekAt < HARD_SEEK_COOLDOWN_MS || now < snapBackoffUntil))
        return;
      const target = roomPlaying && state === PLAYING ? expected + seekLead * (rate || 1) : expected;
      measureSeekResidual = roomPlaying && state === PLAYING;
      lastHardSeekAt = now;
      programmaticSeekTo(target, 1800);
      correctedAt = now;
    }
  }
  onMount(() => {
    const onOnline = () => {
      emitDiagnostic('online');
      recoverPlayback('online');
    };
    const onOffline = () => emitDiagnostic('offline');
    const onVisibility = () => {
      emitDiagnostic(document.visibilityState === 'visible' ? 'visible' : 'hidden');
      if (lastVideo) startMonitor();
      if (document.visibilityState === 'visible') forceResync('visible');
    };
    const onFullscreen = () => {
      const fullscreen = !!(
        document.fullscreenElement ||
        (document as Document & { webkitFullscreenElement?: Element }).webkitFullscreenElement
      );
      emitDiagnostic(fullscreen ? 'fullscreen_entered' : 'fullscreen_exited');
      if (!fullscreen) forceResync('fullscreen_exit');
    };
    window.addEventListener('online', onOnline);
    window.addEventListener('offline', onOffline);
    document.addEventListener('visibilitychange', onVisibility);
    document.addEventListener('fullscreenchange', onFullscreen);
    document.addEventListener('webkitfullscreenchange', onFullscreen);
    return () => {
      disposed = true;
      playerGeneration += 1;
      stopMonitor();
      stopPreloadWatch();
      clearRecoveryTimers();
      window.removeEventListener('online', onOnline);
      window.removeEventListener('offline', onOffline);
      document.removeEventListener('visibilitychange', onVisibility);
      document.removeEventListener('fullscreenchange', onFullscreen);
      document.removeEventListener('webkitfullscreenchange', onFullscreen);
      player?.destroy();
      // Ensure a late third-party iframe cannot outlive the Svelte component.
      // eslint-disable-next-line svelte/no-dom-manipulating
      host?.replaceChildren();
    };
  });
  $effect(() => {
    if (enabled && videoId && !loading && !failed && !player) void initialize();
  });
  // Runs only when the server reports a real playback change (media, status, or a
  // new position anchor) — never on unrelated snapshots — so it will not fight the
  // monitor's continuous correction.
  function sync() {
    if (!videoId) {
      if (player || loading || lastVideo) {
        emitDiagnostic('deactivated', { reason: 'no_media' });
        clearRecoveryTimers();
        stopPreloadWatch();
        stopMonitor();
        loadToken += 1;
        playerGeneration += 1;
        autoplayBlocked = false;
        retryCount = 0;
        playerError = '';
        playerErrorCode = null;
        reportedDuration = 0;
        onDuration(0);
        // Invalidate the old media before asking the iframe to stop. YouTube may
        // synchronously emit ENDED/PAUSED while clearing a video.
        lastVideo = null;
        lastMediaId = null;
        preloading = false;
        nudgeRate = 0;
        confirmedVideo = null;
        endedMediaId = null;
        initialLoadPosition = null;
        previousTimelineState = null;
        timelineRecoveryUntil = 0;
        playerState = null;
        guardUntil = 0;
        localSeekUntil = 0;
        localControlUntil = 0;
        pendingSeek = null;
        lastHardSeekAt = 0;
        skippedSegments.clear();
        const inactivePlayer = player;
        player = null;
        ready = false;
        loading = false;
        failed = false;
        try {
          inactivePlayer?.stopVideo?.();
        } catch {
          /* the iframe may already have been removed while leaving fullscreen */
        }
        try {
          inactivePlayer?.destroy?.();
        } catch {
          /* removal below is the final lifecycle backstop */
        }
        // Removing the dedicated host contents also terminates native fullscreen media.
        // eslint-disable-next-line svelte/no-dom-manipulating
        host?.replaceChildren();
      }
      return;
    }
    if (!ready) return;
    localControlUntil = 0;
    if (lastMediaId !== mediaId) lastMediaId = mediaId;
    const target = Math.max(0, expectedPosition());
    if (lastVideo !== videoId) {
      clearRecoveryTimers();
      autoplayBlocked = false;
      retryCount = 0;
      playerError = '';
      playerErrorCode = null;
      loadToken += 1;
      reportedDuration = 0;
      onDuration(0);
      // Publish the new identity before calling the iframe. A synchronous state
      // callback from load/cue must be associated with the new request, while a
      // delayed callback for the old request will fail the video-ID check.
      lastVideo = videoId;
      lastMediaId = mediaId;
      captionsSuppressedVideo = '';
      confirmedVideo = null;
      endedMediaId = null;
      previousTimelineState = null;
      timelineRecoveryUntil = 0;
      pendingSeek = null;
      lastHardSeekAt = 0;
      seekLead = 0;
      measureSeekResidual = false;
      nudgeUnsupported = false;
      nudgeFailures = 0;
      lastBufferedFraction = 0;
      playingSinceZeroDuration = 0;
      snapBackoffUntil = 0;
      skippedSegments.clear();
      guard(3000);
      const request = { videoId, startSeconds: target };
      initialLoadPosition = target;
      initialLoadRevision = playbackRevision;
      preloading = false;
      if (status === 'playing') {
        player.loadVideoById(request);
        scheduleAutoplayCheck();
        scheduleStartWatchdog('media_load');
      } else if (preload) {
        preloading = true;
        preloadTarget = target;
        player.loadVideoById(request);
        startPreloadWatch();
      } else player.cueVideoById(request);
      suppressCaptions(true);
      applyRate();
      prevTime = target;
      prevWall = Date.now();
      localSeekUntil = 0;
      startMonitor();
      return;
    }
    // A confirmed change arrived: stop suppressing correction and realign now.
    if (playbackRevision !== initialLoadRevision) {
      initialLoadPosition = null;
      initialLoadRevision = playbackRevision;
      endedMediaId = null;
      measureSeekResidual = false;
      snapBackoffUntil = 0;
      if (status === 'playing') {
        for (const [key] of skippedSegments) {
          const [s] = key.split(':');
          if (Number.isFinite(Number(s)) && target < Number(s)) skippedSegments.delete(key);
        }
      }
    }
    // Keep buffering a countdown video; any other change ends the preload.
    if (status === 'playing' || !preload) {
      preloading = false;
      stopPreloadWatch();
    }
    endNudge();
    localSeekUntil = 0;
    applyRate();
    markSegmentsCovered(target);
    if (Math.abs(currentTime() - target) > DRIFT_MAX) {
      const now = Date.now();
      // If an optimistic programmatic seek (e.g. our own SponsorBlock skip) is
      // already in flight toward essentially the same target, let it finish instead
      // of restarting YouTube's seek buffer with a duplicate seekTo().
      if (pendingSeek && now < pendingSeek.expiresAt && Math.abs(pendingSeek.target - target) <= DRIFT_MAX) {
        pendingSeek = { target: Math.max(0, target), expiresAt: Math.max(pendingSeek.expiresAt, now + 2500) };
      } else {
        lastHardSeekAt = now;
        programmaticSeekTo(target, 1800);
      }
    }
    if (status === 'playing') recoverPlayback('authoritative_sync');
    else {
      autoplayBlocked = false;
      const state = player.getPlayerState?.();
      // Pausing a video that is still starting to load would cancel the preload;
      // it pauses itself as soon as it begins to buffer.
      if (!preloading && state !== PAUSED && state !== PLAYER_STATE.ENDED) {
        guard();
        player.pauseVideo?.();
      }
    }
  }
  $effect(() => {
    videoId;
    playerError = '';
  });
  $effect(() => {
    ready;
    videoId;
    mediaId;
    playbackRevision;
    status;
    position;
    positionAt;
    rate;
    preload;
    // Diagnostics and local iframe state read inside sync must not turn a
    // YouTube callback into another authoritative seek.
    untrack(sync);
  });
  $effect(() => {
    if (syncRequest > handledSyncRequest) {
      handledSyncRequest = syncRequest;
      forceResync('manual');
    }
  });
</script>

<div class="player">
  <div class="player-host" bind:this={host}></div>
  {#if autoplayBlocked && !playerError}<div class="autoplay-scrim">
      <button class="autoplay-prompt" aria-label={$t('player.joinAria')} onclick={resumeAutoplay}>
        <SpeakerHigh size={22} weight="fill" /><span>
          <b>{$t('player.join')}</b><small>{$t('player.autoplayBlocked')}</small>
        </span>
      </button>
    </div>{/if}
  {#if playerError}<div class="player-error" role="alert">
      <span><Warning size={38} weight="fill" /></span>
      <p>{playerError}</p>
      <small>
        {playerErrorCode === 153
          ? $t('playerError.identity')
          : playerErrorCode !== null && !isRetryablePlayerError(playerErrorCode)
            ? $t('playerError.permanent')
            : $t('playerError.recover')}
      </small>
      <div class="player-error-actions">
        {#if player && ready}<button class="secondary" onclick={() => retryCurrentVideo('manual')}>
            {$t('player.tryAgain')}
          </button>{:else}<button class="secondary" onclick={retryInitialization}>{$t('player.reload')}</button>{/if}
        {#if onSkip && lastMediaId}<button class="secondary skip-broken" onclick={() => onSkip(lastMediaId!)}>
            <SkipForward size={16} weight="fill" />{$t('player.skipBroken')}
          </button>{/if}
      </div>
    </div>{/if}
  {#if !videoId && showEmpty}<div class="empty">
      <span>
        {#if hasQueue}<Hourglass size={40} weight="regular" />{:else}<Play size={40} weight="fill" />{/if}
      </span>
      <p>{hasQueue ? $t('player.nothingPlaying') : $t('player.addToStart')}</p>
    </div>{/if}
</div>

<style>
  .player {
    aspect-ratio: 16/9;
    background: var(--player-background);
    position: relative;
    overflow: hidden;
    border-radius: var(--radius-md);
  }
  .player-host {
    position: absolute;
    inset: 0;
  }
  .player :global(iframe) {
    display: block;
    width: 100%;
    height: 100%;
    border: 0;
  }
  .autoplay-scrim {
    position: absolute;
    inset: 0;
    z-index: 3;
    display: grid;
    place-items: center;
    padding: 1rem;
    background: radial-gradient(circle, rgba(0, 0, 0, 0.25), rgba(0, 0, 0, 0.6));
    backdrop-filter: blur(3px);
  }
  .autoplay-prompt {
    font-size: 0.95rem;
    padding: 0.9rem 1.3rem;
    border-radius: 999px;
    box-shadow: 0 14px 40px rgba(0, 0, 0, 0.45);
    animation: pulse-ring 2s ease-out infinite;
  }
  .autoplay-prompt span {
    display: grid;
    text-align: left;
    line-height: 1.25;
  }
  .autoplay-prompt small {
    font-weight: 550;
    opacity: 0.8;
    font-size: 0.75rem;
  }
  @keyframes pulse-ring {
    0% {
      box-shadow:
        0 14px 40px rgba(0, 0, 0, 0.45),
        0 0 0 0 color-mix(in srgb, var(--accent-primary) 55%, transparent);
    }
    100% {
      box-shadow:
        0 14px 40px rgba(0, 0, 0, 0.45),
        0 0 0 18px transparent;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .autoplay-prompt {
      animation: none;
    }
  }
  .empty {
    position: absolute;
    inset: 0;
    display: grid;
    place-content: center;
    text-align: center;
    color: #b9c8bf;
  }
  .player-error {
    position: absolute;
    inset: 0;
    display: grid;
    place-content: center;
    text-align: center;
    color: #f3d7a1;
    background: var(--player-background);
    padding: 1rem;
    z-index: 2;
  }
  .player-error span {
    font-size: 2rem;
  }
  .player-error p {
    margin: 0.5rem 0;
  }
  .skip-broken {
    margin-top: 0;
  }
  .player-error-actions {
    display: flex;
    justify-content: center;
    gap: 0.6rem;
    margin-top: 0.9rem;
    flex-wrap: wrap;
  }
  @media (max-width: 500px) {
    .player-error {
      gap: 0.5rem;
      padding: 0.65rem;
    }
    .player-error > span,
    .player-error small {
      display: none;
    }
    .player-error p,
    .player-error-actions {
      margin: 0;
    }
    .player-error p {
      font-size: 0.9rem;
      line-height: 1.25;
    }
  }
  .empty span {
    font-size: 2.4rem;
  }
  .empty p {
    margin: 0.5rem;
  }
</style>
