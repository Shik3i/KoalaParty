<script lang="ts">
  import ArrowsClockwise from 'phosphor-svelte/lib/ArrowsClockwise';
  import ClipboardText from 'phosphor-svelte/lib/ClipboardText';
  import DotsThree from 'phosphor-svelte/lib/DotsThree';
  import DownloadSimple from 'phosphor-svelte/lib/DownloadSimple';
  import Gear from 'phosphor-svelte/lib/Gear';
  import Keyboard from 'phosphor-svelte/lib/Keyboard';
  import PencilSimple from 'phosphor-svelte/lib/PencilSimple';
  import ShareNetwork from 'phosphor-svelte/lib/ShareNetwork';
  import ShieldCheck from 'phosphor-svelte/lib/ShieldCheck';
  import Sparkle from 'phosphor-svelte/lib/Sparkle';
  import { t } from '#lib/i18n';
  import { participantNameParts, type Member, type Snapshot } from '#lib/room';
  import { anchoredMenu } from './actions';

  let {
    room,
    connected,
    syncLabel,
    syncNote,
    activeMembers,
    manager,
    settingsOpen,
    onInvite,
    onToggleSettings,
    onRename,
    onShowPeople,
    onSyncNow,
    onCopyDiagnostics,
    onDownloadDiagnostics,
    onShortcuts,
    onRecap,
  }: {
    room: Snapshot;
    connected: boolean;
    syncLabel: string;
    syncNote: string;
    activeMembers: Member[];
    manager: boolean;
    settingsOpen: boolean;
    onInvite: () => void;
    onToggleSettings: () => void;
    onRename: (name: string) => void;
    onShowPeople: () => void;
    onSyncNow: () => void;
    onCopyDiagnostics: () => void;
    onDownloadDiagnostics: () => void;
    onShortcuts: () => void;
    onRecap: () => void;
  } = $props();

  let renaming = $state(false);
  let draft = $state('');
  let moreMenu: HTMLDetailsElement | undefined = $state();

  function save() {
    if (!renaming) return;
    renaming = false;
    const trimmed = draft.trim();
    if (trimmed !== room.label) onRename(trimmed);
  }
  function fromMenu(action: () => void) {
    if (moreMenu) moreMenu.open = false;
    action();
  }
  const visibilityLabel = $derived(
    room.visibility === 'public'
      ? $t('visibility.public')
      : room.visibility === 'private'
        ? $t('visibility.private')
        : room.visibility === 'friends_only'
          ? $t('visibility.friends_only')
          : $t('visibility.unlisted'),
  );
</script>

<header class="room-header">
  <div class="room-title">
    <div class="title-line">
      {#if renaming}<form
          class="rename-form"
          onsubmit={(event) => {
            event.preventDefault();
            save();
          }}
        >
          <!-- svelte-ignore a11y_autofocus -->
          <input
            aria-label={$t('room.nameLabel')}
            bind:value={draft}
            maxlength="60"
            autofocus
            placeholder={$t('room.namePlaceholder')}
            onblur={save}
            onkeydown={(event) => event.key === 'Escape' && (renaming = false)}
          />
        </form>{:else}<h1>{room.label}</h1>
        {#if manager}<button
            class="ghost icon-button"
            aria-label={$t('room.rename')}
            title={$t('room.rename')}
            onclick={() => {
              draft = room.label;
              renaming = true;
            }}
          >
            <PencilSimple size={16} weight="bold" />
          </button>{/if}{/if}
    </div>
    <div class="room-meta">
      <span class:offline={!connected} class="connection" role="status">
        {connected ? $t('room.live') : $t('room.reconnecting')}
      </span><span class="sync-pill" title={$t('room.syncHint')}>{syncLabel}</span><span class="visibility">
        {visibilityLabel}
      </span>
      <button
        class="ghost avatars"
        aria-label={$t('room.watchingShow', { count: activeMembers.length })}
        onclick={onShowPeople}
      >
        {#each activeMembers.slice(0, 5) as member (member.identityId)}<span
            class="avatar-chip"
            title={member.displayName}
          >
            {participantNameParts(member.displayName).badge}
          </span>{/each}<span class="avatar-count">{$t('room.watching', { count: activeMembers.length })}</span>
      </button>
    </div>
  </div>
  <div class="room-actions">
    <button class="invite-button" onclick={onInvite}>
      <ShareNetwork size={17} weight="bold" />{$t('room.invite')}
    </button>
    <button
      class="secondary icon-button"
      aria-label={$t('room.settings')}
      title={$t('room.settings')}
      aria-controls="room-settings"
      aria-expanded={settingsOpen}
      class:active={settingsOpen}
      onclick={onToggleSettings}
    >
      <Gear size={18} weight="bold" />
    </button>
    <details class="more" bind:this={moreMenu} use:anchoredMenu>
      <summary class="secondary icon-button" aria-label={$t('room.more')} title={$t('room.more')}>
        <DotsThree size={20} weight="bold" />
      </summary>
      <div class="menu wide">
        <button class="ghost" onclick={() => fromMenu(onRecap)}>
          <Sparkle size={16} weight="bold" />{$t('recap.open')}
        </button>
        <button class="ghost" onclick={() => fromMenu(onSyncNow)}>
          <ArrowsClockwise size={16} weight="bold" />{$t('room.syncNow')}
        </button>
        <button class="ghost" onclick={() => fromMenu(onCopyDiagnostics)}>
          <ClipboardText size={16} weight="bold" />{$t('room.copyDiagnostics')}
        </button>
        <button class="ghost" onclick={() => fromMenu(onDownloadDiagnostics)}>
          <DownloadSimple size={16} weight="bold" />{$t('room.downloadDiagnostics')}
        </button>
        <button class="ghost" onclick={() => fromMenu(onShortcuts)}>
          <Keyboard size={16} weight="bold" />{$t('room.shortcuts')}
        </button>
        <a class="menu-link" href="/privacy"><ShieldCheck size={16} weight="bold" />{$t('room.privacyDetails')}</a>
        <p class="menu-note">{syncNote}</p>
      </div>
    </details>
  </div>
</header>

<style>
  .room-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.9rem;
    margin-bottom: 0.75rem;
    position: relative;
    z-index: 5;
  }
  .room-title {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.35rem 0.75rem;
    min-width: 0;
  }
  .title-line {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    min-width: 0;
  }
  .title-line .icon-button {
    opacity: 0.55;
    padding: 0.3rem;
    transition:
      opacity 160ms ease,
      background-color 160ms ease,
      transform 180ms var(--ease-spring, cubic-bezier(0.34, 1.56, 0.64, 1));
  }
  .title-line:hover .icon-button,
  .title-line .icon-button:focus-visible {
    opacity: 1;
  }
  h1 {
    font-size: 1.18rem;
    font-weight: 740;
    letter-spacing: -0.02em;
    margin: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    min-width: 0;
  }
  .rename-form input {
    font-size: 1rem;
    font-weight: 700;
    padding: 0.3rem 0.55rem;
    min-width: 14rem;
  }
  .room-meta {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.35rem;
  }
  .connection,
  .visibility,
  .sync-pill {
    display: inline-flex;
    align-items: center;
    font-size: 0.67rem;
    font-weight: 700;
    padding: 0.2rem 0.5rem;
    border-radius: 999px;
    background: var(--surface-elevated);
    border: 1px solid var(--border-subtle);
    color: var(--text-secondary);
    letter-spacing: 0.02em;
    white-space: nowrap;
  }
  .connection {
    text-transform: uppercase;
    letter-spacing: 0.05em;
  }
  .visibility {
    color: var(--text-muted);
    background: transparent;
    border-color: transparent;
    padding-inline: 0.2rem;
    font-weight: 600;
  }
  .sync-pill {
    font-weight: 600;
    color: var(--text-muted);
    background: transparent;
    border-color: transparent;
    padding-inline: 0.3rem;
  }
  .connection::before {
    content: '';
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--success);
    margin-right: 0.38rem;
    box-shadow: 0 0 0 2px color-mix(in srgb, var(--success) 25%, transparent);
    animation: kp-pulse-dot 2.4s ease-in-out infinite;
  }
  .connection.offline::before {
    background: var(--warning);
    box-shadow: 0 0 0 2px color-mix(in srgb, var(--warning) 28%, transparent);
    animation-duration: 1.1s;
  }
  .avatars {
    display: inline-flex;
    align-items: center;
    padding: 0.14rem 0.5rem 0.14rem 0.2rem;
    border-radius: 999px;
    font-size: 0.74rem;
    gap: 0;
  }
  .avatar-chip {
    width: 1.48rem;
    height: 1.48rem;
    display: grid;
    place-content: center;
    border-radius: 50%;
    background: var(--surface-elevated);
    border: 1.5px solid var(--surface-page);
    margin-left: -0.35rem;
    font-size: 0.8rem;
    transition: transform 200ms var(--ease-spring, cubic-bezier(0.34, 1.56, 0.64, 1));
  }
  .avatars:hover .avatar-chip {
    margin-left: -0.22rem;
  }
  .avatar-chip:first-child {
    margin-left: 0;
  }
  .avatar-count {
    margin-left: 0.35rem;
    color: var(--text-muted);
    font-weight: 600;
  }
  .room-actions {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    flex: 0 0 auto;
  }
  .invite-button {
    border-radius: 999px;
    padding: 0.45rem 0.85rem;
    font-size: 0.84rem;
  }
  .room-actions .active {
    background: var(--accent-muted);
    color: var(--accent-primary);
    border-color: color-mix(in srgb, var(--accent-primary) 45%, var(--border-subtle));
  }
  .more summary {
    display: inline-flex;
    border: 1px solid var(--border-subtle);
    background: var(--surface-elevated);
    border-radius: var(--radius-sm);
    color: var(--text-secondary);
  }
  .menu.wide {
    width: 244px;
  }
  .menu-link {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    padding: 0.5rem 0.65rem;
    color: var(--text-secondary);
    font-weight: 580;
    font-size: 0.84rem;
    text-decoration: none;
    border-radius: var(--radius-xs);
    transition:
      background-color 140ms ease,
      color 140ms ease;
  }
  .menu-link:hover {
    background: var(--surface-hover);
    color: var(--text-primary);
  }
  .menu-note {
    margin: 0.25rem 0 0;
    padding: 0.45rem 0.6rem 0.15rem;
    border-top: 1px solid var(--border-subtle);
    font-size: 0.7rem;
    color: var(--text-muted);
  }
  @media (max-width: 580px) {
    .room-header {
      margin-bottom: 0.5rem;
      align-items: flex-start;
    }
    .room-title {
      flex-direction: column;
      align-items: flex-start;
      gap: 0.25rem;
    }
    h1 {
      font-size: 1.06rem;
    }
    .room-actions {
      gap: 0.3rem;
    }
    .rename-form input {
      min-width: 0;
      width: 100%;
    }
    .visibility,
    .avatar-count {
      display: none;
    }
    .invite-button {
      padding: 0.44rem 0.72rem;
      font-size: 0.8rem;
    }
  }
</style>
