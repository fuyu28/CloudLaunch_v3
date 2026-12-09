<script lang="ts">
  import { onMount, type Snippet } from "svelte";
  import { registerModal } from "./modals.svelte";

  // onClose は、Esc・戻るボタン・close() のどれで閉じても呼ばれる。呼ばれたら、呼ぶ側がこの部品を外す
  let { title, onClose, children }: { title: string; onClose: () => void; children: Snippet } = $props();

  const id = $props.id();
  let dialog: HTMLDialogElement;
  // unmounting は、呼ぶ側が先に外したときに、外すために閉じた close で onClose を呼び直さないために使う
  let unmounting = false;

  // showModal は、フォーカスを中に閉じ込め、Esc で閉じ、閉じたら開く前の要素にフォーカスを戻す。背景のクリックでは閉じない。
  // 呼ぶ側が先に外したとき（やめる・承認）は、外す時点で <dialog> がもう DOM にないので標準の戻し方が効かず、自分で戻す
  // 中の autofocus が当たる前に読む
  const opener = document.activeElement;
  onMount(() => {
    dialog.showModal();
    const unregister = registerModal(() => dialog.close());
    return () => {
      unregister();
      unmounting = true;
      if (!dialog.open) return;
      dialog.close();
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus();
    };
  });
</script>

<!-- 見出し・スクロールする中身・下に固定のボタンの列の 3 段にする。中身の部品は、スクロールする部分に modal-scroll、
     ボタンの列に modal-actions のクラスを付ける。中身は入れ物の子なので、ボタンの列を呼ぶ側から snippet で渡せないため。
     付けなければ、中身の全体がスクロールする -->
<dialog bind:this={dialog} aria-labelledby={`${id}-title`} onclose={() => !unmounting && onClose()}>
  <h2 id={`${id}-title`}>{title}</h2>
  <div class="content">{@render children()}</div>
</dialog>

<style>
  dialog {
    width: min(640px, calc(100vw - 2 * var(--space-5)));
    max-height: calc(100dvh - 2 * var(--space-5));
    padding: 0;
    color: var(--color-text);
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-box);
    box-shadow: var(--shadow-lg);
    overflow: hidden;
  }
  /* 閉じている <dialog> は display: none なので、開いている間だけ縦に並べる */
  dialog[open] {
    display: flex;
    flex-direction: column;
  }
  dialog::backdrop {
    background: var(--color-backdrop);
  }
  h2 {
    flex: none;
    margin: 0;
    padding: var(--space-5) var(--space-5) var(--space-2);
    font-size: var(--text-lg);
    overflow-wrap: anywhere;
  }
  .content {
    display: flex;
    flex: 1 1 auto;
    flex-direction: column;
    min-height: 0;
    padding: 0 var(--space-5) var(--space-5);
    overflow: auto;
  }
  /* スクロールの枠を窓の端まで広げ、欄のフォーカスの枠が切れないよう、その分を内側の余白に戻す */
  .content :global(.modal-scroll) {
    flex: 1 1 auto;
    min-height: 0;
    margin: 0 calc(-1 * var(--space-5));
    padding: var(--space-1) var(--space-5);
    overflow: auto;
  }
  .content :global(.modal-actions) {
    display: flex;
    flex: none;
    justify-content: flex-end;
    gap: var(--space-2);
    padding-top: var(--space-4);
  }
</style>
