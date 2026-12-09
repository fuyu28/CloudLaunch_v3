<script lang="ts">
  import { tick, untrack } from "svelte";
  import { Events } from "@wailsio/runtime";
  import Router, { router, type RouteDetail } from "svelte-spa-router";
  import wrap from "svelte-spa-router/wrap";
  import {
    BackupService,
    HomeService,
    LaunchService,
    SyncService,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import {
    BadgeKind,
    LaunchPhase,
    TransferDirection,
    type BackupView,
    type CheckView,
    type DialogView,
    type HomeView,
    type LaunchGame,
    type LaunchView,
    type TransferView,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import { LaunchExited, LaunchGames, SyncChecked, SyncProgress } from "../bindings/events";
  import { setHome, type CardState, type Transfer } from "./home";
  import { closeTopModal, modals } from "./modals.svelte";
  import CloudDownload from "@lucide/svelte/icons/cloud-download";
  import Gamepad2 from "@lucide/svelte/icons/gamepad-2";
  import Plus from "@lucide/svelte/icons/plus";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { backUnlessGuarded, gamePath, go, leaveToHome } from "./nav";
  import { formFailures, formPending, importStatus, registerKey } from "./draft.svelte";
  import Modal from "./Modal.svelte";
  import Home from "./Home.svelte";
  import GameDetail from "./GameDetail.svelte";
  import SyncDialog from "./SyncDialog.svelte";
  import Settings from "./Settings.svelte";
  import GameForm from "./GameForm.svelte";
  import ImportForm from "./ImportForm.svelte";

  let view = $state<HomeView | null>(null);
  let loadError = $state("");
  let cards = $state<Record<string, CardState>>({});
  let checking = $state<Record<string, boolean>>({});
  let transfers = $state<Record<string, Transfer>>({});
  let transfersHeight = $state(0);
  // dialogs は、最後の確認で受け取ったダイアログ。開かずに持ち、詳細の「同期…」から開く
  let dialogs = $state<Record<string, DialogView>>({});
  // dialog の launch は、起動前の確認ダイアログであることを表す。initial は、確かめの段階から単独で開くときの向き
  type OpenDialog = { gameId: string; title: string; view: DialogView; launch?: boolean; initial?: TransferDirection };
  let dialog = $state<OpenDialog | null>(null);
  // backupNotes は、バックアップのフォルダを開いたときの案内。確認の結果の行とは別に出し、次の確認か転送で消す
  let backupNotes = $state<Record<string, BackupView>>({});
  let openingBackups = $state<Record<string, boolean>>({});
  // backupSeqs は、案内を消した後に届いた古い応答で、案内を出し直さないための番号。表示に使わないので $state にしない
  const backupSeqs: Record<string, number> = {};

  function clearBackupNote(gameId: string) {
    backupSeqs[gameId] = (backupSeqs[gameId] ?? 0) + 1;
    delete backupNotes[gameId];
  }

  // 転送の帯と進捗と確認ダイアログを、どの画面でも出し続けるよう、状態は App に置き、Router の外に出す
  const routes = {
    "/": Home,
    "/game/:id": GameDetail,
    "/settings": wrap({ component: Settings, props: { onSaved: onSettingsSaved } }),
  };

  function onEdited(gameId: string) {
    // 直した実行ファイルのエラーを、確認し直すまで出し続けない
    if (cards[gameId]?.exeNotFound) delete cards[gameId];
    if (launchErrors[gameId]?.exeNotFound) delete launchErrors[gameId];
    // 持っているダイアログの見出しは古いタイトルなので、次の「同期…」で確かめ直す
    delete dialogs[gameId];
    // 詳細は一覧にゲームがあれば読み直さないので、変えたタイトル・ブランド・画像をここで読む
    loadHome();
  }

  // loadSeq は、一覧を読み始めた順の番号。settledSeq は、結果（一覧かエラー）を出した最後の番号。表示に使わないので $state に
  // しない
  let loadSeq = 0;
  let settledSeq = 0;

  // loadHome は、後から読み始めた一覧の結果が先に届いていれば、古い結果で戻さない
  function loadHome(): Promise<void> {
    const seq = ++loadSeq;
    return HomeService.Load()
      .then((v) => {
        if (seq < settledSeq) return;
        settledSeq = seq;
        view = v;
        loadError = "";
        if (seq >= detailSince) leaveIfDetailGone();
      })
      .catch((e) => {
        if (seq < settledSeq) return;
        settledSeq = seq;
        loadError = String(e);
      });
  }

  // settingsGen は、設定を保存した回数。Go で終わった確認の応答が、保存の後に遅れて届いたときに、消した判定とダイアログを
  // 戻さないために使う。表示に使わないので $state にしない
  let settingsGen = 0;
  // recheckOnHome は、次にホームを開いたときに全ゲームを確かめ直すか。起動時と、設定を保存した後に立てる。表示に使わないので
  // $state にしない
  let recheckOnHome = true;

  // 設定の画面は、マウスの戻るボタンなどで「← 戻る」を通らずに閉じられるので、保存したことは保存したときに受け取る
  function onSettingsSaved() {
    recheckOnHome = true;
    if (router.location === "/") showHome();
  }

  // addedIds は、登録したか取り込んだが、まだ確かめていないゲーム。表示に使わないので $state にしない
  let addedIds: string[] = [];

  // adding は、ゲームを足すモーダル（ホームの「ゲームを登録」から開く）に出している中身。モーダルは 1 つのまま中身を差し替え、
  // 入口の列に今出していない中身を並べる。中身を足すときは、addPanes に足して、下の {#if} に差し込む
  // （docs/adr/2026-12-07_01-44_gui-look-and-screens.md「登録と取り込みの切り替え」）。登録はホームから開き、閉じてもホームの
  // ままにする（「登録した後の行き先」）。pending の間は、その中身を開き直させない（「応答を待つ間に開き直すとき」）。
  // clearFailure は、開き直したときに、閉じた後に届いた失敗の帯を消す
  type AddPane = "register" | "import";
  const addPanes: {
    id: AddPane;
    title: string;
    entry: string;
    icon: typeof Plus;
    pending: () => boolean;
    clearFailure: () => void;
  }[] = [
    {
      id: "register",
      title: "ゲームを登録",
      entry: "新しく登録する",
      icon: Plus,
      pending: () => !!formPending[registerKey],
      clearFailure: () => delete formFailures[registerKey],
    },
    {
      id: "import",
      title: "リモートのゲームを取り込む",
      entry: "リモートにあるゲームを取り込む",
      icon: CloudDownload,
      pending: () => importStatus.pending,
      clearFailure: () => (importStatus.failure = ""),
    },
  ];
  let adding = $state<AddPane | null>(null);
  let addTitle = $derived(addPanes.find((p) => p.id === adding)?.title ?? "");
  let switchRow = $state<HTMLElement>();

  // 「ゲームを登録」で開いたときは、いつも登録の中身から始める
  function openRegister() {
    showPane("register");
  }

  function showPane(id: AddPane): boolean {
    const p = addPanes.find((p) => p.id === id);
    if (!p || p.pending()) return false;
    p.clearFailure();
    adding = id;
    return true;
  }

  // switchPane は、押したボタンが消えてフォーカスが外れるので、入口の列の先頭に当てる
  async function switchPane(id: AddPane) {
    if (!showPane(id)) return;
    await tick();
    switchRow?.querySelector("button")?.focus();
  }

  // onAdded は、登録・取り込みの、モーダルを閉じた後に届いた応答でも呼ばれる。足したカードを出し、そのゲームだけを確かめる
  function onAdded(gameIds: string[]) {
    addedIds.push(...gameIds);
    loadHome().then(checkAdded);
  }

  // showHome は、ホームを開くたびに一覧を読み直す（DB を読むだけで通信しない）。設定を保存すると、Go は確認済みの plan を捨て、
  // 走っていた全ゲームの確認を打ち切る。古いダイアログを「同期…」から開いても承認は通らず、カードの判定も古いコアのものなので、どちらも
  // 消して確かめ直す。保存していなければ plan はまだ使えるので残す
  function showHome() {
    if (!recheckOnHome) {
      loadHome().then(checkAdded);
      return;
    }
    recheckOnHome = false;
    // 全ゲームの確認に、登録・取り込んだゲームも入る
    addedIds = [];
    settingsGen++;
    closeDialog();
    dialogs = {};
    cards = {};
    loadHome().then(checkAll);
  }

  let removedNotice = $state("");

  $effect(() => {
    if (router.location === "/") untrack(showHome);
    else removedNotice = "";
  });

  // routed は、最後に一致したルートが詳細なら、そのゲームの ID。パスの形はルートの定義だけに持たせ、ここで照らし直さない
  let routed = $state({ location: "", gameId: "" });
  // detailId は、開いている詳細のゲーム。詳細でなければ空。一致するルートのないパスへ移ると onRouteLoading が呼ばれないので、
  // location でも確かめる
  let detailId = $derived(routed.location === router.location ? routed.gameId : "");

  function onRouteLoading(d: RouteDetail) {
    routed = { location: d.location, gameId: d.route === "/game/:id" ? (d.params?.id ?? "") : "" };
  }

  // detailSince は、今の詳細を開いた後に読み始めた最初の一覧の番号。一覧に載る前のゲームの詳細を開くと（画面の再読み込みで
  // 詳細の URL から始めたときなど）、開く前に読み始めた一覧にはそのゲームがないので、その一覧では消えたと判断しない。detailTitle は、一覧から消える前のタイトル。どちらも表示に使わない
  // ので $state にしない
  let detailSince = Infinity;
  let detailTitle = "";

  // 詳細を開いたときは、一覧にそのゲームがなければ読み直す。あれば、次に一覧を読み直したときに確かめる
  $effect(() => {
    const id = detailId;
    if (!id) return;
    untrack(() => {
      detailSince = loadSeq + 1;
      const game = view?.games.find((g) => g.id === id);
      detailTitle = game?.title ?? "";
      if (!game) loadHome();
    });
  });

  function leaveIfDetailGone() {
    if (!detailId) return;
    const game = view?.games.find((g) => g.id === detailId);
    if (game) {
      detailTitle = game.title;
      return;
    }
    removedNotice = detailTitle
      ? `開いていた「${detailTitle}」は一覧からなくなりました`
      : "開いていたゲームは一覧からなくなりました";
    if (dialog?.gameId === detailId) closeDialog();
    leaveToHome();
  }

  // Wails は WebView2 のブラウザのショートカットを切っているので、Alt+← は拾わないと効かない。マウスの戻るボタンは、
  // WebView が自分で戻るかに頼らず、既定の動作を止めて 1 回だけ戻す。モーダルを開いている間は、画面を移さずにいちばん上の
  // モーダルを閉じる
  function onKeydown(e: KeyboardEvent) {
    if (!e.altKey || e.key !== "ArrowLeft") return;
    e.preventDefault();
    // 押し続けたときのキーリピートで、前の画面へ移り終える前に続けて戻らない
    if (!e.repeat) closeTopModalOrBack();
  }

  function onMouseup(e: MouseEvent) {
    if (e.button !== 3) return;
    e.preventDefault();
    closeTopModalOrBack();
  }

  function closeTopModalOrBack() {
    if (!closeTopModal()) backUnlessGuarded();
  }

  Events.On(SyncProgress, (ev) => {
    const t = transfers[ev.data.gameId];
    if (t) t.progress = ev.data;
  });

  let refreshing = $state(false);
  let refreshError = $state("");
  // pending は、今の全ゲームの確認で頼み、まだ結果の届いていないゲーム。Go はその plan を置き換えるので、古い plan の
  // ダイアログを「同期…」から開かせない
  let pending = $state<Record<string, boolean>>({});
  // checkAllRun は、今の全ゲームの確認の番号。設定を保存して始め直した後に、前の確認の結果を捨てるのに使う。表示に使わない
  // ので $state にしない
  let checkAllRun = 0;

  // checkAll は、起動時と一覧の更新と設定の保存の後に、全ゲームを確かめる（仕様書 7 章）
  function checkAll() {
    if (view) checkGames(view.games.map((g) => g.id));
  }

  // checkAdded は、ホームを開いていなければ、次にホームを開いたときに回す。全ゲームの確認が走っていれば、その終わりに
  // 回す。新しい確認を始めると、走っている確認の残りの結果を捨てるため
  function checkAdded() {
    if (router.location !== "/" || refreshing || addedIds.length === 0) return;
    const ids = addedIds;
    addedIds = [];
    checkGames(ids);
  }

  // checkGames は、結果を SyncChecked で 1 ゲームずつ受け取る。走っている確認があれば、それを捨てて始め直す。開いている確認
  // ダイアログの plan を裏で置き換えないよう、そのゲームは頼まない
  async function checkGames(gameIds: string[]) {
    const run = ++checkAllRun;
    refreshing = true;
    refreshError = "";
    const ids = gameIds.filter((id) => id !== dialog?.gameId && !launchPhase(id));
    pending = Object.fromEntries(ids.map((id) => [id, true]));
    try {
      await SyncService.CheckAll(ids, run);
    } catch (e) {
      if (run === checkAllRun) refreshError = "更新できませんでした: " + String(e);
    }
    if (run !== checkAllRun) return;
    refreshing = false;
    pending = {};
    // メタ情報の同期で変わったタイトル・ブランド・画像を、全部が終わってから 1 回だけ出す
    await loadHome();
    checkAdded();
  }

  Events.On(SyncChecked, (ev) => {
    const { run, gameId, view: v } = ev.data;
    // 手動の確認を始めたゲームは pending から外してあり、その結果のほうが新しい
    if (run !== checkAllRun || !pending[gameId]) return;
    delete pending[gameId];
    cards[gameId] = checkCard(v);
    // Go は前の plan を捨てたので、古いダイアログを残さない
    delete dialogs[gameId];
    if (v.dialog) dialogs[gameId] = v.dialog;
  });

  // check は、open なら、確認が終わったときに詳細を開いていれば確認ダイアログを開く
  async function check(gameId: string, title: string, open = false) {
    checking[gameId] = true;
    // 全ゲームの確認の側のこのゲームの結果は、この確認より古いので受け取らない
    delete pending[gameId];
    clearBackupNote(gameId);
    // 新しい確認を始めると、Go は前の確認の plan を捨てる
    delete dialogs[gameId];
    const gen = settingsGen;
    try {
      const v = await SyncService.Check(gameId);
      // 置き換えた新しい確認が、まだ走っている
      if (v.superseded) return;
      checking[gameId] = false;
      // 確認の後に設定を保存したので、この判定は古い接続先のもので、plan も捨てられている
      if (gen !== settingsGen) return;
      cards[gameId] = checkCard(v);
      if (v.dialog) {
        dialogs[gameId] = v.dialog;
        // 別の画面へ移っている間に確認が終わったら開かず、詳細に戻ってから「同期…」で開けるようにする
        if (open && detailId === gameId) dialog = { gameId, title, view: v.dialog };
      }
      // メタ情報の同期で変わったタイトル・ブランド・画像を出す
      loadHome();
    } catch (e) {
      checking[gameId] = false;
      if (gen === settingsGen) cards[gameId] = failedCard(e);
      // 登録が消えたゲームの確認は失敗するので、読み直して、詳細を開いていればホームへ戻す
      loadHome();
    }
  }

  async function openBackups(gameId: string) {
    openingBackups[gameId] = true;
    const seq = (backupSeqs[gameId] = (backupSeqs[gameId] ?? 0) + 1);
    let note: BackupView;
    try {
      note = await BackupService.OpenBackups(gameId);
    } catch (e) {
      note = { status: "", error: String(e) };
    } finally {
      openingBackups[gameId] = false;
    }
    if (backupSeqs[gameId] === seq) backupNotes[gameId] = note;
  }

  function cancel(gameId: string) {
    SyncService.Cancel(gameId).catch((e) => {
      const t = transfers[gameId];
      if (t) t.cancelError = "キャンセルできませんでした: " + String(e);
    });
  }

  // approve は、起動前の確認ダイアログなら、転送してから起動するよう Go に頼む。転送が失敗したら Go は起動しない
  async function approve(direction: TransferDirection) {
    if (!dialog) return;
    const { gameId, title, view, launch } = dialog;
    dialog = null;
    delete dialogs[gameId];
    clearBackupNote(gameId);
    transfers[gameId] = { title, direction, progress: null, cancelError: "" };
    try {
      if (launch) {
        showLaunched(gameId, await callLaunch(() => LaunchService.SyncAndLaunch(gameId, view.token, direction)));
      } else {
        cards[gameId] = transferCard(await SyncService.Transfer(gameId, view.token, direction));
      }
    } catch (e) {
      cards[gameId] = failedCard(e);
    } finally {
      delete transfers[gameId];
    }
  }

  // closeDialog は、起動前の確認ダイアログなら、起動の取りやめを Go に伝える
  function closeDialog() {
    if (dialog?.launch) LaunchService.Abort(dialog.gameId).catch(() => {});
    dialog = null;
  }

  function checkCard(v: CheckView): CardState {
    return { status: v.status, badge: v.badge, error: v.error, exeNotFound: false, metaError: v.metaError };
  }

  function transferCard(v: TransferView): CardState {
    return { status: v.status, badge: v.badge, error: v.error, exeNotFound: v.exeNotFound, metaError: "" };
  }

  // failedCard は、Go の呼び出しそのものが失敗し、Go の組み立てた判定を受け取れなかったときに使う。バッジは Go の
  // errorBadge と同じにする。出さないと、失敗したカードが何も起きていないように見えるため
  function failedCard(e: unknown): CardState {
    return {
      status: "",
      badge: { kind: BadgeKind.BadgeError, label: "エラー" },
      error: String(e),
      exeNotFound: false,
      metaError: "",
    };
  }

  // launchGames は、Go が持つ、起動の操作から終了後の確認までの間のゲーム
  let launchGames = $state<LaunchGame[]>([]);
  let playing = $derived(launchGames.filter((g) => g.phase === LaunchPhase.LaunchPlaying));
  let launching = $state<Record<string, boolean>>({});
  let launchErrors = $state<Record<string, LaunchView>>({});
  // launchEvents は、届いた起動の状態のイベントの数。読み込みの応答より後に届いたイベントを、古い応答で戻さないために使う。
  // 表示に使わないので $state にしない
  let launchEvents = 0;

  Events.On(LaunchGames, (ev) => {
    launchEvents++;
    launchGames = ev.data.games;
  });

  // 画面を読み込み直したときも、Go が持つプレイ中のゲームを出す。返事を待つゲームは、読み込み直しで確認ダイアログが消えた
  // ので、起動を取りやめる。残すと、その plan が全ゲームの確認で置き換えられず、判定が更新されない
  {
    const seen = launchEvents;
    LaunchService.Games()
      .then((games) => {
        for (const g of games) {
          if (g.phase === LaunchPhase.LaunchWaiting) LaunchService.Abort(g.gameId).catch(() => {});
        }
        if (launchEvents === seen) launchGames = games.filter((g) => g.phase !== LaunchPhase.LaunchWaiting);
      })
      .catch(() => {});
  }

  function launchPhase(gameId: string): LaunchPhase | undefined {
    return launchGames.find((g) => g.gameId === gameId)?.phase;
  }

  function isPlaying(gameId: string): boolean {
    return launchPhase(gameId) === LaunchPhase.LaunchPlaying;
  }

  // isLaunching は、Go が起動前・終了後の確認か起動前の転送をしているかを返す。確認ダイアログの返事を待つ間は含めない。
  // ダイアログはモーダルで裏の操作を押させず、画面を読み込み直してダイアログが消えたときは、起動を押し直せるようにするため
  function isLaunching(gameId: string): boolean {
    return launchPhase(gameId) === LaunchPhase.LaunchChecking;
  }

  // callLaunch は、Go の呼び出しそのものが失敗したときも、起動の失敗として出す
  async function callLaunch(fn: () => Promise<LaunchView>): Promise<LaunchView> {
    try {
      return await fn();
    } catch (e) {
      return { error: "起動できませんでした: " + String(e), exeNotFound: false, check: null, transfer: null, dialog: null, confirmFirst: false };
    }
  }

  // launch は、判定が Pull か競合なら、Go が返した起動前の確認ダイアログを開く。ほかは、Go が確認の後に起動している
  async function launch(gameId: string) {
    if (launching[gameId] || isLaunching(gameId) || isPlaying(gameId)) return;
    launching[gameId] = true;
    delete launchErrors[gameId];
    // 全ゲームの確認の側のこのゲームの結果は、起動前の確認より古いので受け取らない
    delete pending[gameId];
    const gen = settingsGen;
    const v = await callLaunch(() => LaunchService.Launch(gameId));
    launching[gameId] = false;
    if (v.check && gen === settingsGen) {
      cards[gameId] = checkCard(v.check);
      delete dialogs[gameId];
      // 起動を取りやめた後に、詳細の「同期…」から開けるよう、起動の文言のないダイアログを持つ
      if (v.check.dialog) dialogs[gameId] = v.check.dialog;
      loadHome();
    }
    if (v.dialog) {
      const title = view?.games.find((g) => g.id === gameId)?.title ?? "";
      const initial = v.confirmFirst ? v.dialog.sides.find((s) => s.recommended)?.direction : undefined;
      queued.push({ gameId, title, view: v.dialog, launch: true, initial });
      return;
    }
    showLaunched(gameId, v);
  }

  function launchUnsynced() {
    if (!dialog?.launch) return;
    const { gameId } = dialog;
    dialog = null;
    callLaunch(() => LaunchService.LaunchUnsynced(gameId)).then((v) => showLaunched(gameId, v));
  }

  // showLaunched は、起動できたかだけを受け取り、プレイ中の表示はイベントで変える。ホームのカードから起動して失敗したら、
  // 失敗の文と「実行ファイルを直す」を出す詳細へ移る。カードには文を出す場所がないため
  function showLaunched(gameId: string, v: LaunchView) {
    if (v.transfer) cards[gameId] = transferCard(v.transfer);
    if (!v.error) {
      // プレイでセーブが変わるので、起動前の確認の結果から「同期…」を開かせず、確かめ直させる
      delete dialogs[gameId];
      return;
    }
    launchErrors[gameId] = v;
    if (detailId !== gameId) go(gamePath(gameId));
  }

  // queued は、開くのを待つ確認ダイアログ。ほかのモーダルが開いていれば、閉じてから順に開く。開いているモーダルを閉じて
  // 差し替えると、入力中の内容を失うため
  let queued = $state<OpenDialog[]>([]);

  $effect(() => {
    if (dialog || modals.open > 0 || queued.length === 0) return;
    untrack(() => {
      while (queued.length > 0) {
        const d = queued.shift()!;
        // 終了後の確認は、待つ間に確かめ直されていれば、Go がその plan を捨てたので開かない
        if (d.launch || dialogs[d.gameId]?.token === d.view.token) {
          dialog = d;
          return;
        }
      }
    });
  });

  // recordErrors は、プレイ履歴を記録できなかったゲームの、ホームの上の帯に出す文言。そのゲームの次の終了で記録に失敗
  // しなければ（記録しない短いプレイを含む）消す
  let recordErrors = $state<Record<string, string>>({});

  Events.On(LaunchExited, (ev) => {
    const { gameId, title, view: v, confirm, recordError } = ev.data;
    if (recordError) recordErrors[gameId] = `${title}: ${recordError}`;
    else delete recordErrors[gameId];
    // 打ち切られた確認の判定は、打ち切った側の確認の結果のほうが新しいので出さない
    if (!v.superseded) {
      delete pending[gameId];
      cards[gameId] = checkCard(v);
      delete dialogs[gameId];
      if (v.dialog) {
        dialogs[gameId] = v.dialog;
        if (confirm) queued.push({ gameId, title, view: v.dialog, initial: TransferDirection.TransferUpload });
      }
    }
    // 記録したプレイ時間と、メタ情報の同期で変わったタイトル・ブランド・画像を出す
    loadHome();
  });

  function sync(gameId: string, title: string) {
    const v = dialogs[gameId];
    // 全ゲームの確認の結果を待っている間は、Go がその plan を置き換えるので、手元のダイアログを使わずに確かめ直す
    if (v && !pending[gameId]) dialog = { gameId, title, view: v };
    else check(gameId, title, true);
  }

  setHome({
    get view() {
      return view;
    },
    get loadError() {
      return loadError;
    },
    get cards() {
      return cards;
    },
    get checking() {
      return checking;
    },
    get transfers() {
      return transfers;
    },
    get backupNotes() {
      return backupNotes;
    },
    get openingBackups() {
      return openingBackups;
    },
    get refreshing() {
      return refreshing;
    },
    get refreshError() {
      return refreshError;
    },
    get removedNotice() {
      return removedNotice;
    },
    get recordErrors() {
      return recordErrors;
    },
    get launching() {
      return launching;
    },
    get launchErrors() {
      return launchErrors;
    },
    openRegister,
    onEdited,
    isChecking: (gameId) => !!checking[gameId] || !!pending[gameId] || launchPhase(gameId) === LaunchPhase.LaunchChecking,
    checkAll,
    check,
    openBackups,
    sync,
    isPlaying,
    isLaunching,
    launch,
  });
</script>

<svelte:window onkeydown={onKeydown} onmouseup={onMouseup} />

<Router {routes} {onRouteLoading} />

{#if playing.length > 0 || Object.keys(transfers).length > 0}
  <!-- 帯は画面の下に固定するので、帯の高さだけ場所を取り、どのページの最後の行も帯の上までスクロールできるようにする -->
  <div style:height={`${transfersHeight}px`}></div>
  <footer class="transfers" bind:offsetHeight={transfersHeight}>
    {#each playing as g (g.gameId)}
      <div class="transfer">
        <span class="title">{g.title}</span>
        <span class="progress">
          <Gamepad2 size={16} />プレイ中 {g.elapsed}
          {#if g.warning}<span class="warning"><TriangleAlert size={16} />{g.warning}</span>{/if}
        </span>
      </div>
    {/each}
    {#each Object.entries(transfers) as [gameId, t] (gameId)}
      <div class="transfer">
        <span class="title">{t.title}</span>
        <span class="progress">{t.progress?.text ?? "準備中…"}</span>
        <button onclick={() => cancel(gameId)}>キャンセル</button>
      </div>
      {#if t.cancelError}<div class="error">{t.cancelError}</div>{/if}
    {/each}
  </footer>
{/if}

{#snippet switcher(busy: boolean)}
  <!-- 中身の上の入口の列。今出していない中身への入口を横に並べる。出している中身の応答を待つ間は切り替えさせない -->
  <div class="switch" bind:this={switchRow}>
    {#each addPanes.filter((p) => p.id !== adding) as p (p.id)}
      <button class="ghost" disabled={busy} aria-disabled={p.pending()} onclick={() => switchPane(p.id)}>
        <p.icon size={16} />{p.entry}
      </button>
    {/each}
  </div>
{/snippet}

{#if adding}
  {@const close = () => (adding = null)}
  <Modal title={addTitle} onClose={close}>
    {#if adding === "register"}
      <GameForm onClose={close} onRegistered={(id) => onAdded([id])} onLinked={loadHome} {switcher} />
    {:else}
      <ImportForm onClose={close} onImported={onAdded} onLinked={loadHome} {switcher} />
    {/if}
  </Modal>
{/if}

{#if dialog}
  <SyncDialog
    view={dialog.view}
    initial={dialog.initial}
    onApprove={approve}
    onClose={closeDialog}
    onSkip={dialog.launch ? launchUnsynced : undefined}
  />
{/if}

<style>
  .switch {
    display: flex;
    flex: none;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-bottom: var(--space-2);
  }
  /* 枠のないボタンの文字とアイコンの左端を、欄の左端に揃える。theme.css のボタンの横の余白（--space-3）と同じだけ戻す */
  .switch button:first-child {
    margin-left: calc(-1 * var(--space-3));
  }
  .transfers {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    display: grid;
    gap: var(--space-2);
    max-height: 35dvh;
    overflow: auto;
    padding: var(--space-3) var(--space-6);
    background: var(--color-surface);
    border-top: 1px solid var(--color-border);
    box-shadow: var(--shadow-md);
  }
  .transfer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-3);
  }
  .title {
    max-width: 30%;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .progress {
    display: inline-flex;
    flex: 1;
    align-items: center;
    gap: var(--space-1);
    min-width: 120px;
    color: var(--color-muted);
  }
  /* 同期せずに遊ぶと終了後に競合になりうるので、手を打つ必要のある異常として状態の色を付ける */
  .warning {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    margin-left: var(--space-3);
    color: var(--color-warning);
  }
</style>
