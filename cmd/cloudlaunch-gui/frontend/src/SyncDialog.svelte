<script lang="ts">
  import { Button } from "$lib/components/ui/button";
  import * as Dialog from "$lib/components/ui/dialog";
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

<Dialog.Root open={true} onOpenChange={(open) => { if (!open) onClose(); }}>
  <Dialog.Content class="sync-dialog" showCloseButton={false}>
    <Dialog.Header>
      <Dialog.Title>{title}: {view.title}</Dialog.Title>
      <Dialog.Description>この PC とリモートを比較し、同期の向きを選んでください。</Dialog.Description>
    </Dialog.Header>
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
          <Button variant={action.primary ? "default" : "outline"} disabled={action.disabled} onclick={() => onApprove(action.direction)}>
            {action.label}
          </Button>
          <span class="note">{action.note}</span>
        </li>
      {/each}
    </ul>
    <div class="actions">
      <Button variant="ghost" onclick={onClose}>やめる</Button>
    </div>
  </Dialog.Content>
</Dialog.Root>

<style>
  .error {
    color: var(--destructive);
  }
  th {
    padding: 12px;
    text-align: left;
    font-weight: normal;
    color: var(--muted-foreground);
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }
  td { padding: 12px; overflow-wrap: anywhere; }
  table { width: 100%; font-size: 0.875rem; }
  tr { border-bottom: 1px solid var(--border); }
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
    color: var(--muted-foreground);
  }
</style>
