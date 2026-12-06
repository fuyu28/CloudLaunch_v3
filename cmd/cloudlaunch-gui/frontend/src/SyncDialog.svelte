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
    color: #b3261e;
  }
  /* z-index を持つヘッダー（PageHeader.svelte）も覆う */
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 2;
    display: grid;
    place-items: center;
    background: rgb(0 0 0 / 0.3);
  }
  .dialog {
    min-width: 360px;
    padding: 16px 20px;
    background: #fff;
    border-radius: 8px;
  }
  .dialog h2 {
    margin-top: 0;
    font-size: 1.1em;
  }
  .dialog th {
    padding-right: 16px;
    text-align: left;
    font-weight: normal;
    color: #6e6e73;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }
  .primary {
    font-weight: 600;
  }
  .dialog td {
    padding-right: 16px;
  }
  .choices {
    list-style: none;
    padding: 0;
    margin: 16px 0 0;
    display: grid;
    gap: 8px;
  }
  .choices li {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .note {
    font-size: 0.875em;
    color: #6e6e73;
  }
</style>
