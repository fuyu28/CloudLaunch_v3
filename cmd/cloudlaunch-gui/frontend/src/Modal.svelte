<script lang="ts">
  import { onMount, type Snippet } from "svelte";
  import { registerModal } from "./modal";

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

<dialog bind:this={dialog} aria-labelledby={`${id}-title`} onclose={() => !unmounting && onClose()}>
  <h2 id={`${id}-title`}>{title}</h2>
  {@render children()}
</dialog>

<style>
  dialog {
    width: min(640px, calc(100vw - 2 * var(--space-5)));
    max-height: calc(100dvh - 2 * var(--space-5));
    padding: var(--space-5);
    color: var(--color-text);
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-box);
    box-shadow: var(--shadow-lg);
  }
  dialog::backdrop {
    background: var(--color-backdrop);
  }
  h2 {
    margin: 0 0 var(--space-2);
    font-size: var(--text-lg);
    overflow-wrap: anywhere;
  }
</style>
