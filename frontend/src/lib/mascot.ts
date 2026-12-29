// Koala mascot over the player. It reacts only to room events (playback status and
// reactions).

export type MascotMood = 'idle' | 'watching' | 'waiting' | 'laughing' | 'surprised' | 'cheering' | 'sleepy';

export type MascotEvent =
  | { type: 'playback'; status: string; at: number }
  | { type: 'reaction'; emoji: string; at: number }
  | { type: 'tick'; at: number };

export interface MascotState {
  base: MascotMood;
  mood: MascotMood;
  until: number;
  since: number;
  recent: number[];
}

const MOOD_MS = 3_000;
const BURST_MS = 4_000;
const BURST_COUNT = 3;
const SLEEP_AFTER_MS = 5 * 60_000;

const EMOJI_MOOD = new Map<string, MascotMood>([
  ['😂', 'laughing'],
  ['😮', 'surprised'],
  ['👀', 'surprised'],
  ['😴', 'sleepy'],
  ['🎉', 'cheering'],
  ['👏', 'cheering'],
  ['🔥', 'cheering'],
]);

export function initialMascot(at = Date.now()): MascotState {
  return { base: 'idle', mood: 'idle', until: 0, since: at, recent: [] };
}

function baseFor(status: string): MascotMood {
  if (status === 'playing') return 'watching';
  if (status === 'buffering') return 'waiting';
  return 'idle';
}

/** Pure reducer: the same events give the same koala on every client. */
export function mascotReducer(state: MascotState, event: MascotEvent): MascotState {
  if (event.type === 'playback') {
    const base = baseFor(event.status);
    if (base === state.base) return state;
    const mood = event.at < state.until ? state.mood : base;
    return { ...state, base, mood, since: event.at };
  }
  if (event.type === 'reaction') {
    const recent = [...state.recent.filter((at) => event.at - at < BURST_MS), event.at];
    const mapped = recent.length >= BURST_COUNT ? 'cheering' : EMOJI_MOOD.get(event.emoji);
    if (!mapped) {
      // Unmapped single reactions still count toward burst cheering, without
      // freezing the previous base mood during a playback transition.
      return { ...state, recent };
    }
    return { ...state, recent, mood: mapped, until: event.at + MOOD_MS };
  }
  if (event.at < state.until) return state;
  if (state.base === 'idle' && event.at - state.since >= SLEEP_AFTER_MS) {
    return state.mood === 'sleepy' ? state : { ...state, mood: 'sleepy' };
  }
  return state.mood === state.base ? state : { ...state, mood: state.base };
}
