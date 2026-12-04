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
    <h1>ゲーム</h1>
    <div class="buttons">
      <button disabled={app.refreshing || !app.view} onclick={app.checkAll}>{app.refreshing ? "更新中…" : "更新"}</button>
      <button onclick={() => go("/new")}>ゲームを登録</button>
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
    padding: 16px 24px 80px;
  }
  .banner {
    margin: -16px -24px 16px;
    padding: 8px 24px;
    background: #fff4d6;
    border-bottom: 1px solid #e8c766;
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
  }
  .error {
    color: #b3261e;
  }
  .games {
    list-style: none;
    padding: 0;
    display: grid;
    gap: 8px;
  }
  .card {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    padding: 12px 16px;
    font: inherit;
    color: inherit;
    text-align: left;
    background: #fff;
    border: 1px solid #e0e0e3;
    border-radius: 8px;
    cursor: pointer;
  }
  .card:hover {
    border-color: #b0b0b5;
  }
  .body {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }
  .title {
    font-weight: 600;
  }
  .thumb {
    flex: none;
    width: 96px;
    height: 54px;
    object-fit: cover;
    border-radius: 4px;
    background: #ececef;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
  .brand,
  .status {
    font-size: 0.875em;
    color: #6e6e73;
  }
  .status {
    display: flex;
    gap: 12px;
  }
  progress {
    width: 100%;
  }
</style>
