<script lang="ts">
  import '../lib/styles/tokens.css';
  import '../lib/styles/themes/eucalyptus.css';
  import '../lib/styles/themes/ocean.css';
  import '../lib/styles/themes/amber.css';
  import '../lib/styles/themes/grape.css';
  import '../lib/styles/themes/rose.css';
  import '../lib/styles/themes/oled.css';
  import '../lib/styles/themes/resolver.css';
  import '../lib/styles/base.css';
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import {
    Compass,
    FilmSlate,
    UsersThree,
    UserCircle,
    ShieldStar,
    Sun,
    Moon,
    Monitor,
    Palette,
    Translate,
  } from 'phosphor-svelte';
  import { LOCALES, locale, setLocale, t, type Locale } from '$lib/i18n';
  import { applyTheme, initialTheme, applyDesign, initialDesign, designs, type Theme, type Design } from '$lib/theme';
  import { establish, type Principal } from '$lib/api';
  let { children } = $props();
  let theme: Theme = $state('system');
  let design: Design = $state('eucalyptus');
  let principal: Principal | null = $state(null);
  let version = $state('');
  let compactHeader = $state(false);
  let scrollTicking = false;

  function handleScroll() {
    if (scrollTicking) return;
    scrollTicking = true;
    requestAnimationFrame(() => {
      scrollTicking = false;
      if (typeof window === 'undefined') return;
      const y = Math.max(0, window.scrollY);
      const doc = document.documentElement;
      const scrollable = Math.max(0, doc.scrollHeight - window.innerHeight);

      // On large / ultrawide displays where content barely exceeds viewport height,
      // compacting the header by 20px would shrink document scroll height, causing
      // the browser to clamp scrollY below the threshold and oscillate back and forth.
      // We require at least 80px scrollable room before compacting.
      if (scrollable < 80) {
        if (compactHeader) compactHeader = false;
        return;
      }

      // Hysteresis prevents jitter around the threshold:
      // - Enter compact mode only when scrolled down past 56px.
      // - Exit compact mode only when scrolled back near the top (< 18px).
      // The 38px buffer easily absorbs the 20px header height change without feedback loops.
      if (!compactHeader && y > 56) {
        compactHeader = true;
      } else if (compactHeader && y < 18) {
        compactHeader = false;
      }
    });
  }
  $effect(() => {
    void page.url.pathname;
    handleScroll();
  });

  onMount(async () => {
    theme = initialTheme();
    applyTheme(theme);
    design = initialDesign();
    applyDesign(design);
    handleScroll();
    try {
      principal = await establish();
    } catch {}
    try {
      const info = (await fetch('/api/version').then((r) => r.json())) as { version?: string };
      version = info.version ?? '';
    } catch {}
  });
  function setTheme(next: Theme) {
    theme = next;
    applyTheme(next);
  }
  function setDesign(next: Design) {
    design = next;
    applyDesign(next);
  }
  const themeOptions = $derived([
    { value: 'system' as Theme, label: $t('layout.themeSystem') },
    { value: 'light' as Theme, label: $t('layout.themeLight') },
    { value: 'dark' as Theme, label: $t('layout.themeDark') },
  ]);
  const current = (path: string) => (path === '/' ? page.url.pathname === '/' : page.url.pathname.startsWith(path));
</script>

<svelte:head>
  <meta name="theme-color" media="(prefers-color-scheme: light)" content="#f2f3e9" />
  <meta name="theme-color" media="(prefers-color-scheme: dark)" content="#0d1b15" />
</svelte:head>
<svelte:window onscroll={handleScroll} onresize={handleScroll} />
<a class="skip" href="#main">{$t('layout.skip')}</a>
<header class="site-header" class:compact={compactHeader}>
  <a class="brand" href="/"><img src="/icons/koalaparty-192.png" alt="" /> KoalaParty</a>
  <nav aria-label={$t('layout.mainNav')}>
    <a href="/discover" aria-current={current('/discover') ? 'page' : undefined}>
      <Compass size={17} weight="bold" />{$t('nav.discover')}
    </a><a href="/rooms" aria-current={current('/rooms') ? 'page' : undefined}>
      <FilmSlate size={17} weight="bold" />{$t('nav.rooms')}
    </a><a href="/friends" aria-current={current('/friends') ? 'page' : undefined}>
      <UsersThree size={17} weight="bold" />{$t('nav.friends')}
    </a>{#if principal?.isAdmin}<a href="/admin" aria-current={current('/admin') ? 'page' : undefined}>
        <ShieldStar size={17} weight="bold" />Admin
      </a>{/if}<a href="/account" aria-current={current('/account') ? 'page' : undefined}>
      <UserCircle size={17} weight="bold" />{$t('nav.account')}
    </a>
  </nav>
  <div class="appearance">
    <label class="design language" title={$t('common.language')}>
      <Translate size={16} weight="bold" aria-hidden="true" />
      <select
        aria-label={$t('common.language')}
        value={$locale}
        onchange={(e) => setLocale(e.currentTarget.value as Locale)}
      >
        {#each LOCALES as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
      </select>
    </label>
    <label class="design" title={$t('layout.design')}>
      <Palette size={16} weight="bold" aria-hidden="true" />
      <span class="sr-only">{$t('layout.design')}</span>
      <select
        aria-label={$t('layout.design')}
        value={design}
        onchange={(e) => setDesign(e.currentTarget.value as Design)}
      >
        {#each designs as option}<option value={option.value}>{option.label}</option>{/each}
      </select>
    </label>
    <div class="theme" role="group" aria-label={$t('layout.theme')}>
      {#each themeOptions as option}<button
          type="button"
          class:active={theme === option.value}
          aria-pressed={theme === option.value}
          aria-label={option.label}
          title={option.label}
          onclick={() => setTheme(option.value)}
        >
          {#if option.value === 'system'}<Monitor size={16} weight="bold" />{:else if option.value === 'light'}<Sun
              size={16}
              weight="bold"
            />{:else}<Moon size={16} weight="bold" />{/if}
        </button>{/each}
    </div>
  </div>
</header>
<div id="main">
  <svelte:boundary onerror={(error) => console.error('App error boundary:', error)}>
    {@render children()}
    {#snippet failed(_error, reset)}
      <main class="boundary-error" data-error-kind={_error instanceof Error ? 'unexpected' : 'unknown'}>
        <img class="boundary-mark" src="/icons/koalaparty-192.png" alt="" />
        <h1>{$t('layout.errorTitle')}</h1>
        <p>{$t('layout.errorBody')}</p>
        <div class="boundary-actions">
          <button onclick={reset}>{$t('player.tryAgain')}</button><a class="button secondary" href="/">
            {$t('common.backHome')}
          </a>
        </div>
      </main>
    {/snippet}
  </svelte:boundary>
</div>
<footer>
  <span>{$t('layout.footer')}</span><span>
    <a href="/privacy">{$t('layout.privacy')}</a> · <a href="https://koalastuff.net/legal">{$t('layout.imprint')}</a> ·
    <a href="https://github.com/Shik3i/KoalaParty" target="_blank" rel="noopener noreferrer">GitHub</a> ·
    <a href="https://sync.koalastuff.net/" target="_blank" rel="noopener noreferrer">KoalaSync</a>{#if version}
      ·
      {#if /^\d+\.\d+\.\d+$/.test(version)}<a
          href="https://github.com/Shik3i/KoalaParty/releases/tag/v{version}"
          target="_blank"
          rel="noopener noreferrer"
        >
          v{version}
        </a>{:else}<span class="version">{version}</span>{/if}{/if}
  </span>
</footer>

<style>
  .skip {
    position: fixed;
    top: -5rem;
    left: 1rem;
    z-index: 20;
    background: var(--surface-elevated);
    padding: 0.7rem;
  }
  .boundary-error {
    max-width: 560px;
    margin: 5rem auto;
    padding: 2.5rem clamp(1rem, 4vw, 2.5rem);
    text-align: center;
  }
  .boundary-error .boundary-actions {
    display: flex;
    gap: 0.7rem;
    justify-content: center;
    margin: 1.5rem 0;
    flex-wrap: wrap;
  }
  .skip:focus {
    top: 1rem;
  }
  .site-header {
    height: 76px;
    display: flex;
    align-items: center;
    padding: 0 clamp(1rem, 4vw, 3rem);
    gap: 2rem;
    border-bottom: 1px solid var(--border-subtle);
    background: color-mix(in srgb, var(--surface-panel) 78%, transparent);
    backdrop-filter: blur(20px) saturate(140%);
    -webkit-backdrop-filter: blur(20px) saturate(140%);
    position: sticky;
    top: 0;
    will-change: height;
    z-index: 10;
    box-shadow: 0 1px 0 color-mix(in srgb, var(--border-subtle) 70%, transparent);
    transition:
      height 0.28s cubic-bezier(0.2, 0.8, 0.2, 1),
      background 0.28s ease,
      box-shadow 0.28s ease;
  }
  .site-header.compact {
    height: 56px;
    background: color-mix(in srgb, var(--surface-panel) 90%, transparent);
    box-shadow: 0 10px 34px rgba(4, 18, 12, 0.1);
  }
  .brand {
    display: inline-flex;
    align-items: center;
    gap: 0.38rem;
    font-size: 1.08rem;
    font-weight: 850;
    text-decoration: none;
    color: var(--text-primary);
    white-space: nowrap;
    transition: transform 0.28s ease;
  }
  .brand img {
    width: 1.7rem;
    height: 1.7rem;
    object-fit: contain;
  }
  .boundary-mark {
    width: 3.5rem;
    height: 3.5rem;
    object-fit: contain;
  }
  .site-header.compact .brand {
    transform: scale(0.94);
  }
  .site-header nav {
    display: flex;
    gap: 1.25rem;
    margin-left: auto;
  }
  .site-header nav a {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    color: var(--text-secondary);
    text-decoration: none;
    font-weight: 650;
    font-size: 0.9rem;
    white-space: nowrap;
    padding: 0.48rem 0.62rem;
    border-radius: 999px;
    transition:
      color 0.18s ease,
      background 0.18s ease,
      transform 0.18s ease;
  }
  .site-header nav a :global(svg) {
    flex: 0 0 auto;
  }
  .site-header nav a:hover {
    color: var(--accent-primary);
    background: var(--accent-muted);
    transform: translateY(-1px);
  }
  .appearance {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
  }
  .design {
    position: relative;
    display: inline-flex;
    align-items: center;
    gap: 0;
    margin: 0;
    color: var(--text-muted);
  }
  .design :global(svg) {
    position: absolute;
    left: 0.6rem;
    pointer-events: none;
  }
  .design select {
    width: auto;
    padding: 0.4rem 1.9rem 0.4rem 2rem;
    border-radius: 999px;
    border-color: var(--border-subtle);
    background: var(--surface-panel);
    color: var(--text-primary);
    font-size: 0.85rem;
    font-weight: 650;
    cursor: pointer;
  }
  .design:hover {
    color: var(--text-primary);
  }
  .theme {
    display: inline-flex;
    gap: 2px;
    padding: 3px;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--surface-panel);
  }
  .theme button {
    padding: 0.34rem 0.5rem;
    background: transparent;
    color: var(--text-muted);
    border-radius: 999px;
    transition:
      background 0.15s ease,
      color 0.15s ease;
  }
  .theme button:hover {
    color: var(--text-primary);
    transform: none;
  }
  .theme button.active {
    background: var(--accent-muted);
    color: var(--text-primary);
  }
  footer {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    padding: 2rem clamp(1rem, 4vw, 3rem);
    color: var(--text-muted);
    font-size: 0.86rem;
  }
  @media (max-width: 700px) {
    .site-header {
      height: auto;
      min-height: 68px;
      flex-wrap: wrap;
      gap: 0.8rem;
      padding-top: 0.65rem;
      padding-bottom: 0.65rem;
      backdrop-filter: none;
      -webkit-backdrop-filter: none;
      background: var(--surface-panel);
    }
    .site-header.compact {
      height: auto;
      min-height: 58px;
      padding-top: 0.45rem;
      padding-bottom: 0.45rem;
    }
    .site-header nav {
      position: fixed;
      inset: auto 0 0;
      z-index: 50;
      width: 100%;
      min-width: 0;
      margin: 0;
      padding: 0.45rem max(0.45rem, env(safe-area-inset-right)) calc(0.45rem + env(safe-area-inset-bottom))
        max(0.45rem, env(safe-area-inset-left));
      justify-content: space-around;
      gap: 0.15rem;
      background: color-mix(in srgb, var(--surface-panel) 90%, transparent);
      border-top: 1px solid var(--border-subtle);
      backdrop-filter: blur(20px) saturate(140%);
      box-shadow: 0 -10px 35px rgba(4, 18, 12, 0.12);
    }
    .site-header nav a {
      flex: 1;
      min-width: 0;
      flex-direction: column;
      gap: 0.15rem;
      padding: 0.38rem 0.2rem;
      font-size: 0.68rem;
    }
    .site-header nav a :global(svg) {
      width: 19px;
      height: 19px;
    }
    .appearance {
      margin-left: auto;
    }
    footer {
      flex-direction: column;
      padding-bottom: 6rem;
    }
    .design select {
      max-width: 9rem;
    }
  }
  @media (max-width: 430px) {
    .design {
      display: none;
    }
    /* The language switch stays reachable on phones. */
    .design.language {
      display: inline-flex;
    }
  }
</style>
