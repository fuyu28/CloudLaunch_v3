// App が持つ一覧とカードの状態を、ホームと詳細の画面に渡すコンテキスト。状態は画面を移っても消さないよう App に置き、画面は
// ゲッターで今の値を読む
import { createContext } from "svelte";
import type {
  BackupView,
  Badge,
  HomeView,
  LaunchView,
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
  readonly recordErrors: Record<string, string>;
  // launching は、起動の応答を待っているゲーム。launchErrors は、最後の起動の失敗で、次の起動か編集の保存で消す
  readonly launching: Record<string, boolean>;
  readonly launchErrors: Record<string, LaunchView>;
  openRegister: () => void;
  onEdited: (gameId: string) => void;
  // isChecking は、手動か全ゲームのどちらかの確認の結果を待っているかを返す。バッジに「確認中」を出すのに使う
  isChecking: (gameId: string) => boolean;
  checkAll: () => void;
  // check は確かめ直すだけで、ダイアログを開かない。sync は、最後の確認の結果からダイアログを開き、なければ確認から始める
  check: (gameId: string, title: string) => void;
  sync: (gameId: string, title: string) => void;
  openBackups: (gameId: string) => void;
  isPlaying: (gameId: string) => boolean;
  // isLaunching は、Go が起動前・終了後の確認か起動前の転送をしているかを返す
  isLaunching: (gameId: string) => boolean;
  launch: (gameId: string) => void;
};

export const [getHome, setHome] = createContext<HomeContext>();
