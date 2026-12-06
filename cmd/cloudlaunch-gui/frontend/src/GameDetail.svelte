<script lang="ts">
  import { getHome } from "./home";
  import { back, gamePath, go } from "./nav";

  let { params }: { params?: { id?: string } } = $props();

  const app = getHome();
  let gameId = $derived(params?.id ?? "");
  let game = $derived(app.view?.games.find((g) => g.id === gameId));
  let card = $derived(app.cards[gameId]);
  let transfer = $derived(app.transfers[gameId]);
  let note = $derived(app.backupNotes[gameId]);
</script>

<main>
  <div class="top">
    <button onclick={back}>← 戻る</button>
    <span>ゲームの詳細</span>
  </div>

  <!-- 読み直しに失敗しても、前に読んだ一覧にゲームがあれば、操作を出し続ける -->
  {#if app.loadError}<p class="error">一覧を読み込めませんでした: {app.loadError}</p>{/if}
  {#if !game}
    {#if !app.loadError}<p>読み込み中…</p>{/if}
  {:else}
    <section>
      <div class="artwork">
        {#if game.imageUrl}<img class="image" src={game.imageUrl} alt="" />{/if}
      </div>
      <div class="info">
      <div class="heading">
        <h1>{game.title}</h1>
        <button class="ghost more" aria-label="その他の操作" popovertarget="game-actions">⋯</button>
        <div id="game-actions" class="menu" popover="auto" role="group" aria-label="その他の操作">
          <button class="ghost" popovertarget="game-actions" popovertargetaction="hide" onclick={() => go(`${gamePath(game.id)}/edit`)}>編集</button>
          <button class="ghost" popovertarget="game-actions" popovertargetaction="hide" disabled={app.openingBackups[game.id]} onclick={() => app.openBackups(game.id)}>バックアップ</button>
        </div>
      </div>
      {#if game.brand}<div class="brand">{game.brand}</div>{/if}

      <div class="buttons">
        <button class="primary" disabled={app.checking[game.id] || !!transfer} onclick={() => app.check(game.id, game.title)}>
          {app.checking[game.id] ? "確認中…" : "確認"}
        </button>
        {#if !transfer && app.dialogs[game.id] && !app.checking[game.id] && !app.pending[game.id]}
          <button onclick={() => app.openDialog(game.id, game.title)}>上書き…</button>
        {/if}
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
              <button onclick={() => go(`${gamePath(game.id)}/edit?focus=exe`)}>実行ファイルを直す</button>
            {/if}
          </div>
        {/if}
      {/if}
      {#if note?.status}<div class="status">{note.status}</div>{/if}
      {#if note?.error}<div class="error">{note.error}</div>{/if}
      </div>
    </section>
  {/if}
</main>

<style>
  main {
    padding: 28px 32px 120px;
    max-width: 1200px;
    margin: 0 auto;
  }
  .top {
    display: flex;
    align-items: center;
    gap: 16px;
    margin-bottom: 24px;
    color: var(--color-muted);
  }
  section {
    display: grid;
    grid-template-columns: 320px minmax(0, 1fr);
    gap: 24px;
    padding: 28px;
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-box);
    box-shadow: var(--shadow-md);
  }
  .artwork {
    aspect-ratio: 4 / 3;
    background: var(--color-bg);
    border-radius: var(--radius-field);
    overflow: hidden;
  }
  .info {
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  h1 {
    margin: 0;
    font-size: 30px;
    line-height: 1.3;
    min-width: 0;
  }
  .heading {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
  }
  .more {
    anchor-name: --game-actions;
    flex-shrink: 0;
    width: 38px;
    padding: 0;
    font-size: 24px;
  }
  .menu {
    position: fixed;
    position-anchor: --game-actions;
    inset: auto;
    top: calc(anchor(bottom) + 6px);
    left: anchor(right);
    translate: -100% 0;
    width: 180px;
    margin: 0;
    padding: 6px;
    background: var(--color-surface);
    color: var(--color-text);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-field);
    box-shadow: var(--shadow-md);
  }
  .menu button {
    width: 100%;
    justify-content: flex-start;
  }
  .image {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
  .buttons,
  .error-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .buttons {
    margin: 8px 0;
  }
  .error {
    color: var(--color-error);
  }
  .brand,
  .status {
    font-size: 0.875em;
    color: var(--color-muted);
  }
  .brand {
    font-size: 18px;
  }
  progress {
    width: 100%;
  }
  @media (max-width: 850px) {
    section { grid-template-columns: minmax(0, 1fr); padding: 20px; }
    .artwork { max-width: 480px; width: 100%; }
  }
</style>
