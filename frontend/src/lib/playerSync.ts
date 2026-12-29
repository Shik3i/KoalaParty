import { tNow } from '#lib/i18n';
// The YouTube IFrame player states we react to.
export const PLAYER_STATE = {
  ENDED: 0,
  PLAYING: 1,
  PAUSED: 2,
  BUFFERING: 3,
} as const;

export type StateChangeAction =
  | 'ended' // natural end of video: advance the queue
  | 'ignore' // nothing to do (or a self-induced echo inside the guard window)
  | 'emit-play' // local viewer started playback: tell the server
  | 'emit-pause' // local viewer paused playback: tell the server
  | 'snap-play' // viewer without control paused a playing room: force play back
  | 'snap-pause'; // viewer without control played a paused room: force pause back

export interface StateChangeInput {
  state: number;
  serverStatus: string; // the authoritative status: 'playing' or 'paused'
  guarded: boolean; // true while a recent programmatic action still echoes back
  ready: boolean; // the player has fired onReady
  hasVideo: boolean; // a video is currently loaded (lastVideo set)
  videoMatches: boolean; // the iframe still reports the media we believe is loaded
  currentTime: number; // the iframe's current media position
  duration: number; // the iframe's duration; unavailable/failed embeds report 0
  canControl: boolean; // this viewer may drive playback for the room
}

// Pure decision for what a raw YouTube state change means. Extracted from the
// component so the guard / phantom-gesture logic is unit-testable in isolation.
//
// The central rule: any state change that happens while `guarded` is true is the
// echo of our OWN programmatic control — loading a video, an autoplay retry, a
// correcting seek, or a requested play — and must never be relayed to
// the server. In particular a browser that blocks autoplay reports the video as
// PAUSED; without the guard a passive-but-controlling viewer would forward that as a
// real pause and stop the video for everyone in the room. ENDED is handled more
// strictly: YouTube can emit it while replacing a video or failing an embed, so it
// only advances when the current iframe media is verifiably at its natural end.
export function stateChangeAction(i: StateChangeInput): StateChangeAction {
  if (!i.ready || !i.hasVideo) return 'ignore';
  if (i.state === PLAYER_STATE.ENDED) {
    const finiteTimeline = Number.isFinite(i.currentTime) && Number.isFinite(i.duration) && i.duration > 0;
    const endTolerance = Math.max(2, Math.min(5, i.duration * 0.01));
    return i.videoMatches && finiteTimeline && i.currentTime > 0 && i.currentTime >= i.duration - endTolerance
      ? 'ended'
      : 'ignore';
  }
  if (i.guarded) return 'ignore';
  if (i.state === PLAYER_STATE.PLAYING && i.serverStatus !== 'playing') {
    return i.canControl ? 'emit-play' : 'snap-pause';
  }
  if (i.state === PLAYER_STATE.PAUSED && i.serverStatus === 'playing') {
    return i.canControl ? 'emit-pause' : 'snap-play';
  }
  return 'ignore';
}

export interface PlaybackAnchorKey {
  mediaId: string;
  revision: number;
}

// Room snapshots continuously extrapolate `playback.position` while playing. The
// playback revision is the stable signal that an actual player command happened;
// queue, title, participant, and activity snapshots must not restart the player.
export function shouldReanchorPlayback(current: PlaybackAnchorKey, next: PlaybackAnchorKey): boolean {
  return current.mediaId !== next.mediaId || current.revision !== next.revision;
}

// The iframe API reports epoch-like pseudo durations for some continuous live
// streams. KoalaParty positions are bounded to seven days server-side, so anything
// beyond that is not a useful seekable duration and must not drive progress/end UI.
export function normalizedDuration(duration: number): number {
  return Number.isFinite(duration) && duration > 0 && duration <= 604_800 ? duration : 0;
}

// Continuous YouTube streams expose either a pseudo-duration or an absolute
// timeline that can be much larger than the room's seven-day position bound.
// Such timelines cannot be compared with the room-relative playback position.
export function isUnboundedTimeline(duration: number, currentTime: number): boolean {
  return (Number.isFinite(duration) && duration > 604_800) || (Number.isFinite(currentTime) && currentTime > 604_800);
}

// Buffering and initial/cued states can move the iframe timeline backwards while
// YouTube swaps buffers or recovers a stream. Those transitions are not user seeks.
// Only stable playback states are safe inputs for local scrub detection.
export function isStableTimelineState(state: number): boolean {
  return state === PLAYER_STATE.PLAYING || state === PLAYER_STATE.PAUSED;
}

// Visibility/fullscreen/online transitions may need to wake a paused or cued
// iframe. Never call playVideo for an iframe that is already playing, buffering,
// or locally ended: replaying ENDED while the conditional queue skip is in flight
// can leave detached fullscreen playback running after the room becomes empty.
export function shouldRecoverPlayback(
  serverStatus: string,
  hasVideo: boolean,
  state: number | null | undefined,
  currentMediaEnded = state === PLAYER_STATE.ENDED,
) {
  return (
    serverStatus === 'playing' &&
    hasVideo &&
    !currentMediaEnded &&
    state !== PLAYER_STATE.PLAYING &&
    state !== PLAYER_STATE.BUFFERING
  );
}

// A room can be reloaded after YouTube reached the end but before the terminal
// report reached the server. The server clock then remains at/past the duration,
// while YouTube wraps a load at that position back to the beginning. Recognize
// only that large end-to-start discontinuity; ordinary near-end playback and
// user seeks are handled elsewhere.
export function isWrappedEndedPlayback(
  serverStatus: string,
  currentTime: number,
  expectedTime: number,
  duration: number,
): boolean {
  if (
    serverStatus !== 'playing' ||
    !Number.isFinite(currentTime) ||
    !Number.isFinite(expectedTime) ||
    !Number.isFinite(duration) ||
    duration <= 0
  )
    return false;
  const beginningWindow = Math.max(2, Math.min(10, duration * 0.02));
  // The server stops its clock at the length a viewer reported, which can differ
  // from this player's duration by a fraction of a second; treat "at the end"
  // with the same tolerance as a natural ENDED.
  const endTolerance = Math.max(1, Math.min(5, duration * 0.01));
  return (
    expectedTime >= duration - endTolerance &&
    currentTime >= 0 &&
    currentTime <= beginningWindow &&
    expectedTime - currentTime >= Math.min(30, duration * 0.5)
  );
}

export function isLocalTimelineJump(state: number, jump: number, threshold: number): boolean {
  return isStableTimelineState(state) && Number.isFinite(jump) && Math.abs(jump) > threshold;
}

// A buffering interval may legitimately leave the iframe anywhere between its
// last stable position and the position it would have reached without buffering.
// Anything outside that range is a real timeline discontinuity (usually a local
// scrub) and must still be broadcast once the player becomes stable again.
export function timelineRecoveryJump(
  currentTime: number,
  previousTime: number,
  elapsedSeconds: number,
  playing: boolean,
  playbackRate: number,
): number {
  const delta = currentTime - previousTime;
  const maximumNaturalAdvance = playing ? Math.max(0, elapsedSeconds) * Math.max(0, playbackRate || 1) : 0;
  if (delta < 0) return delta;
  if (delta > maximumNaturalAdvance) return delta - maximumNaturalAdvance;
  return 0;
}

// The IFrame API may report an empty video ID during its first error callback,
// but an ID belonging to another loaded item is a stale callback from a prior
// request and must not cover the active player.
export function isCurrentVideoError(expectedVideoId: string | null, reportedVideoId: string): boolean {
  return !!expectedVideoId && (!reportedVideoId || reportedVideoId === expectedVideoId);
}

export function playerErrorMessage(code: number): string {
  switch (code) {
    case 2:
      return tNow('playerError.2');
    case 5:
      return tNow('playerError.5');
    case 100:
      return tNow('playerError.100');
    case 101:
    case 150:
      return tNow('playerError.150');
    case 153:
      return tNow('playerError.153');
    default:
      return tNow('playerError.unknown');
  }
}

// Code 2 ("invalid parameter") is retried once too: the server only accepts
// well-formed video IDs, so it almost always comes from an interrupted load.
export function isRetryablePlayerError(code: number): boolean {
  if (!Number.isFinite(code)) return false;
  return code === 0 || code === 2 || code === 5 || ![100, 101, 150, 153].includes(code);
}

export function timelineJump(
  currentTime: number,
  previousTime: number,
  elapsedSeconds: number,
  playing: boolean,
  playbackRate: number,
): number {
  const naturalAdvance = playing ? Math.max(0, elapsedSeconds) * Math.max(0, playbackRate || 1) : 0;
  return currentTime - previousTime - naturalAdvance;
}

// Drift correction tiers. A hard drift is realigned at once. Smaller drifts while
// playing are only corrected when they persist, and not again during a cooldown,
// because every seek briefly buffers and could otherwise cause a seek loop. A
// paused player can be aligned precisely at no cost, so everyone resumes from the
// same frame.
export const DRIFT_HARD_SECONDS = 1.8;
// Measured with real YouTube players: a paused seek lands to the millisecond, and
// a brief speed nudge catches up small drift unnoticed, so both tiers stay tight.
export const DRIFT_SOFT_SECONDS = 0.3;
export const DRIFT_PAUSED_SECONDS = 0.08;
export const DRIFT_SOFT_SUSTAIN_MS = 2_000;
export const DRIFT_SOFT_COOLDOWN_MS = 15_000;
// A player that accepts speed nudges is caught up much earlier and more often:
// its reported time is stable to the millisecond, and a nudge never stalls.
export const DRIFT_NUDGE_SECONDS = 0.12;
export const DRIFT_NUDGE_COOLDOWN_MS = 5_000;

export type DriftAction = 'none' | 'correct';

export function driftAction(options: {
  drift: number;
  playing: boolean;
  now: number;
  softSince: number | null;
  lastSoftCorrection: number;
  nudge?: boolean; // the player can catch up by a brief speed change
}): DriftAction {
  const size = Math.abs(options.drift);
  if (size > DRIFT_HARD_SECONDS) return 'correct';
  if (!options.playing) return size > DRIFT_PAUSED_SECONDS ? 'correct' : 'none';
  if (size <= softDriftThreshold(options.nudge) || options.softSince === null) return 'none';
  if (options.now - options.softSince < DRIFT_SOFT_SUSTAIN_MS) return 'none';
  const cooldown = options.nudge ? DRIFT_NUDGE_COOLDOWN_MS : DRIFT_SOFT_COOLDOWN_MS;
  return options.now - options.lastSoftCorrection >= cooldown ? 'correct' : 'none';
}

export function softDriftThreshold(nudge = false): number {
  return nudge ? DRIFT_NUDGE_SECONDS : DRIFT_SOFT_SECONDS;
}

// A seek while playing lands behind its target by the time YouTube needs to
// buffer. After each correction the residual drift is fed back so the next seek
// aims that much ahead (damped and bounded, so noise cannot run away).
export const MAX_SEEK_LEAD_SECONDS = 1.5;
export function nextSeekLead(currentLead: number, residualDrift: number): number {
  if (!Number.isFinite(residualDrift) || Math.abs(residualDrift) > 3) return currentLead;
  const next = currentLead - residualDrift * 0.7;
  return Math.min(MAX_SEEK_LEAD_SECONDS, Math.max(0, Math.round(next * 100) / 100));
}

// Small drift while playing is best caught up by playing slightly faster or
// slower than the room for a few seconds, which viewers barely notice, instead
// of a seek that stalls to buffer. The YouTube player accepts such in-between
// rates although getAvailablePlaybackRates() lists only quarter steps; the
// caller verifies the rate took effect and seeks instead if it did not.
export const NUDGE_FACTOR = 0.1;
export function nudgeRateFor(drift: number, baseRate: number): number | null {
  if (!Number.isFinite(drift) || drift === 0) return null;
  const base = baseRate || 1;
  const wanted = Math.round(base * (drift < 0 ? 1 + NUDGE_FACTOR : 1 - NUDGE_FACTOR) * 100) / 100;
  const clamped = Math.min(2, Math.max(0.25, wanted));
  return Math.abs(clamped - base) < 0.01 ? null : clamped;
}

// A nudge ends once the viewer is (nearly) back in sync, overshoots, the player
// stops playing, or it has run for too long.
export const NUDGE_SETTLED_SECONDS = 0.05;
export const NUDGE_MAX_MS = 20_000;
export function nudgeDone(drift: number, startDrift: number, playing: boolean, elapsedMs: number): boolean {
  return (
    !playing ||
    elapsedMs > NUDGE_MAX_MS ||
    Math.abs(drift) < NUDGE_SETTLED_SECONDS ||
    Math.sign(drift) !== Math.sign(startDrift)
  );
}

// Programmatic seek tracking --------------------------------------------------
// YouTube's seekTo(target, true) often snaps to a preceding keyframe several
// seconds away or buffers longer than a short guard window. Setting prevTime to
// the requested target caused the next stable poll to see a backward jump and
// emit a phantom local scrub (dragging the whole room back into a sponsor).
export const PROGRAMMATIC_SEEK_SETTLE_MS = 4_500;
export const KEYFRAME_SNAP_TOLERANCE = 6;
export const HARD_SEEK_COOLDOWN_MS = 2_500;
export const SPONSOR_SKIP_COOLDOWN_MS = 6_000;

export interface ProgrammaticSeek {
  target: number;
  expiresAt: number;
}

export type ProgrammaticSeekResult =
  | { status: 'none' }
  | { status: 'pending' } // still buffering or far from target before expiry
  | { status: 'settled' } // landed within keyframe tolerance: adopt actual position, never emit onSeek
  | { status: 'expired' }; // timed out without landing near target

export function resolveProgrammaticSeek(
  pending: ProgrammaticSeek | null,
  currentTime: number,
  stable: boolean,
  now: number,
  tolerance = KEYFRAME_SNAP_TOLERANCE,
): ProgrammaticSeekResult {
  if (!pending) return { status: 'none' };
  if (stable && Number.isFinite(currentTime) && Math.abs(currentTime - pending.target) <= tolerance) {
    return { status: 'settled' };
  }
  if (now >= pending.expiresAt) return { status: 'expired' };
  return { status: 'pending' };
}

// SponsorBlock segment helpers ------------------------------------------------
export interface SponsorSegmentLike {
  start: number;
  end: number;
  category: string;
}

export interface MergedSponsorSegment extends SponsorSegmentLike {
  // Raw first segment matching the server's SponsorBlock cache entry.
  rawStart: number;
  rawEnd: number;
}

export function sponsorSegmentKey(seg: Pick<SponsorSegmentLike, 'start' | 'end'>): string {
  return `${seg.start.toFixed(2)}-${seg.end.toFixed(2)}`;
}

// Merge overlapping or adjacent (<= 0.5s gap) skip segments so one atomic jump
// clears the whole block instead of dropping into the next segment immediately.
export function mergeSponsorSegments(segments: SponsorSegmentLike[], maxGap = 0.5): MergedSponsorSegment[] {
  if (!segments.length) return [];
  const sorted = [...segments]
    .filter((s) => Number.isFinite(s.start) && Number.isFinite(s.end) && s.end > s.start)
    .sort((a, b) => a.start - b.start || a.end - b.end);
  if (!sorted.length) return [];
  const out: MergedSponsorSegment[] = [];
  for (const seg of sorted) {
    const prev = out.at(-1);
    if (prev && seg.start <= prev.end + maxGap) {
      prev.end = Math.max(prev.end, seg.end);
    } else {
      out.push({ start: seg.start, end: seg.end, category: seg.category, rawStart: seg.start, rawEnd: seg.end });
    }
  }
  return out;
}

export function activeSponsorSegment(
  segments: SponsorSegmentLike[],
  currentTime: number,
  skippedUntil: Map<string, number>,
  now: number,
): MergedSponsorSegment | null {
  if (!segments.length || !Number.isFinite(currentTime)) return null;
  const merged = mergeSponsorSegments(segments);
  for (const seg of merged) {
    const key = sponsorSegmentKey(seg);
    const rawKey = sponsorSegmentKey({ start: seg.rawStart, end: seg.rawEnd });
    // Clear the skip cooldown once the viewer genuinely rewinds well before the segment.
    if (currentTime < seg.start - 2.5) {
      skippedUntil.delete(key);
      skippedUntil.delete(rawKey);
      continue;
    }
    if ((skippedUntil.get(key) ?? 0) > now || (skippedUntil.get(rawKey) ?? 0) > now) {
      continue;
    }
    if (currentTime >= seg.start && currentTime < seg.end - 0.4) {
      return seg;
    }
  }
  return null;
}
