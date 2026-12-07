<script lang="ts">
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import Check from "@lucide/svelte/icons/check";
  import CirclePause from "@lucide/svelte/icons/circle-pause";
  import Gamepad2 from "@lucide/svelte/icons/gamepad-2";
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

  // 転送中・プレイ中・確認中は、判定の代わりにそのことを同じ場所・同じ大きさで出し、カードの高さを変えない
  let {
    badge,
    checking = false,
    playing = false,
    transfer,
  }: { badge?: Badge; checking?: boolean; playing?: boolean; transfer?: Transfer } = $props();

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
  <span class="badge"><Arrow size={14} />{transfer.progress?.percent ?? 0}%</span>
{:else if playing}
  <span class="badge"><Gamepad2 size={14} />プレイ中</span>
{:else if checking}
  <span class="badge"><LoaderCircle size={14} class="spin" />確認中</span>
{:else if badge?.kind}
  {@const Icon = icons[badge.kind]}
  <span class="badge" data-kind={badge.kind}><Icon size={14} />{badge.label}</span>
{/if}

<style>
  /* 色は、手を打つ必要のある異常（競合・エラー）にだけ付ける。ほかは文字色か薄い文字色で、塗りは付けない */
  .badge {
    display: inline-flex;
    flex-shrink: 0;
    align-items: center;
    gap: var(--space-1);
    height: 24px;
    font-size: var(--text-xs);
    font-weight: 600;
    white-space: nowrap;
    color: var(--color-muted);
  }
  [data-kind="upload"],
  [data-kind="download"] {
    color: var(--color-text);
  }
  [data-kind="conflict"] {
    color: var(--color-warning);
  }
  [data-kind="error"] {
    color: var(--color-error);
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
