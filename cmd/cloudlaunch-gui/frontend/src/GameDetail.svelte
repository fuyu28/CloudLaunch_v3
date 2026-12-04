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
    <h1>{game?.title ?? "ゲーム"}</h1>
    <button onclick={back}>← 戻る</button>
  </div>

  <!-- 読み直しに失敗しても、前に読んだ一覧にゲームがあれば、操作を出し続ける -->
  {#if app.loadError}<p class="error">一覧を読み込めませんでした: {app.loadError}</p>{/if}
  {#if !game}
    {#if !app.loadError}<p>読み込み中…</p>{/if}
  {:else}
    <section>
      {#if game.imageUrl}<img class="image" src={game.imageUrl} alt="" />{/if}
      {#if game.brand}<div class="brand">{game.brand}</div>{/if}

      <div class="buttons">
        <button disabled={app.checking[game.id] || !!transfer} onclick={() => app.check(game.id, game.title)}>
          {app.checking[game.id] ? "確認中…" : "確認"}
        </button>
        {#if !transfer && app.dialogs[game.id] && !app.checking[game.id] && !app.pending[game.id]}
          <button onclick={() => app.openDialog(game.id, game.title)}>上書き…</button>
        {/if}
        <button onclick={() => go(`${gamePath(game.id)}/edit`)}>編集</button>
        <button disabled={app.openingBackups[game.id]} onclick={() => app.openBackups(game.id)}>バックアップ</button>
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
    </section>
  {/if}
</main>

<style>
  main {
    padding: 16px 24px 80px;
    max-width: 720px;
  }
  .top {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  section {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
    padding: 12px 16px;
    background: #fff;
    border: 1px solid #e0e0e3;
    border-radius: 8px;
  }
  .image {
    width: 100%;
    max-width: 480px;
    aspect-ratio: 16 / 9;
    object-fit: cover;
    border-radius: 4px;
  }
  .buttons,
  .error-row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .error {
    color: #b3261e;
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
