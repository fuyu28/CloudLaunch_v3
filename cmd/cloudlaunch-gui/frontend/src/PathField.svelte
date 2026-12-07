<script lang="ts">
  // パスの欄（入力欄と「参照…」）。登録・編集のフォームと、取り込みの入力の段階で、同じ欄の見た目と検査の出し方を使う
  let {
    label,
    value = $bindable(),
    input = $bindable(),
    error = "",
    hint = "",
    onblur,
    onpick,
  }: {
    label: string;
    value: string;
    input?: HTMLInputElement;
    error?: string;
    hint?: string;
    onblur: () => void;
    onpick: () => void;
  } = $props();
</script>

<label>
  {label}
  <span class="path">
    <input bind:this={input} bind:value {onblur} />
    <button onclick={onpick}>参照…</button>
  </span>
  {#if hint}<span class="hint">{hint}</span>{/if}
  <!-- 文がなくても 1 行分の場所を取る。検査の応答で文が出入りして、押している間にボタンがずれないため（#201）。
       この行が欄どうしの間隔を兼ねる -->
  <span class="note error">{error}</span>
</label>

<style>
  label {
    display: grid;
    gap: var(--space-1);
    min-width: 0;
  }
  .path {
    display: flex;
    gap: var(--space-2);
  }
  .path input {
    flex: 1;
    min-width: 0;
  }
  .hint {
    font-size: var(--text-xs);
    color: var(--color-muted);
  }
  .note {
    min-height: 1lh;
    font-size: var(--text-xs);
  }
</style>
