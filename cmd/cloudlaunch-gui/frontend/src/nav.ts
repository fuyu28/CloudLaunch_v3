// 画面の移り方。「戻る」で、アプリの中で移ってきた画面とそれ以外（URL を直接開いた画面など）を見分けるため、go で移った画面の
// 履歴に印を付ける
import { push, replace } from "svelte-spa-router";

const mark = "cloudlaunchInApp";

let guard: { blocked: () => boolean; close: () => void } | null = null;

export async function go(path: string) {
  await push(path);
  history.replaceState({ ...history.state, [mark]: true }, "");
}

// swap は、今の画面を置き換える。svelte-spa-router の replace は history.state を引き継ぐので、戻る先は置き換える前の画面の
// ままになる
export function swap(path: string) {
  replace(path);
}

// leaveToHome は、今の画面をホームに置き換え、印を外す。印を残すと、ホームで「戻る」を押したときに、見た目の変わらない
// 1 つ前の履歴へ移るため
export async function leaveToHome() {
  await replace("/");
  const { [mark]: _, ...state } = history.state ?? {};
  history.replaceState(state, "");
}

// back は、アプリの中で前の画面があれば戻る。なければホームに置き換える。history.back() だけでは、URL を直接開いた画面や
// ホームから、アプリの外へ出るか、何も起きない
export function back() {
  if (history.state?.[mark]) history.back();
  else replace("/");
}

// guardBack は、マウスの戻るボタンと Alt+← で戻らせない条件を置く。画面の「← 戻る」を無効にしている間に、ほかの方法で
// 戻らせないため。close を渡すと、戻る代わりにそれを呼ぶ。画面の「← 戻る」が前の画面以外へ移すときに、ほかの方法でも
// 同じ行き先にするため。返り値の関数で外す
export function guardBack(blocked: () => boolean, close: () => void = back): () => void {
  const g = { blocked, close };
  guard = g;
  return () => {
    if (guard === g) guard = null;
  };
}

export function backUnlessGuarded() {
  if (!guard) back();
  else if (!guard.blocked()) guard.close();
}

export function gamePath(gameId: string): string {
  return `/game/${encodeURIComponent(gameId)}`;
}
