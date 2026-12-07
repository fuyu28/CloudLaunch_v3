// App が持つ一覧とカードの状態を、ホームと詳細の画面に渡すコンテキスト。状態は画面を移っても消さないよう App に置き、画面は
// ゲッターで今の値を読む
import { createContext } from "svelte";
import type {
  BackupView,
  Badge,
  HomeView,
  ProgressEvent,
  TransferDirection,
} from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";

export type CardState = { status: string; badge: Badge; error: string; exeNotFound: boolean; metaError: string };
export type Transfer = { title: string; direction: TransferDirection; progress: ProgressEvent | null; cancelError: string };

export type HomeContext = {
  readonly view: HomeView | null;
  readonly loadError: string;
  readonly cards: Record<string, CardState>;
  readonly checking: Record<string, boolean>;
  readonly transfers: Record<string, Transfer>;
  readonly backupNotes: Record<string, BackupView>;
  readonly openingBackups: Record<string, boolean>;
  readonly refreshing: boolean;
  readonly refreshError: string;
  // removedNotice は、詳細で開いていたゲームが一覧から消えてホームに戻したときに、ホームの帯に出す文言
  readonly removedNotice: string;
  // registerError は、閉じた後に届いた登録の失敗を、ホームの帯に出す文言
  readonly registerError: string;
  // registerPending は、登録の応答を待っているか。待つ間は、閉じた登録のモーダルを開き直させない
  readonly registerPending: boolean;
  openRegister: () => void;
  // openRegisterOnHome は、ホーム以外の画面から登録を開くときに使い、次にホームを開いたときに開かせる。今の画面のボタンから
  // 開くと、閉じたときにフォーカスを戻す先が、外れた画面のボタンになるため。takeRegisterOnHome は、ホームが開いたときに、
  // 頼まれていたかを返して下ろす
  openRegisterOnHome: () => void;
  takeRegisterOnHome: () => boolean;
  onEdited: (gameId: string) => void;
  // savePending と saveErrors は、編集のモーダルを閉じた後も詳細を離れても残るよう、ゲームごとに App が持つ。savePending の間は
  // 開き直させない。開き直すと、送ったのと同じ入力が下書きから戻り、先の応答がその後の下書きを消すため
  readonly savePending: Record<string, boolean>;
  readonly saveErrors: Record<string, string>;
  onSavePending: (gameId: string, pending: boolean) => void;
  // onSaveFailed は、空の文言で消す
  onSaveFailed: (gameId: string, message: string) => void;
  // isChecking は、手動か全ゲームのどちらかの確認の結果を待っているかを返す。バッジに「確認中」を出すのに使う
  isChecking: (gameId: string) => boolean;
  checkAll: () => void;
  // check は確かめ直すだけで、ダイアログを開かない。sync は、最後の確認の結果からダイアログを開き、なければ確認から始める
  check: (gameId: string, title: string) => void;
  sync: (gameId: string, title: string) => void;
  openBackups: (gameId: string) => void;
};

export const [getHome, setHome] = createContext<HomeContext>();
