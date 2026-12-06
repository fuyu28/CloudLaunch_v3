<script lang="ts">
  import { Button } from "$lib/components/ui/button";
  import * as Card from "$lib/components/ui/card";
  import * as DropdownMenu from "$lib/components/ui/dropdown-menu";
  import { Progress } from "$lib/components/ui/progress";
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
    <Button variant="ghost" onclick={back}>← 戻る</Button>
  </div>

  <!-- 読み直しに失敗しても、前に読んだ一覧にゲームがあれば、操作を出し続ける -->
  {#if app.loadError}<p class="error">一覧を読み込めませんでした: {app.loadError}</p>{/if}
  {#if !game}
    {#if !app.loadError}<p>読み込み中…</p>{/if}
  {:else}
    <Card.Root class="detail-card">
      {#if game.imageUrl}<img class="image" src={game.imageUrl} alt="" />{:else}<div class="image placeholder"></div>{/if}
      <Card.Content class="detail-body">
      <div class="heading">
        <h1>{game.title}</h1>
        <DropdownMenu.Root>
          <DropdownMenu.Trigger aria-label="その他の操作" class="more">⋯</DropdownMenu.Trigger>
          <DropdownMenu.Content align="end">
            <DropdownMenu.Item onclick={() => go(`${gamePath(game.id)}/edit`)}>編集</DropdownMenu.Item>
            <DropdownMenu.Item disabled={app.openingBackups[game.id]} onclick={() => app.openBackups(game.id)}>バックアップ</DropdownMenu.Item>
          </DropdownMenu.Content>
        </DropdownMenu.Root>
      </div>
      {#if game.brand}<div class="brand">{game.brand}</div>{/if}

      <div class="buttons">
        <Button disabled={app.checking[game.id] || !!transfer} onclick={() => app.check(game.id, game.title)}>
          {app.checking[game.id] ? "確認中…" : "確認"}
        </Button>
        {#if !transfer && app.dialogs[game.id] && !app.checking[game.id] && !app.pending[game.id]}
          <Button variant="outline" onclick={() => app.openDialog(game.id, game.title)}>上書き…</Button>
        {/if}
      </div>

      {#if transfer}
        <Progress value={transfer.progress?.percent ?? 0} />
        <div class="status">{transfer.progress?.text ?? "準備中…"}</div>
      {:else if card}
        {#if card.status}<div class="status">{card.status}</div>{/if}
        {#if card.metaError}<div class="status">{card.metaError}</div>{/if}
        {#if card.error}
          <div class="error-row">
            <span class="error">{card.error}</span>
            {#if card.exeNotFound}
              <Button variant="outline" onclick={() => go(`${gamePath(game.id)}/edit?focus=exe`)}>実行ファイルを直す</Button>
            {/if}
          </div>
        {/if}
      {/if}
      {#if note?.status}<div class="status">{note.status}</div>{/if}
      {#if note?.error}<div class="error">{note.error}</div>{/if}
      </Card.Content>
    </Card.Root>
  {/if}
</main>

<style>
  main {
    padding: 24px 32px 100px;
    max-width: 1200px;
  }
  .top {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  :global(.detail-card) {
    margin-top: 24px;
    display: grid;
    grid-template-columns: minmax(220px, 42%) minmax(0, 1fr);
    padding: 24px;
    gap: 32px;
  }
  :global(.detail-body) { padding: 0; display: flex; flex-direction: column; gap: 16px; }
  .heading { display: flex; align-items: flex-start; gap: 16px; }
  h1 { flex: 1; font-size: 1.875rem; font-weight: 700; overflow-wrap: anywhere; }
  :global(.more) { padding: 4px 12px; border-radius: 0.5rem; font-size: 24px; cursor: pointer; }
  :global(.more:hover) { background: var(--muted); }
  .placeholder { background: var(--muted); }
  @media (max-width: 680px) {
    :global(.detail-card) { grid-template-columns: 1fr; }
  }
  .image {
    width: 100%;
    max-width: 480px;
    aspect-ratio: 16 / 9;
    object-fit: cover;
    border-radius: 0.5rem;
  }
  .buttons,
  .error-row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .error {
    color: var(--destructive);
  }
  .brand,
  .status {
    font-size: 0.875em;
    color: var(--muted-foreground);
  }
</style>
