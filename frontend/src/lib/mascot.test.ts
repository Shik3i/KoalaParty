import { describe, expect, it } from 'vitest';
import { initialMascot, mascotReducer, type MascotEvent } from './mascot';

const run = (events: MascotEvent[]) => events.reduce(mascotReducer, initialMascot(0));

describe('koala mascot', () => {
  it('follows playback: watching while playing, waiting while buffering, idle when paused', () => {
    expect(run([{ type: 'playback', status: 'playing', at: 1 }]).mood).toBe('watching');
    expect(run([{ type: 'playback', status: 'buffering', at: 1 }]).mood).toBe('waiting');
    expect(
      run([
        { type: 'playback', status: 'playing', at: 1 },
        { type: 'playback', status: 'paused', at: 2 },
      ]).mood,
    ).toBe('idle');
  });

  it('answers a reaction for a moment, then goes back to what the video does', () => {
    const laughing = run([
      { type: 'playback', status: 'playing', at: 0 },
      { type: 'reaction', emoji: '😂', at: 1_000 },
    ]);
    expect(laughing.mood).toBe('laughing');
    expect(mascotReducer(laughing, { type: 'tick', at: 2_000 }).mood).toBe('laughing');
    expect(mascotReducer(laughing, { type: 'tick', at: 4_100 }).mood).toBe('watching');
  });

  it('does not freeze base mood transitions after an unmapped reaction', () => {
    const afterHeart = run([
      { type: 'playback', status: 'paused', at: 0 },
      { type: 'reaction', emoji: '❤️', at: 1_000 },
      { type: 'playback', status: 'playing', at: 1_500 },
    ]);
    expect(afterHeart.mood).toBe('watching');
  });

  it('cheers when the room reacts in a burst, whatever the emoji', () => {
    const state = run([
      { type: 'reaction', emoji: '❤️', at: 0 },
      { type: 'reaction', emoji: '🍿', at: 1_000 },
      { type: 'reaction', emoji: '😭', at: 2_000 },
    ]);
    expect(state.mood).toBe('cheering');
  });

  it('falls asleep after five idle minutes and wakes up with the video', () => {
    const asleep = run([{ type: 'tick', at: 5 * 60_000 }]);
    expect(asleep.mood).toBe('sleepy');
    expect(mascotReducer(asleep, { type: 'playback', status: 'playing', at: 5 * 60_000 + 1 }).mood).toBe('watching');
  });

  it('ignores unknown emoji, prototype keys, and statuses without throwing', () => {
    const state = run([
      { type: 'playback', status: 'weird', at: 0 },
      { type: 'reaction', emoji: '<script>', at: 10 },
      { type: 'reaction', emoji: 'constructor', at: 20 },
    ]);
    expect(state.mood).toBe('idle');
  });
});
