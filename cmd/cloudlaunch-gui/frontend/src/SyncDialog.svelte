<script lang="ts">
  import { untrack } from "svelte";
  import Cloud from "@lucide/svelte/icons/cloud";
  import Monitor from "@lucide/svelte/icons/monitor";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import {
    TransferDirection,
    type DialogView,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import ConfirmStep from "./ConfirmStep.svelte";
  import Modal from "./Modal.svelte";

  // initial を渡すと、その向きの確かめの段階から単独で開き、「戻る」の代わりに「やめる」を置く（起動前の Pull と終了後の
  // Push）。onSkip を渡すと、どの段階にも「同期せずに起動」を置く（起動前の確認）
  let {
    view,
    onApprove,
    onClose,
    initial,
    onSkip,
  }: {
    view: DialogView;
    onApprove: (direction: TransferDirection) => void;
    onClose: () => void;
    initial?: TransferDirection;
    onSkip?: () => void;
  } = $props();

  const id = $props.id();
  // chosen は、確かめの段階にいる間の向き。閉じると部品ごと外れるので、開き直すとカードの段階から始まる
  let chosen = $state<TransferDirection | null>(untrack(() => initial ?? null));
  const skip = $derived(onSkip && { label: "同期せずに起動", onClick: onSkip });
  // returned は、確かめの段階から戻った後に、選んでいたカードへフォーカスを戻すために使う
  let returned = $state<TransferDirection | null>(null);
  const chosenSide = $derived(view.sides.find((s) => s.direction === chosen));
</script>

<Modal title={view.title} {onClose}>
  {#if chosenSide?.confirm}
    <ConfirmStep
      view={chosenSide.confirm}
      recommended={chosenSide.recommended}
      onApprove={() => onApprove(chosenSide.direction)}
      onBack={initial
        ? onClose
        : () => {
            returned = chosen;
            chosen = null;
          }}
      backLabel={initial ? "やめる" : "戻る"}
      {skip}
    />
  {:else}
    <div class="modal-scroll">
      <p class="situation">{view.situation}</p>
      {#if view.warning}<p class="error warning">{view.warning}</p>{/if}
      <div class="sides">
        {#each view.sides as side (side.direction)}
          <!-- 名前だけを読ませ、中身は説明として読ませる。中身をすべて名前にすると、カードを名前で探せない -->
          <!-- svelte-ignore a11y_autofocus -->
          <button
            class="side"
            class:recommended={side.recommended}
            class:overwrite={!side.recommended && !side.disabled}
            disabled={side.disabled}
            autofocus={returned ? side.direction === returned : side.recommended}
            aria-label={side.name}
            aria-describedby={`${id}-${side.direction}-tag ${id}-${side.direction}`}
            onclick={() => (chosen = side.direction)}
          >
            <span class="head">
              {#if side.direction === TransferDirection.TransferUpload}<Monitor size={18} />{:else}<Cloud size={18} />{/if}
              <span class="name">{side.name}</span>
              {#if side.tag}
                <span class="tag" id={`${id}-${side.direction}-tag`}>
                  {#if !side.recommended}<TriangleAlert size={14} />{/if}{side.tag}
                </span>
              {/if}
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
    </div>
    <div class="modal-actions">
      <!-- おすすめがない（競合・変更なし）ときは、Enter の押し直しで上書きが始まらないよう、やめるにフォーカスを当てる -->
      <!-- svelte-ignore a11y_autofocus -->
      <button autofocus={!returned && !view.sides.some((s) => s.recommended)} onclick={onClose}>やめる</button>
      {#if skip}<button onclick={skip.onClick}>{skip.label}</button>{/if}
    </div>
  {/if}
</Modal>

<style>
  .situation {
    margin: 0 0 var(--space-4);
    color: var(--color-muted);
  }
  .warning {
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
  /* 紫は押して決めるところ（おすすめの枠）にだけ使い、カードの面は塗らない */
  .side.recommended {
    border-color: var(--color-primary);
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
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    font-size: var(--text-xs);
    font-weight: 600;
  }
  .recommended .tag {
    color: var(--color-primary);
  }
  .overwrite .tag {
    color: var(--color-warning);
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
</style>
