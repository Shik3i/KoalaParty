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
  import '../lib/styles/motion.css';
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import Compass from 'phosphor-svelte/lib/Compass';
  import FilmSlate from 'phosphor-svelte/lib/FilmSlate';
  import UsersThree from 'phosphor-svelte/lib/UsersThree';
  import UserCircle from 'phosphor-svelte/lib/UserCircle';
  import ShieldStar from 'phosphor-svelte/lib/ShieldStar';
  import Sun from 'phosphor-svelte/lib/Sun';
  import Moon from 'phosphor-svelte/lib/Moon';
  import Monitor from 'phosphor-svelte/lib/Monitor';
  import Palette from 'phosphor-svelte/lib/Palette';
  import Translate from 'phosphor-svelte/lib/Translate';
  import { LOCALES, locale, setLocale, t, type Locale } from '#lib/i18n';
  import { applyTheme, initialTheme, applyDesign, initialDesign, designs, type Theme, type Design } from '#lib/theme';
  import { establish, subscribePrincipal, type Principal } from '#lib/api';
  import { installButtonMotion } from '#lib/motion';

  let { children } = $props();
  let theme: Theme = $state('system');
  let design: Design = $state('eucalyptus');
  let principal: Principal | null = $state(null);
  let version = $state('');
  let compactHeader = $state(false);
  let appearanceOpen = $state(false);
  let appearanceEl: HTMLDivElement | undefined = $state();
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

      if (scrollable < 80) {
        if (compactHeader) compactHeader = false;
        return;
      }

      if (!compactHeader && y > 56) {
        compactHeader = true;
      } else if (compactHeader && y < 18) {
        compactHeader = false;
      }
    });
  }
  $effect(() => {
    void page.url.pathname;
    appearanceOpen = false;
    handleScroll();
  });

  onMount(() => {
    const cleanupMotion = installButtonMotion();
    theme = initialTheme();
    applyTheme(theme);
    design = initialDesign();
    applyDesign(design);
    handleScroll();

    const unsubscribePrincipal = subscribePrincipal((next) => {
      principal = next;
    });
    const onDocClick = (event: MouseEvent) => {
      if (appearanceOpen && appearanceEl && !appearanceEl.contains(event.target as Node)) {
        appearanceOpen = false;
      }
    };
    const onDocKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && appearanceOpen) appearanceOpen = false;
    };
    document.addEventListener('click', onDocClick);
    document.addEventListener('keydown', onDocKey);

    void (async () => {
      try {
        principal = await establish();
      } catch {}
      try {
        const res = await fetch('/api/version');
        if (res.ok) {
          const info = (await res.json()) as { version?: string };
          version = info.version ?? '';
        }
      } catch {}
    })();

    return () => {
      unsubscribePrincipal();
      cleanupMotion();
      document.removeEventListener('click', onDocClick);
      document.removeEventListener('keydown', onDocKey);
    };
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
      <Compass size={16} weight="bold" />{$t('nav.discover')}
    </a><a href="/rooms" aria-current={current('/rooms') ? 'page' : undefined}>
      <FilmSlate size={16} weight="bold" />{$t('nav.rooms')}
    </a><a href="/friends" aria-current={current('/friends') ? 'page' : undefined}>
      <UsersThree size={16} weight="bold" />{$t('nav.friends')}
    </a>{#if principal?.isAdmin}<a href="/admin" aria-current={current('/admin') ? 'page' : undefined}>
        <ShieldStar size={16} weight="bold" />Admin
      </a>{/if}<a href="/account" aria-current={current('/account') ? 'page' : undefined}>
      <UserCircle size={16} weight="bold" />{$t('nav.account')}
    </a>
  </nav>
  <div class="appearance">
    <label class="lang-chip" title={$t('common.language')}>
      <Translate size={15} weight="bold" aria-hidden="true" />
      <select
        aria-label={$t('common.language')}
        value={$locale}
        onchange={(e) => setLocale(e.currentTarget.value as Locale)}
      >
        {#each LOCALES as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
      </select>
    </label>
    <div class="appearance-menu" bind:this={appearanceEl}>
      <button
        type="button"
        class="ghost appearance-trigger"
        class:open={appearanceOpen}
        aria-expanded={appearanceOpen}
        aria-haspopup="dialog"
        aria-label={$t('layout.design')}
        title={$t('layout.design')}
        data-kp-anim="twinkle"
        onclick={() => (appearanceOpen = !appearanceOpen)}
      >
        <Palette size={17} weight="bold" />
        <span class="swatch-dot" aria-hidden="true"></span>
      </button>
      {#if appearanceOpen}
        <div class="appearance-popover" role="dialog" aria-label={$t('layout.design')}>
          <div class="pop-section">
            <span class="pop-label">{$t('layout.theme')}</span>
            <div class="theme" role="group" aria-label={$t('layout.theme')}>
              {#each themeOptions as option}<button
                  type="button"
                  class:active={theme === option.value}
                  aria-pressed={theme === option.value}
                  aria-label={option.label}
                  title={option.label}
                  onclick={() => setTheme(option.value)}
                >
                  {#if option.value === 'system'}<Monitor
                      size={15}
                      weight="bold"
                    />{:else if option.value === 'light'}<Sun size={15} weight="bold" />{:else}<Moon
                      size={15}
                      weight="bold"
                    />{/if}
                </button>{/each}
            </div>
          </div>
          <div class="pop-section">
            <label class="pop-label" for="design-select">{$t('layout.design')}</label>
            <select
              id="design-select"
              aria-label={$t('layout.design')}
              value={design}
              onchange={(e) => setDesign(e.currentTarget.value as Design)}
            >
              {#each designs as option}<option value={option.value}>{option.label}</option>{/each}
            </select>
          </div>
        </div>
      {/if}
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
    border-radius: var(--radius-sm);
  }
  .boundary-error {
    max-width: 520px;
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
    height: 60px;
    display: flex;
    align-items: center;
    padding: 0 clamp(0.9rem, 3vw, 2.2rem);
    gap: 1.25rem;
    border-bottom: 1px solid color-mix(in srgb, var(--border-subtle) 85%, transparent);
    background: color-mix(in srgb, var(--surface-page) 82%, transparent);
    backdrop-filter: blur(18px) saturate(140%);
    -webkit-backdrop-filter: blur(18px) saturate(140%);
    position: sticky;
    top: 0;
    z-index: 20;
    transition:
      height 240ms var(--ease-smooth, cubic-bezier(0.22, 1, 0.36, 1)),
      background-color 240ms ease,
      border-color 240ms ease,
      box-shadow 240ms ease;
  }
  .site-header.compact {
    height: 50px;
    background: color-mix(in srgb, var(--surface-panel) 92%, transparent);
    box-shadow: 0 4px 20px rgba(4, 18, 12, 0.06);
  }
  .brand {
    display: inline-flex;
    align-items: center;
    gap: 0.42rem;
    font-size: 1rem;
    font-weight: 800;
    letter-spacing: -0.02em;
    text-decoration: none;
    color: var(--text-primary);
    white-space: nowrap;
    transition: transform 220ms var(--ease-spring, cubic-bezier(0.34, 1.56, 0.64, 1));
  }
  .brand:hover {
    transform: scale(1.03);
  }
  .brand:active {
    transform: scale(0.97);
  }
  .brand img {
    width: 1.55rem;
    height: 1.55rem;
    object-fit: contain;
  }
  .boundary-mark {
    width: 3.5rem;
    height: 3.5rem;
    object-fit: contain;
  }
  .site-header nav {
    display: flex;
    gap: 0.25rem;
    margin-left: auto;
  }
  .site-header nav a {
    display: inline-flex;
    align-items: center;
    gap: 0.36rem;
    color: var(--text-muted);
    text-decoration: none;
    font-weight: 600;
    font-size: 0.85rem;
    white-space: nowrap;
    padding: 0.4rem 0.65rem;
    border-radius: 999px;
    transition:
      color 160ms ease,
      background-color 160ms ease,
      transform 180ms var(--ease-spring, cubic-bezier(0.34, 1.56, 0.64, 1));
  }
  .site-header nav a :global(svg) {
    flex: 0 0 auto;
    transition: transform 200ms var(--ease-spring, cubic-bezier(0.34, 1.56, 0.64, 1));
  }
  .site-header nav a:hover {
    color: var(--text-primary);
    background: var(--surface-hover);
  }
  .site-header nav a:hover :global(svg) {
    transform: scale(1.12) translateY(-0.5px);
  }
  .site-header nav a:active {
    transform: scale(0.95);
  }
  .site-header nav a[aria-current='page'] {
    color: var(--text-primary);
    background: var(--accent-muted);
  }
  .appearance {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
  }
  .lang-chip {
    position: relative;
    display: inline-flex;
    align-items: center;
    margin: 0;
    color: var(--text-muted);
    border-radius: 999px;
    transition:
      color 160ms ease,
      background-color 160ms ease;
  }
  .lang-chip:hover {
    color: var(--text-primary);
    background: var(--surface-hover);
  }
  .lang-chip :global(svg) {
    position: absolute;
    left: 0.55rem;
    pointer-events: none;
  }
  .lang-chip select {
    width: auto;
    padding: 0.34rem 0.55rem 0.34rem 1.75rem;
    border: 0;
    border-radius: 999px;
    background: transparent;
    color: inherit;
    font-size: 0.82rem;
    font-weight: 600;
    cursor: pointer;
    box-shadow: none;
  }
  .lang-chip select:hover,
  .lang-chip select:focus {
    border-color: transparent;
    box-shadow: var(--focus-ring);
  }
  .appearance-menu {
    position: relative;
  }
  .appearance-trigger {
    position: relative;
    padding: 0.42rem 0.52rem;
    border-radius: 999px;
    color: var(--text-muted);
  }
  .appearance-trigger.open,
  .appearance-trigger:hover {
    color: var(--text-primary);
    background: var(--surface-hover);
  }
  .swatch-dot {
    position: absolute;
    right: 4px;
    bottom: 4px;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--accent-primary);
    border: 1.5px solid var(--surface-page);
  }
  .appearance-popover {
    position: absolute;
    top: calc(100% + 0.5rem);
    right: 0;
    width: 248px;
    padding: 0.85rem;
    display: grid;
    gap: 0.85rem;
    background: var(--surface-elevated);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-float);
    z-index: 40;
    animation: kp-menu-in 180ms var(--ease-out-expo, cubic-bezier(0.16, 1, 0.3, 1)) both;
    transform-origin: top right;
  }
  .pop-section {
    display: grid;
    gap: 0.4rem;
  }
  .pop-label {
    font-size: 0.72rem;
    font-weight: 700;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    color: var(--text-muted);
  }
  .theme {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 2px;
    padding: 3px;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--surface-panel);
  }
  .theme button {
    padding: 0.38rem 0.25rem;
    font-size: 0.75rem;
    font-weight: 600;
    background: transparent;
    color: var(--text-muted);
    border-radius: var(--radius-xs);
    box-shadow: none;
    gap: 0.28rem;
  }
  .theme button:hover {
    color: var(--text-primary);
    background: var(--surface-hover);
    transform: none;
    box-shadow: none;
  }
  .theme button.active {
    background: var(--accent-muted);
    color: var(--accent-primary);
    font-weight: 700;
  }
  .pop-section select {
    padding: 0.48rem 0.65rem;
    font-size: 0.85rem;
  }
  footer {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    padding: 1.8rem clamp(1rem, 4vw, 3rem);
    color: var(--text-muted);
    font-size: 0.82rem;
    border-top: 1px solid color-mix(in srgb, var(--border-subtle) 55%, transparent);
  }
  footer a {
    color: var(--text-secondary);
    text-decoration: none;
  }
  footer a:hover {
    color: var(--accent-primary);
    text-decoration: underline;
  }
  @media (max-width: 700px) {
    .site-header {
      height: auto;
      min-height: 54px;
      gap: 0.5rem;
      padding: 0.45rem 0.85rem;
      backdrop-filter: none;
      -webkit-backdrop-filter: none;
      background: var(--surface-panel);
    }
    .site-header.compact {
      height: auto;
      min-height: 48px;
      padding: 0.35rem 0.85rem;
    }
    .site-header nav {
      position: fixed;
      inset: auto 0 0;
      z-index: 50;
      width: 100%;
      min-width: 0;
      margin: 0;
      padding: 0.4rem max(0.45rem, env(safe-area-inset-right)) calc(0.4rem + env(safe-area-inset-bottom))
        max(0.45rem, env(safe-area-inset-left));
      justify-content: space-around;
      gap: 0.1rem;
      background: color-mix(in srgb, var(--surface-panel) 94%, transparent);
      border-top: 1px solid var(--border-subtle);
      backdrop-filter: blur(18px) saturate(140%);
      box-shadow: 0 -6px 24px rgba(4, 18, 12, 0.08);
    }
    .site-header nav a {
      flex: 1;
      min-width: 0;
      flex-direction: column;
      gap: 0.15rem;
      padding: 0.36rem 0.2rem;
      font-size: 0.66rem;
      border-radius: var(--radius-sm);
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
      padding-bottom: 5.8rem;
    }
  }
</style>
