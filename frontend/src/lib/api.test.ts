import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mockPrincipal = {
  identityId: '123e4567-e89b-42d3-a456-426614174000',
  displayName: 'Test Koala',
  csrfToken: 'csrf-123',
};

describe('api 401 handling', () => {
  beforeEach(() => {
    vi.resetModules();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('does not retry wrong-password 401 responses', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url === '/api/me') {
        return new Response(JSON.stringify(mockPrincipal), { status: 200 });
      }
      if (url === '/api/account/password') {
        return new Response(JSON.stringify({ code: 'invalid_password', message: 'Current password is incorrect.' }), {
          status: 401,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      throw new Error(`unexpected fetch: ${url}`);
    });
    vi.stubGlobal('fetch', fetchMock);

    const { api, ApiError } = await import('./api');
    let caught: unknown;
    try {
      await api('/api/account/password', {
        method: 'POST',
        body: JSON.stringify({ currentPassword: 'wrong', newPassword: 'new-long-password' }),
      });
    } catch (error) {
      caught = error;
    }
    expect(caught).toBeInstanceOf(ApiError);
    expect(caught).toMatchObject({
      status: 401,
      code: 'invalid_password',
    });

    const passwordCalls = fetchMock.mock.calls.filter(([url]) => String(url) === '/api/account/password');
    expect(passwordCalls).toHaveLength(1);
  });

  it('re-establishes and retries once on authentication_required 401', async () => {
    let roomCalls = 0;
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url === '/api/me') {
        return new Response(JSON.stringify(mockPrincipal), { status: 200 });
      }
      if (url === '/api/rooms') {
        roomCalls += 1;
        if (roomCalls === 1) {
          return new Response(JSON.stringify({ code: 'authentication_required', message: 'Auth required.' }), {
            status: 401,
            headers: { 'Content-Type': 'application/json' },
          });
        }
        return new Response(JSON.stringify([{ id: 'ROOM1' }]), { status: 200 });
      }
      throw new Error(`unexpected fetch: ${url}`);
    });
    vi.stubGlobal('fetch', fetchMock);

    const { api } = await import('./api');
    const result = await api<Array<{ id: string }>>('/api/rooms');
    expect(result).toEqual([{ id: 'ROOM1' }]);
    expect(roomCalls).toBe(2);
  });
});
