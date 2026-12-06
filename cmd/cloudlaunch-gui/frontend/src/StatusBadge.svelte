<script lang="ts">
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import Check from "@lucide/svelte/icons/check";
  import CirclePause from "@lucide/svelte/icons/circle-pause";
  import LoaderCircle from "@lucide/svelte/icons/loader-circle";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import X from "@lucide/svelte/icons/x";
  import {
    BadgeKind,
    TransferDirection,
    type Badge,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import type { Transfer } from "./home";

  // 転送中と確認中は、判定の代わりに進み具合を同じ場所・同じ大きさで出し、カードの高さを変えない
  let {
    badge,
    checking = false,
    transfer,
  }: { badge?: Badge; checking?: boolean; transfer?: Transfer } = $props();

  const icons = {
    [BadgeKind.BadgeUpload]: ArrowUp,
    [BadgeKind.BadgeDownload]: ArrowDown,
    [BadgeKind.BadgeConflict]: TriangleAlert,
    [BadgeKind.BadgeSynced]: Check,
    [BadgeKind.BadgeError]: X,
    [BadgeKind.BadgeDeleted]: Trash2,
    [BadgeKind.BadgeCanceled]: CirclePause,
  };
</script>

{#if transfer}
  {@const Arrow = transfer.direction === TransferDirection.TransferUpload ? ArrowUp : ArrowDown}
  <span class="badge busy"><Arrow size={14} />{transfer.progress?.percent ?? 0}%</span>
{:else if checking}
  <span class="badge busy"><LoaderCircle size={14} class="spin" />確認中</span>
{:else if badge?.kind}
  {@const Icon = icons[badge.kind]}
  <span class="badge" data-kind={badge.kind}><Icon size={14} />{badge.label}</span>
{/if}

<style>
  .badge {
    display: inline-flex;
    flex-shrink: 0;
    align-items: center;
    gap: var(--space-1);
    height: 24px;
    padding: 0 var(--space-2);
    font-size: var(--text-xs);
    font-weight: 600;
    white-space: nowrap;
    border-radius: var(--radius-full);
  }
  .busy,
  [data-kind="deleted"],
  [data-kind="canceled"] {
    color: var(--color-muted);
    background: var(--color-bg);
    box-shadow: inset 0 0 0 1px var(--color-border);
  }
  [data-kind="upload"],
  [data-kind="download"] {
    color: var(--color-primary);
    background: var(--color-primary-soft);
  }
  /* 競合は利用者が選ぶまで解けないので、ほかより目立たせる */
  [data-kind="conflict"] {
    color: var(--color-text);
    background: var(--color-warning);
  }
  [data-kind="synced"] {
    color: var(--color-success);
    background: var(--color-success-soft);
  }
  [data-kind="error"] {
    color: var(--color-error);
    background: var(--color-error-soft);
  }
  .badge :global(.spin) {
    animation: spin 1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
