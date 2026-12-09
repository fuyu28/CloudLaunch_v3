// 開いているモーダルの重なり。マウスの戻るボタンと Alt+← で、画面を戻す代わりにいちばん上のモーダルを閉じるために持つ。
// モーダルは履歴（URL）に載せない（docs/adr/2026-12-07_01-44_gui-look-and-screens.md「戻るボタンとモーダル」）
const stack: (() => void)[] = [];

// modals.open は、開いているモーダルの数。終了後の確認ダイアログを、ほかのモーダルが閉じるまで待たせるのに使う
export const modals = $state({ open: 0 });

// registerModal は、返り値の関数で外す。
export function registerModal(close: () => void): () => void {
  stack.push(close);
  modals.open = stack.length;
  return () => {
    const i = stack.lastIndexOf(close);
    if (i >= 0) stack.splice(i, 1);
    modals.open = stack.length;
  };
}

// closeTopModal は、開いているモーダルがなければ false を返す。
export function closeTopModal(): boolean {
  const close = stack.at(-1);
  if (!close) return false;
  close();
  return true;
}
