<script lang="ts">
  import Plus from "@lucide/svelte/icons/plus";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import Settings from "@lucide/svelte/icons/settings";
  import { getHome } from "./home";
  import { gamePath, go } from "./nav";

  const app = getHome();
</script>

<main>
  <div class="top">
    <h1>CloudLaunch</h1>
    <div class="buttons">
      <button disabled={app.refreshing || !app.view} onclick={app.checkAll}>
        <RefreshCw size={16} />{app.refreshing ? "更新中…" : "更新"}
      </button>
      <button class="primary" onclick={() => go("/new")}><Plus size={16} />ゲームを登録</button>
      <button onclick={() => go("/settings")}><Settings size={16} />設定</button>
    </div>
  </div>

  {#if app.view?.banner}
    <div class="banner" role="alert">{app.view.banner}</div>
  {/if}
  {#if app.removedNotice}
    <div class="banner" role="alert">{app.removedNotice}</div>
  {/if}
  {#if app.view?.settingsNotice}
    <div class="banner settings-notice" role="alert">
      <span>{app.view.settingsNotice}</span>
      <button onclick={() => go("/settings")}>設定を開く</button>
    </div>
  {/if}

  {#if app.refreshError}<p class="error">{app.refreshError}</p>{/if}
  {#if app.loadError}
    <p class="error">一覧を読み込めませんでした: {app.loadError}</p>
  {:else if app.view === null}
    <p>読み込み中…</p>
  {:else if app.view.games.length === 0}
    <p>登録したゲームはありません</p>
  {:else}
    <ul class="games">
      {#each app.view.games as game (game.id)}
        {@const card = app.cards[game.id]}
        {@const transfer = app.transfers[game.id]}
        <li>
          <!-- button の中に置けるのは phrasing content だけなので、div ではなく span を使う -->
          <button class="card" onclick={() => go(gamePath(game.id))}>
            {#if game.imageUrl}
              <img class="thumb" src={game.imageUrl} alt="" />
            {:else}
              <span class="thumb"></span>
            {/if}
            <span class="body">
              <span class="title">{game.title}</span>
              {#if game.brand}<span class="brand">{game.brand}</span>{/if}
              {#if transfer}
                <span class="status">
                  <progress max="100" value={transfer.progress?.percent ?? 0}></progress>
                  <span>{transfer.progress?.text ?? "準備中…"}</span>
                </span>
              {:else if card}
                <span class="status">
                  {#if card.error}<span class="error">{card.error}</span>{:else}<span>{card.status}</span>{/if}
                  {#if card.metaError}<span>{card.metaError}</span>{/if}
                </span>
              {/if}
            </span>
          </button>
        </li>
      {/each}
    </ul>
  {/if}
</main>

<style>
  main {
    padding: var(--space-5) var(--space-6);
  }
  .top {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: var(--space-4);
    margin-bottom: var(--space-5);
  }
  h1 {
    margin: 0;
    font-size: var(--text-xl);
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
  }
  .banner {
    margin-bottom: var(--space-4);
    padding: var(--space-3) var(--space-4);
    background: var(--color-warning-soft);
    border: 1px solid var(--color-warning);
    border-radius: var(--radius-field);
  }
  .settings-notice {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }
  .games {
    display: grid;
    grid-template-columns: repeat(auto-fill, 220px);
    align-items: start;
    gap: var(--space-5);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .card {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    justify-content: flex-start;
    gap: 0;
    width: 100%;
    min-height: 280px;
    padding: 0;
    text-align: left;
    border-radius: var(--radius-box);
    overflow: hidden;
  }
  .card:hover:not(:disabled) {
    background: var(--color-surface);
    border-color: var(--color-border);
    box-shadow: var(--shadow-md);
  }
  .thumb {
    width: 100%;
    height: 160px;
    object-fit: cover;
    background: var(--color-bg);
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    min-width: 0;
    padding: var(--space-3);
    overflow-wrap: anywhere;
  }
  .title {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    font-weight: 600;
  }
  .brand,
  .status {
    font-size: var(--text-xs);
    color: var(--color-muted);
  }
  .status {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    margin-top: var(--space-1);
    padding-top: var(--space-2);
    border-top: 1px solid var(--color-border);
  }
  progress {
    width: 100%;
  }
</style>
