<script lang="ts">
  import { type ConfirmView } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";

  // カードの段階を経ずに単独でも出せるよう、Modal の中身の部品にする。単独で出すときは、onBack に閉じる関数を、
  // backLabel に「やめる」を渡す。recommended は、Enter の押し直しで読まないまま上書きが始まらないよう、
  // フォーカスを承認に当てるかを決める。skip は、起動前の確認で「同期せずに起動」を置くときに渡す
  let {
    view,
    recommended,
    onApprove,
    onBack,
    backLabel = "戻る",
    skip,
  }: {
    view: ConfirmView;
    recommended: boolean;
    onApprove: () => void;
    onBack: () => void;
    backLabel?: string;
    skip?: { label: string; onClick: () => void };
  } = $props();

  const id = $props.id();
</script>

<div class="modal-scroll">
  <p class="message" id={`${id}-message`}>{view.message}</p>
  {#if view.files.length > 0}
    <ul class="files" aria-label="変わるファイル">
      {#each view.files as file (file.path)}
        <li><span class="kind">{file.label}</span><span class="path">{file.path}</span></li>
      {/each}
    </ul>
  {/if}
</div>
<!-- 段階を差し替えるとフォーカスはボタンに移るので、何が置き換わるかをボタンの説明として読ませる。一覧は長くなりうるので結ばない -->
<div class="modal-actions">
  <!-- svelte-ignore a11y_autofocus -->
  <button autofocus={!recommended} aria-describedby={`${id}-message`} onclick={onBack}>{backLabel}</button>
  {#if skip}<button onclick={skip.onClick}>{skip.label}</button>{/if}
  <!-- svelte-ignore a11y_autofocus -->
  <button class="primary" autofocus={recommended} aria-describedby={`${id}-message`} onclick={onApprove}>
    {view.action}
  </button>
</div>

<style>
  .message {
    margin: 0 0 var(--space-3);
  }
  .files {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--space-1) var(--space-3);
    margin: 0;
    padding: var(--space-3) var(--space-4);
    list-style: none;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-field);
  }
  /* 変わり方とパスの列を、行をまたいで揃える。display: contents は li の役割を読み上げから外すことがあるので使わない */
  .files li {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: subgrid;
  }
  .kind {
    color: var(--color-muted);
  }
  .path {
    overflow-wrap: anywhere;
  }
</style>
