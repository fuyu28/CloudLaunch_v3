// 登録・編集・取り込みのモーダルを閉じても残すもの（下書き、応答の待ち、閉じた後に届いた失敗）。アプリを開いている間だけ持ち、
// 保存しない（docs/adr/2026-12-07_01-44_gui-look-and-screens.md「モーダルを閉じたときの入力」「応答を待つ間に開き直すとき」
// 「閉じた後に届いた失敗の出し方」「取り込みの下書き」）。
// 登録・編集の分は、編集はゲームの ID、登録は空の文字列を鍵にする。モーダルを外しても、開いた画面を離れても残るよう、部品の外に置く
import type {
  FormCheck,
  GameForm,
  ImportCheck,
  ImportRow,
  RemoteGameView,
} from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";

// registerKey は、登録の鍵
export const registerKey = "";

// original は、編集で読み込んだときの値。Go は original と比べて変えた項目だけを書くので、下書きと一緒に残し、下書きを持つ間に
// ほかの PC から同期された項目を古い値で上書きしない
export type Draft = { form: GameForm; original: GameForm | null };

const drafts = new Map<string, Draft>();

// failedChecks は、最後の登録・保存で返った欄ごとのエラー。下書きとは別に持つ。入力を変えずに閉じて下書きを残さないとき
// （開き直すと読み込んだ値が欄に出る）も、直していない欄のエラーを開き直したときに出すため。次の登録・保存を始めたとき、
// 終わったとき、「やめる」で消す
export const failedChecks = new Map<string, FormCheck>();

// formPending は、登録・保存の応答を待っているか。待つ間は開き直させない。開き直すと、送ったのと同じ入力が下書きから戻り、
// 同じゲームをもう一度登録できるうえ、先の応答がその後の下書きを消すため。formFailures は、閉じた後に届いた失敗の文言で、
// 開いた画面（ホームの帯、詳細）に、次に開き直すまで出す
export const formPending = $state<Record<string, boolean>>({});
export const formFailures = $state<Record<string, string>>({});

export function loadDraft(key: string): Draft | null {
  return drafts.get(key) ?? null;
}

export function saveDraft(key: string, draft: Draft) {
  drafts.set(key, draft);
}

export function clearDraft(key: string) {
  drafts.delete(key);
}

// ImportDraft は、取り込みの下書き。chosen と index は入力の段階に出すゲームと開いていたゲームで、開き直したときに
// リモートの一覧を読み直して、消えたゲームを外す。checks と touched は、欄に出していた検査の結果。error は、閉じた後に届いた
// 取り込みの失敗で、開き直すとホームの帯が消えるので、入力の段階に出す
export type ImportDraft = {
  stage: "list" | "input";
  error: string;
  selected: Record<string, boolean>;
  chosen: RemoteGameView[];
  index: number;
  rows: Record<string, ImportRow>;
  checks: Record<string, ImportCheck>;
  touched: Record<string, Partial<Record<keyof ImportCheck, boolean>>>;
};

let importDraft: ImportDraft | null = null;

export function loadImportDraft(): ImportDraft | null {
  return importDraft;
}

export function saveImportDraft(draft: ImportDraft | null) {
  importDraft = draft;
}

// importStatus は、取り込みの応答の待ちと、閉じた後に届いた失敗。登録の formPending・formFailures と同じ扱いにする
export const importStatus = $state({ pending: false, failure: "" });
