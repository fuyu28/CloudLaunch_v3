<script lang="ts">
  import { untrack } from "svelte";
  import { Events } from "@wailsio/runtime";
  import Router, { router, type RouteDetail } from "svelte-spa-router";
  import wrap from "svelte-spa-router/wrap";
  import {
    BackupService,
    HomeService,
    SyncService,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import {
    BadgeKind,
    type BackupView,
    type DialogView,
    type HomeView,
    type TransferDirection,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import { SyncChecked, SyncProgress } from "../bindings/events";
  import { setHome, type CardState, type Transfer } from "./home";
  import { closeTopModal } from "./modal";
  import { backUnlessGuarded, go, leaveToHome } from "./nav";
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
  let dialog = $state<{ gameId: string; title: string; view: DialogView } | null>(null);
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
    "/import": wrap({ component: ImportForm, props: { onImported } }),
    "/game/:id": GameDetail,
    "/settings": wrap({ component: Settings, props: { onSaved: onSettingsSaved } }),
  };

  function onEdited(gameId: string) {
    // 直した実行ファイルのエラーを、確認し直すまで出し続けない
    if (cards[gameId]?.exeNotFound) delete cards[gameId];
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

  // 取り込みの画面は、どの戻り方でも閉じられるので、取り込んだことは取り込んだときに受け取り、ホームを開いたときに確かめる
  function onImported(gameIds: string[]) {
    addedIds.push(...gameIds);
  }

  // registering は、登録のモーダルを開いているか。登録はホームから開き、閉じてもホームのままにする
  // （docs/adr/2026-12-07_01-44_gui-look-and-screens.md「登録した後の行き先」）
  let registering = $state(false);
  // registerPending は、閉じたモーダルで頼んだ登録の応答を待っているか。待つ間は開き直させない。開き直すと、送ったのと同じ
  // 入力が下書きから戻り、同じゲームをもう一度登録できるため
  let registerPending = $state(false);
  // registerError は、登録の応答がモーダルを閉じた後に届き、失敗だったときに、ホームの帯に出す文言
  let registerError = $state("");
  // registerOnHome は、ホームに戻ったら登録のモーダルを開くか。取り込みのページの「新しく登録する」で立てる。表示に使わないので
  // $state にしない
  let registerOnHome = false;

  function openRegister() {
    if (registerPending) return;
    registerError = "";
    registering = true;
  }

  let savePending = $state<Record<string, boolean>>({});
  let saveErrors = $state<Record<string, string>>({});

  function takeRegisterOnHome(): boolean {
    const v = registerOnHome;
    registerOnHome = false;
    return v;
  }

  // onRegistered は、モーダルを閉じた後に届いた登録でも呼ばれる。足したカードを出し、そのゲームだけを確かめる
  function onRegistered(gameId: string) {
    addedIds.push(gameId);
    loadHome().then(checkAdded);
  }

  // 取り込みがページのままの間は、モーダルを閉じて（下書きは残す）取り込みのページへ移る。PR 4 でモーダルどうしの切り替えにする
  function registerToImport() {
    registering = false;
    go("/import");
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
    dialog = null;
    dialogs = {};
    cards = {};
    loadHome().then(checkAll);
  }

  let removedNotice = $state("");

  $effect(() => {
    if (router.location === "/") {
      untrack(showHome);
    } else {
      removedNotice = "";
      registerError = "";
    }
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
    if (dialog?.gameId === detailId) dialog = null;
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
    const ids = gameIds.filter((id) => id !== dialog?.gameId);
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
    cards[gameId] = { status: v.status, badge: v.badge, error: v.error, exeNotFound: false, metaError: v.metaError };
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
      cards[gameId] = { status: v.status, badge: v.badge, error: v.error, exeNotFound: false, metaError: v.metaError };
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

  async function approve(direction: TransferDirection) {
    if (!dialog) return;
    const { gameId, title, view } = dialog;
    dialog = null;
    delete dialogs[gameId];
    clearBackupNote(gameId);
    transfers[gameId] = { title, direction, progress: null, cancelError: "" };
    try {
      const v = await SyncService.Transfer(gameId, view.token, direction);
      cards[gameId] = { status: v.status, badge: v.badge, error: v.error, exeNotFound: v.exeNotFound, metaError: "" };
    } catch (e) {
      cards[gameId] = failedCard(e);
    } finally {
      delete transfers[gameId];
    }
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
    get registerError() {
      return registerError;
    },
    get registerPending() {
      return registerPending;
    },
    get savePending() {
      return savePending;
    },
    get saveErrors() {
      return saveErrors;
    },
    onSavePending: (gameId, pending) => {
      if (pending) savePending[gameId] = true;
      else delete savePending[gameId];
    },
    onSaveFailed: (gameId, message) => {
      if (message) saveErrors[gameId] = message;
      else delete saveErrors[gameId];
    },
    openRegister,
    openRegisterOnHome: () => (registerOnHome = true),
    takeRegisterOnHome,
    onEdited,
    isChecking: (gameId) => !!checking[gameId] || !!pending[gameId],
    checkAll,
    check,
    openBackups,
    sync,
  });
</script>

<svelte:window onkeydown={onKeydown} onmouseup={onMouseup} />

<Router {routes} {onRouteLoading} />

{#if Object.keys(transfers).length > 0}
  <!-- 帯は画面の下に固定するので、帯の高さだけ場所を取り、どのページの最後の行も帯の上までスクロールできるようにする -->
  <div style:height={`${transfersHeight}px`}></div>
  <footer class="transfers" bind:offsetHeight={transfersHeight}>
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

{#if registering}
  <Modal title="ゲームを登録" onClose={() => (registering = false)}>
    <GameForm
      onClose={() => (registering = false)}
      {onRegistered}
      onRegisterFailed={(message) => (registerError = message)}
      onPending={(pending) => (registerPending = pending)}
      onImport={registerToImport}
    />
  </Modal>
{/if}

{#if dialog}
  <SyncDialog view={dialog.view} onApprove={approve} onClose={() => (dialog = null)} />
{/if}

<style>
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
    flex: 1;
    min-width: 120px;
    color: var(--color-muted);
  }
</style>
