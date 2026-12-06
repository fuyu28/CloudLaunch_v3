<script lang="ts">
  import { getHome } from "./home";
  import { gamePath, go } from "./nav";

  const app = getHome();
</script>

<main>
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

  <div class="top">
    <h1>CloudLaunch</h1>
    <div class="buttons">
      <button disabled={app.refreshing || !app.view} onclick={app.checkAll}>{app.refreshing ? "更新中…" : "更新"}</button>
      <button class="primary" onclick={() => go("/new")}>ゲームを登録</button>
      <button onclick={() => go("/settings")}>設定</button>
    </div>
  </div>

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
                <progress max="100" value={transfer.progress?.percent ?? 0}></progress>
                <span class="status">{transfer.progress?.text ?? "準備中…"}</span>
              {:else if card}
                <span class="status">
                  {#if card.error}<span class="error">{card.error}</span>{:else}{card.status}{/if}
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
    padding: 28px 32px 120px;
  }
  .banner {
    margin-bottom: 16px;
    padding: 12px 16px;
    background: var(--color-warning-soft);
    border: 1px solid var(--color-warning);
    border-radius: var(--radius-field);
  }
  .settings-notice {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .top {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 16px;
    flex-wrap: wrap;
    margin-bottom: 24px;
  }
  h1 {
    margin: 0;
    font-size: 28px;
    font-weight: 700;
  }
  .error {
    color: var(--color-error);
  }
  .games {
    list-style: none;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(220px, 100%), 220px));
    gap: 20px;
    margin: 0;
    align-items: start;
  }
  .card {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    justify-content: flex-start;
    gap: 0;
    width: 100%;
    height: auto;
    min-height: 284px;
    padding: 0;
    font: inherit;
    color: inherit;
    text-align: left;
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-box);
    box-shadow: var(--shadow-sm);
    overflow: hidden;
    cursor: pointer;
  }
  .card:hover {
    background: var(--color-surface);
    border-color: var(--color-border);
    box-shadow: var(--shadow-md);
  }
  .body {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
    padding: 12px;
  }
  .title {
    font-weight: 600;
    font-size: 15px;
    line-height: 1.4;
    min-height: 42px;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .thumb {
    flex: none;
    width: 100%;
    height: 160px;
    object-fit: cover;
    background: var(--color-bg);
  }
  .buttons {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
  }
  .brand,
  .status {
    font-size: 0.875em;
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }
  .status {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-top: 6px;
    padding-top: 8px;
    border-top: 1px solid var(--color-border);
  }
  progress {
    width: 100%;
  }
</style>
