// 登録・編集のモーダルを閉じたときに残す下書き。アプリを開いている間だけ持ち、保存しない
// （docs/adr/2026-12-07_01-44_gui-look-and-screens.md「モーダルを閉じたときの入力」）
import type { FormCheck, GameForm } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";

// original は、編集で読み込んだときの値。Go は original と比べて変えた項目だけを書くので、下書きと一緒に残し、下書きを持つ間に
// ほかの PC から同期された項目を古い値で上書きしない。check は、閉じた後に届いた登録・保存の欄ごとのエラーで、開き直したときに出す
export type Draft = { form: GameForm; original: GameForm | null; check?: FormCheck };

let registerDraft: Draft | null = null;
const editDrafts = new Map<string, Draft>();

// editGameId が空なら登録の下書き
export function loadDraft(editGameId: string): Draft | null {
  return editGameId ? (editDrafts.get(editGameId) ?? null) : registerDraft;
}

export function saveDraft(editGameId: string, draft: Draft) {
  if (editGameId) editDrafts.set(editGameId, draft);
  else registerDraft = draft;
}

export function clearDraft(editGameId: string) {
  if (editGameId) editDrafts.delete(editGameId);
  else registerDraft = null;
}
