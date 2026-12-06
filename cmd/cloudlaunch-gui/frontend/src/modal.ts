// 開いているモーダルの重なり。マウスの戻るボタンと Alt+← で、画面を戻す代わりにいちばん上のモーダルを閉じるために持つ。
// モーダルは履歴（URL）に載せない（docs/adr/2026-12-07_01-44_gui-look-and-screens.md「戻るボタンとモーダル」）
const stack: (() => void)[] = [];

// registerModal は、返り値の関数で外す。
export function registerModal(close: () => void): () => void {
  stack.push(close);
  return () => {
    const i = stack.lastIndexOf(close);
    if (i >= 0) stack.splice(i, 1);
  };
}

// closeTopModal は、開いているモーダルがなければ false を返す。
export function closeTopModal(): boolean {
  const close = stack.at(-1);
  if (!close) return false;
  close();
  return true;
}
