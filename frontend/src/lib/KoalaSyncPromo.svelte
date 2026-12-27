<script lang="ts">
  import { t } from '#lib/i18n';
  const platforms = [
    { name: 'Netflix', icon: '/assets/platforms/netflix.svg' },
    { name: 'YouTube', icon: '/assets/platforms/youtube.svg' },
    { name: 'Twitch', icon: '/assets/platforms/twitch.svg' },
    { name: 'Prime Video', icon: '/assets/platforms/prime-video.svg', wide: true },
    { name: 'Disney+', icon: '/assets/platforms/disney-plus.svg', wide: true },
    { name: 'Jellyfin', icon: '/assets/platforms/jellyfin.svg' },
    { name: 'Emby', icon: '/assets/platforms/emby.svg' },
  ];
</script>

<section class="sync-promo" aria-labelledby="koalasync-title">
  <div class="inner">
    <div class="promo-top">
      <div class="copy">
        <p class="eyebrow">{$t('promo.eyebrow')}</p>
        <h2 id="koalasync-title">{$t('promo.title')}</h2>
        <p class="body">{$t('promo.body')}</p>
      </div>
      <a class="button secondary cta" href="https://sync.koalastuff.net/" target="_blank" rel="noopener noreferrer">
        {$t('promo.cta')} <span aria-hidden="true">↗</span>
      </a>
    </div>

    <div class="platforms" aria-label={$t('promo.platforms')}>
      {#each platforms as platform}
        <div class:wide={platform.wide} class="platform">
          <img src={platform.icon} alt="" width={platform.wide ? 42 : 20} height="20" />
          <span>{platform.name}</span>
        </div>
      {/each}
      <div class="platform more"><span>+ {$t('promo.more')}</span></div>
    </div>

    <p class="trademark">{$t('promo.trademark')}</p>
  </div>
</section>

<style>
  .sync-promo {
    max-width: 1080px;
    margin: 0 auto 3.5rem;
    padding: 0 clamp(1rem, 4vw, 2.5rem);
  }
  .inner {
    border-top: 1px solid var(--border-subtle);
    padding-top: clamp(2.5rem, 5vw, 3.8rem);
    display: grid;
    gap: 1.75rem;
  }
  .promo-top {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 1.5rem;
    flex-wrap: wrap;
  }
  .copy {
    max-width: 36rem;
    display: grid;
    gap: 0.45rem;
  }
  .eyebrow {
    color: var(--accent-primary);
    font-size: 0.72rem;
    font-weight: 760;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    margin: 0;
  }
  h2 {
    font-size: clamp(1.35rem, 2.6vw, 1.95rem);
    font-weight: 760;
    letter-spacing: -0.025em;
    line-height: 1.15;
    margin: 0;
  }
  .body {
    color: var(--text-muted);
    font-size: 0.94rem;
    line-height: 1.55;
    margin: 0;
  }
  .cta {
    border-radius: 999px;
    padding: 0.62rem 1.15rem;
    font-size: 0.88rem;
    flex: 0 0 auto;
    white-space: nowrap;
  }
  .platforms {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.55rem 1.25rem;
  }
  .platform {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    color: var(--text-secondary);
    font-size: 0.82rem;
    font-weight: 600;
    opacity: 0.78;
    transition:
      opacity 180ms ease,
      transform 180ms var(--ease-spring, cubic-bezier(0.34, 1.56, 0.64, 1));
  }
  .platform:hover {
    opacity: 1;
    transform: translateY(-1px);
  }
  .platform img {
    width: 20px;
    height: 20px;
    object-fit: contain;
    flex: 0 0 auto;
  }
  .platform.wide img {
    width: 42px;
  }
  .more {
    color: var(--text-muted);
    font-weight: 550;
  }
  .trademark {
    margin: 0;
    color: var(--text-muted);
    font-size: 0.7rem;
    line-height: 1.5;
    opacity: 0.72;
  }
  @media (max-width: 640px) {
    .promo-top {
      align-items: flex-start;
    }
    .platforms {
      gap: 0.6rem 1rem;
    }
  }
</style>
