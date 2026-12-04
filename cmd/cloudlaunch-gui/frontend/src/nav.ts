// 画面の移り方。「戻る」で、アプリの中で移ってきた画面とそれ以外（読み込み直した直後など）を見分けるため、go で移った画面の
// 履歴に印を付ける
import { push, replace } from "svelte-spa-router";

const mark = "cloudlaunchInApp";

let guard: (() => boolean) | null = null;

export async function go(path: string) {
  await push(path);
  history.replaceState({ ...history.state, [mark]: true }, "");
}

// back は、アプリの中で前の画面があれば戻る。なければホームに置き換える。history.back() だけでは、読み込み直した後や URL を
// 直接開いた後に、アプリの外へ出るか、何も起きない
export function back() {
  if (history.state?.[mark]) history.back();
  else replace("/");
}

// guardBack は、マウスの戻るボタンと Alt+← で戻らせない条件を置く。画面の「← 戻る」を無効にしている間に、ほかの方法で
// 戻らせないため。返り値の関数で外す
export function guardBack(blocked: () => boolean): () => void {
  guard = blocked;
  return () => {
    if (guard === blocked) guard = null;
  };
}

export function backUnlessGuarded() {
  if (!guard?.()) back();
}
