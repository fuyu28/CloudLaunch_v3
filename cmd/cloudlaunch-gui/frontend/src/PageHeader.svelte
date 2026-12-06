<script lang="ts">
  import type { Snippet } from "svelte";

  let { start, end }: { start: Snippet; end?: Snippet } = $props();
</script>

<!-- ページの上に固定する細いヘッダー。左に見出し、右に操作を置く -->
<header>
  <div class="start">{@render start()}</div>
  {#if end}<div class="end">{@render end()}</div>{/if}
</header>

<style>
  header {
    position: sticky;
    top: 0;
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
  .end {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    gap: var(--space-2);
  }
</style>
