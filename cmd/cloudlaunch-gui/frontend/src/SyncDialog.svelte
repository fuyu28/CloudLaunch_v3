<script lang="ts">
  import Cloud from "@lucide/svelte/icons/cloud";
  import Monitor from "@lucide/svelte/icons/monitor";
  import {
    TransferDirection,
    type DialogView,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import Modal from "./Modal.svelte";

  let {
    view,
    onApprove,
    onClose,
  }: {
    view: DialogView;
    onApprove: (direction: TransferDirection) => void;
    onClose: () => void;
  } = $props();

  const id = $props.id();
</script>

<Modal title={view.title} {onClose}>
  <p class="situation">{view.situation}</p>
  {#if view.warning}<p class="error">{view.warning}</p>{/if}
  <div class="sides">
    {#each view.sides as side (side.direction)}
      <!-- 名前だけを読ませ、中身は説明として読ませる。中身をすべて名前にすると、カードを名前で探せない -->
      <!-- svelte-ignore a11y_autofocus -->
      <button
        class="side"
        class:recommended={side.recommended}
        class:overwrite={!side.recommended && !side.disabled}
        disabled={side.disabled}
        autofocus={side.recommended}
        aria-label={side.name}
        aria-describedby={`${id}-${side.direction}`}
        onclick={() => onApprove(side.direction)}
      >
        <span class="head">
          {#if side.direction === TransferDirection.TransferUpload}<Monitor size={18} />{:else}<Cloud size={18} />{/if}
          <span class="name">{side.name}</span>
          {#if side.tag}<span class="tag">{side.tag}</span>{/if}
        </span>
        <span class="body" id={`${id}-${side.direction}`}>
          <span class="rows">
            {#each side.rows as row (row.label)}
              <span class="label">{row.label}</span><span>{row.value}</span>
            {/each}
          </span>
          {#if !side.disabled}<span class="action">{side.action}</span>{/if}
          <span class="detail">{side.detail}</span>
        </span>
      </button>
    {/each}
  </div>
  <div class="actions">
    <!-- おすすめがない（競合・変更なし）ときは、Enter の押し直しで上書きが始まらないよう、やめるにフォーカスを当てる -->
    <!-- svelte-ignore a11y_autofocus -->
    <button autofocus={!view.sides.some((s) => s.recommended)} onclick={onClose}>やめる</button>
  </div>
</Modal>

<style>
  .situation {
    margin: 0 0 var(--space-4);
    color: var(--color-muted);
  }
  .error {
    margin: 0 0 var(--space-4);
  }
  .sides {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-3);
  }
  .side {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    justify-content: flex-start;
    gap: var(--space-3);
    padding: var(--space-4);
    text-align: left;
    font-weight: normal;
    border-width: 2px;
    border-radius: var(--radius-box);
    overflow-wrap: anywhere;
  }
  .side.recommended {
    border-color: var(--color-primary);
    background: var(--color-primary-soft);
  }
  .side.recommended:hover:not(:disabled) {
    border-color: var(--color-primary-hover);
  }
  .side.overwrite:hover:not(:disabled) {
    border-color: var(--color-warning);
    background: var(--color-warning-soft);
  }
  .head {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  .name {
    flex: 1;
    font-size: var(--text-md);
    font-weight: 600;
  }
  .tag {
    padding: 0 var(--space-2);
    font-size: var(--text-xs);
    font-weight: 600;
    border-radius: var(--radius-full);
  }
  .recommended .tag {
    color: var(--color-on-primary);
    background: var(--color-primary);
  }
  .overwrite .tag {
    color: var(--color-text);
    background: var(--color-warning);
  }
  .body {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .rows {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--space-1) var(--space-3);
  }
  .label,
  .detail {
    color: var(--color-muted);
  }
  .action {
    font-weight: 600;
  }
  .detail {
    font-size: var(--text-xs);
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    margin-top: var(--space-5);
  }
</style>
