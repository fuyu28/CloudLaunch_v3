<script lang="ts">
  import type { Snippet } from "svelte";

  let { start, end }: { start: Snippet; end: Snippet } = $props();
</script>

<!-- ページの上に固定する細いヘッダー。左に見出し、右に操作を置く -->
<header>
  <div class="start">{@render start()}</div>
  <div class="end">{@render end()}</div>
</header>

<style>
  /* 本文の中で重なりの文脈を作る要素（無効のボタンの opacity など）は、z-index がないと後ろから描かれて
     ヘッダーの上に出る。確認ダイアログの背景はこれより上に置く（SyncDialog.svelte） */
  header {
    position: sticky;
    top: 0;
    z-index: 1;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-4);
    height: 56px;
    padding: 0 var(--space-6);
    background: var(--color-surface);
    border-bottom: 1px solid var(--color-border);
  }
  .start {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
  }
  /* ヘッダーの高さに収めるので、長い見出しは 1 行で切る。全体は呼ぶ側が title 属性で見せる */
  .start :global(h1) {
    min-width: 0;
    margin: 0;
    overflow: hidden;
    font-size: var(--text-lg);
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .end {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    gap: var(--space-2);
  }
</style>
