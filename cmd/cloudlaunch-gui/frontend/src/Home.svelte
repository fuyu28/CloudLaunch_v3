<script lang="ts">
  import { getHome } from "./home";
  import { go } from "./nav";

  const app = getHome();
</script>

<main>
  {#if app.view?.banner}
    <div class="banner" role="alert">{app.view.banner}</div>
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
        {@const note = app.backupNotes[game.id]}
        <li class="card">
          <div class="head">
            <div class="name">
              {#if game.imageUrl}
                <img class="thumb" src={game.imageUrl} alt="" />
              {/if}
              <div>
                <div class="title">{game.title}</div>
                {#if game.brand}
                  <div class="brand">{game.brand}</div>
                {/if}
              </div>
            </div>
            <div class="buttons">
              <button onclick={() => go(`/game/${encodeURIComponent(game.id)}/edit`)}>編集</button>
              <button disabled={app.openingBackups[game.id]} onclick={() => app.openBackups(game.id)}>バックアップ</button>
              <button disabled={app.checking[game.id] || !!transfer} onclick={() => app.check(game.id, game.title)}>
                {app.checking[game.id] ? "確認中…" : "確認"}
              </button>
            </div>
          </div>
          {#if transfer}
            <progress max="100" value={transfer.progress?.percent ?? 0}></progress>
            <div class="status">{transfer.progress?.text ?? "準備中…"}</div>
          {:else if card}
            {#if card.status}<div class="status">{card.status}</div>{/if}
            {#if card.metaError}<div class="status">{card.metaError}</div>{/if}
            {#if card.error}
              <div class="error-row">
                <span class="error">{card.error}</span>
                {#if card.exeNotFound}
                  <button onclick={() => go(`/game/${encodeURIComponent(game.id)}/edit?focus=exe`)}>実行ファイルを直す</button>
                {/if}
              </div>
            {/if}
            {#if app.dialogs[game.id] && !app.checking[game.id] && !app.pending[game.id]}
              <div>
                <button onclick={() => app.openDialog(game.id, game.title)}>上書き…</button>
              </div>
            {/if}
          {/if}
          {#if note?.status}<div class="status">{note.status}</div>{/if}
          {#if note?.error}<div class="error">{note.error}</div>{/if}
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
    flex-direction: column;
    gap: 6px;
    padding: 12px 16px;
    background: #fff;
    border: 1px solid #e0e0e3;
    border-radius: 8px;
  }
  .head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
  }
  .title {
    font-weight: 600;
  }
  .name,
  .error-row {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .thumb {
    width: 96px;
    height: 54px;
    object-fit: cover;
    border-radius: 4px;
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
  progress {
    width: 100%;
  }
</style>
