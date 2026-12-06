<script lang="ts">
  import ArrowLeft from "@lucide/svelte/icons/arrow-left";
  import Ellipsis from "@lucide/svelte/icons/ellipsis";
  import { getHome } from "./home";
  import { back, gamePath, go } from "./nav";
  import PageHeader from "./PageHeader.svelte";

  let { params }: { params?: { id?: string } } = $props();

  const app = getHome();
  let gameId = $derived(params?.id ?? "");
  let game = $derived(app.view?.games.find((g) => g.id === gameId));
  let card = $derived(app.cards[gameId]);
  let transfer = $derived(app.transfers[gameId]);
  let note = $derived(app.backupNotes[gameId]);
</script>

<PageHeader>
  {#snippet start()}
    <button class="ghost icon" aria-label="戻る" onclick={back}><ArrowLeft size={20} /></button>
    <h1 title={game?.title}>{game?.title ?? "ゲーム"}</h1>
  {/snippet}
  {#snippet end()}
    {#if game}
      <!-- popover は、外側のクリックと Esc で閉じる。項目を選んだときは popovertargetaction="hide" で閉じる -->
      <button class="ghost icon more" aria-label="その他の操作" popovertarget="game-actions"><Ellipsis size={20} /></button>
      <div id="game-actions" class="menu" popover="auto" role="group" aria-label="その他の操作">
        <button
          class="ghost"
          popovertarget="game-actions"
          popovertargetaction="hide"
          onclick={() => go(`${gamePath(game.id)}/edit`)}>編集</button
        >
        <button
          class="ghost"
          popovertarget="game-actions"
          popovertargetaction="hide"
          disabled={app.openingBackups[game.id]}
          onclick={() => app.openBackups(game.id)}>バックアップ</button
        >
      </div>
    {/if}
  {/snippet}
</PageHeader>

<main>
  <!-- 読み直しに失敗しても、前に読んだ一覧にゲームがあれば、操作を出し続ける -->
  {#if app.loadError}<p class="error">一覧を読み込めませんでした: {app.loadError}</p>{/if}
  {#if !game}
    {#if !app.loadError}<p>読み込み中…</p>{/if}
  {:else}
    <section>
      <div class="artwork">
        {#if game.imageUrl}<img src={game.imageUrl} alt="" />{/if}
      </div>
      <div class="info">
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
    max-width: 1200px;
    margin: 0 auto;
    padding: var(--space-5) var(--space-6);
  }
  section {
    display: grid;
    grid-template-columns: 320px minmax(0, 1fr);
    gap: var(--space-5);
    padding: var(--space-5);
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-box);
    box-shadow: var(--shadow-md);
  }
  .artwork {
    aspect-ratio: 4 / 3;
    overflow: hidden;
    background: var(--color-bg);
    border-radius: var(--radius-field);
  }
  .artwork img {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
  .info {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    min-width: 0;
    overflow-wrap: anywhere;
  }
  /* ヘッダーの高さに収めるので、長いタイトルは 1 行で切り、全体は title 属性で見せる */
  h1 {
    min-width: 0;
    margin: 0;
    overflow: hidden;
    font-size: var(--text-lg);
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .icon {
    flex-shrink: 0;
    width: 36px;
    padding: 0;
  }
  .more {
    anchor-name: --game-actions;
  }
  /* メニューは top layer に出るので、ボタンの位置は anchor で取り、右端を揃える */
  .menu {
    position: fixed;
    position-anchor: --game-actions;
    position-area: block-end span-inline-start;
    inset: auto;
    width: 180px;
    margin: var(--space-1) 0;
    padding: var(--space-1);
    color: var(--color-text);
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-field);
    box-shadow: var(--shadow-md);
  }
  .menu button {
    width: 100%;
    justify-content: flex-start;
  }
  .brand {
    font-size: var(--text-md);
    color: var(--color-muted);
  }
  .buttons,
  .error-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
  }
  .status {
    color: var(--color-muted);
  }
  progress {
    width: 100%;
  }
  /* 最小の幅（720px）でも右の情報が狭くなりすぎないよう、この幅より狭いと画像の下に情報を回す */
  @media (max-width: 860px) {
    section {
      grid-template-columns: minmax(0, 1fr);
    }
    /* 最小の高さ（520px）でも、画像の下の同期の操作が窓に入る大きさにとどめる */
    .artwork {
      width: 100%;
      max-width: 320px;
    }
  }
</style>
