<script lang="ts">
  import ArrowLeft from "@lucide/svelte/icons/arrow-left";
  import Ellipsis from "@lucide/svelte/icons/ellipsis";
  import Play from "@lucide/svelte/icons/play";
  import RefreshCw from "@lucide/svelte/icons/refresh-cw";
  import { getHome } from "./home";
  import { formFailures, formPending } from "./draft.svelte";
  import GameForm from "./GameForm.svelte";
  import Modal from "./Modal.svelte";
  import { back } from "./nav";
  import PageHeader from "./PageHeader.svelte";
  import StatusBadge from "./StatusBadge.svelte";

  let { params }: { params?: { id?: string } } = $props();

  const app = getHome();
  let gameId = $derived(params?.id ?? "");
  let game = $derived(app.view?.games.find((g) => g.id === gameId));
  let card = $derived(app.cards[gameId]);
  let transfer = $derived(app.transfers[gameId]);
  let note = $derived(app.backupNotes[gameId]);
  let checking = $derived(app.isChecking(gameId));
  let playing = $derived(app.isPlaying(gameId));
  // 起動と同期の操作を押せないとき。起動の応答を待つ間と、起動前・終了後の確認の間は、Go が確認と転送を断るので、同期の
  // 操作も押せなくする。全ゲームの確認を待つ間は、どちらも押せる。Go がその確認を打ち切って受け付けるため
  let busy = $derived(
    !!app.checking[gameId] || !!transfer || playing || !!app.launching[gameId] || app.isLaunching(gameId),
  );
  let launchError = $derived(app.launchErrors[gameId]);
  // editing は、編集のモーダルを開いているか。focusExe は、実行ファイルが見つからないエラーから開いたときに、その欄に
  // フォーカスを置くか
  let editing = $state<{ focusExe: boolean } | null>(null);
  let more = $state<HTMLButtonElement>();
  let savePending = $derived(!!formPending[gameId]);
  let saveError = $derived(formFailures[gameId] ?? "");

  // モーダルは閉じたときに開く前にフォーカスのあった要素へ戻すが、メニューの「編集」は閉じたメニューの中にあり、「実行ファイルを
  // 直す」は保存するとエラーと一緒に消えるので、どちらから開くときも先に「⋯」へ移しておく
  function openEdit(focusExe: boolean) {
    if (savePending) return;
    delete formFailures[gameId];
    more?.focus();
    editing = { focusExe };
  }
</script>

<PageHeader>
  {#snippet start()}
    <button class="ghost icon" aria-label="戻る" onclick={back}><ArrowLeft size={20} /></button>
    <h1 title={game?.title}>{game?.title ?? "ゲーム"}</h1>
  {/snippet}
  {#snippet end()}
    {#if game}
      <!-- popover は、外側のクリックと Esc で閉じる。項目を選んだときは popovertargetaction="hide" で閉じる -->
      <button bind:this={more} class="ghost icon more" aria-label="その他の操作" popovertarget="game-actions"><Ellipsis size={20} /></button>
      <div id="game-actions" class="menu" popover="auto" role="group" aria-label="その他の操作">
        <button
          class="ghost"
          popovertarget="game-actions"
          popovertargetaction="hide"
          aria-disabled={savePending}
          onclick={() => openEdit(false)}>編集</button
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
        <div class="played">{game.playSummary}</div>

        <div class="buttons">
          <!-- 押せない間も disabled にせず aria-disabled にする。disabled にするとフォーカスが外れ、閉じたダイアログから
               フォーカスを戻す先がなくなるため -->
          <button class="primary" aria-disabled={busy} onclick={() => !busy && app.launch(game.id)}>
            <Play size={16} />起動
          </button>
          <!-- 「同期…」と「確かめ直す」は、全ゲームの確認を待っている間も押せる。押すと、その確認を打ち切って確かめ直す -->
          <button aria-disabled={busy} onclick={() => !busy && app.sync(game.id, game.title)}>同期…</button>
          <button class="icon" aria-label="確かめ直す" aria-disabled={busy} onclick={() => !busy && app.check(game.id, game.title)}>
            <RefreshCw size={16} />
          </button>
          <StatusBadge badge={card?.badge} {checking} {playing} {transfer} />
        </div>

        {#if launchError}
          <div class="error-row">
            <span class="error">{launchError.error}</span>
            {#if launchError.exeNotFound}
              <button aria-disabled={savePending} onclick={() => openEdit(true)}>実行ファイルを直す</button>
            {/if}
          </div>
        {/if}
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
                <button aria-disabled={savePending} onclick={() => openEdit(true)}>実行ファイルを直す</button>
              {/if}
            </div>
          {/if}
        {/if}
        {#if saveError}<div class="error">{saveError}</div>{/if}
        <!-- 詳細から起動して詳細のまま終わったときも、記録できなかったことに気づけるよう、ホームの上の帯と同じ文言を出す -->
        {#if app.recordErrors[game.id]}<div class="error">{app.recordErrors[game.id]}</div>{/if}
        {#if note?.status}<div class="status">{note.status}</div>{/if}
        {#if note?.error}<div class="error">{note.error}</div>{/if}
      </div>
    </section>
    {#if editing}
      <Modal title="ゲームを編集" onClose={() => (editing = null)}>
        <GameForm
          editGameId={game.id}
          focusExe={editing.focusExe}
          onClose={() => (editing = null)}
          onSaved={app.onEdited}
        />
      </Modal>
    {/if}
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
  .played {
    font-size: var(--text-xs);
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
