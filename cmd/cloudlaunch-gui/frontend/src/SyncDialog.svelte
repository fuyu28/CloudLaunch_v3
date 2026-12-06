<script lang="ts">
  import type {
    DialogView,
    TransferDirection,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";

  let {
    title,
    view,
    onApprove,
    onClose,
  }: {
    title: string;
    view: DialogView;
    onApprove: (direction: TransferDirection) => void;
    onClose: () => void;
  } = $props();
</script>

<div class="backdrop">
  <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="dialog-title">
    <h2 id="dialog-title">{title}: {view.title}</h2>
    {#if view.warning}<p class="error">{view.warning}</p>{/if}
    <table>
      <thead>
        <tr><th></th><th>この PC</th><th>リモート</th></tr>
      </thead>
      <tbody>
        {#each view.compare as row (row.label)}
          <tr><th>{row.label}</th><td>{row.local}</td><td>{row.remote}</td></tr>
        {/each}
      </tbody>
    </table>
    <ul class="choices">
      {#each view.actions as action (action.direction)}
        <li>
          <button class:primary={action.primary} disabled={action.disabled} onclick={() => onApprove(action.direction)}>
            {action.label}
          </button>
          <span class="note">{action.note}</span>
        </li>
      {/each}
    </ul>
    <div class="actions">
      <button onclick={onClose}>やめる</button>
    </div>
  </div>
</div>

<style>
  .error {
    color: var(--color-error);
    background: var(--color-error-soft);
    padding: 12px;
    border-radius: var(--radius-field);
    overflow-wrap: anywhere;
  }
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 100;
    display: grid;
    place-items: center;
    padding: 24px;
    background: oklch(30% 0.03 281 / 0.4);
  }
  .dialog {
    width: min(680px, 100%);
    max-height: calc(100dvh - 48px);
    overflow: auto;
    padding: 28px;
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-box);
    box-shadow: var(--shadow-lg);
  }
  .dialog h2 {
    margin-top: 0;
    font-size: 20px;
    overflow-wrap: anywhere;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    table-layout: fixed;
    font-size: 13px;
  }
  .dialog th,
  .dialog td {
    padding: 12px;
    border-bottom: 1px solid var(--color-border);
    overflow-wrap: anywhere;
    vertical-align: top;
  }
  thead {
    background: var(--color-bg);
  }
  .dialog th {
    text-align: left;
    font-weight: normal;
    color: var(--color-muted);
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 24px;
    padding-top: 16px;
    border-top: 1px solid var(--color-border);
  }
  .primary {
    font-weight: 600;
  }
  .choices {
    list-style: none;
    padding: 0;
    margin: 24px 0 0;
    display: grid;
    gap: 12px;
  }
  .choices li {
    display: grid;
    grid-template-columns: minmax(140px, auto) 1fr;
    align-items: center;
    gap: 12px;
  }
  .note {
    font-size: 0.875em;
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }
  @media (max-width: 520px) {
    .backdrop { padding: 12px; }
    .dialog { padding: 16px; max-height: calc(100dvh - 24px); }
    .choices li { grid-template-columns: 1fr; gap: 6px; }
    .dialog th, .dialog td { padding: 8px 4px; }
  }
</style>
