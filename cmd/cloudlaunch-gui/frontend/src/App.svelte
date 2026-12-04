<script lang="ts">
  import { untrack } from "svelte";
  import { Events } from "@wailsio/runtime";
  import Router, { router } from "svelte-spa-router";
  import wrap from "svelte-spa-router/wrap";
  import {
    BackupService,
    HomeService,
    SyncService,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import type {
    BackupView,
    DialogView,
    HomeView,
    TransferDirection,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import { SyncChecked, SyncProgress } from "../bindings/events";
  import { setHome, type CardState, type Transfer } from "./home";
  import { backUnlessGuarded } from "./nav";
  import Home from "./Home.svelte";
  import Settings from "./Settings.svelte";
  import GameForm from "./GameForm.svelte";

  let view = $state<HomeView | null>(null);
  let loadError = $state("");
  let cards = $state<Record<string, CardState>>({});
  let checking = $state<Record<string, boolean>>({});
  let transfers = $state<Record<string, Transfer>>({});
  // dialogs は、最後の確認で受け取ったダイアログ。変更なしのときは開かずに持ち、カードの「上書き…」から開く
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
    "/new": GameForm,
    "/game/:id/edit": wrap({ component: GameForm, props: { onEdited } }),
    "/settings": wrap({ component: Settings, props: { onSaved: onSettingsSaved } }),
  };

  function onEdited(gameId: string) {
    // 直した実行ファイルのエラーを、確認し直すまで出し続けない
    if (cards[gameId]?.exeNotFound) delete cards[gameId];
  }

  function loadHome(): Promise<void> {
    return HomeService.Load()
      .then((v) => {
        view = v;
        loadError = "";
      })
      .catch((e) => {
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

  // showHome は、ホームを開くたびに一覧を読み直す（DB を読むだけで通信しない）。設定を保存すると、Go は確認済みの plan を捨て、
  // 走っていた全ゲームの確認を打ち切る。古い「上書き…」から開いても承認は通らず、カードの判定も古いコアのものなので、どちらも
  // 消して確かめ直す。保存していなければ plan はまだ使えるので残す
  function showHome() {
    if (!recheckOnHome) {
      loadHome();
      return;
    }
    recheckOnHome = false;
    settingsGen++;
    dialog = null;
    dialogs = {};
    cards = {};
    loadHome().then(checkAll);
  }

  $effect(() => {
    if (router.location === "/") untrack(showHome);
  });

  // Wails は WebView2 のブラウザのショートカットを切っているので、Alt+← は拾わないと効かない。マウスの戻るボタンは、
  // WebView が自分で戻るかに頼らず、既定の動作を止めて 1 回だけ戻す。確認ダイアログを開いている間は、ダイアログの裏で画面を
  // 移さない
  function onKeydown(e: KeyboardEvent) {
    if (!e.altKey || e.key !== "ArrowLeft") return;
    e.preventDefault();
    // 押し続けたときのキーリピートで、前の画面へ移り終える前に続けて戻らない
    if (!dialog && !e.repeat) backUnlessGuarded();
  }

  function onMouseup(e: MouseEvent) {
    if (e.button !== 3) return;
    e.preventDefault();
    if (!dialog) backUnlessGuarded();
  }

  Events.On(SyncProgress, (ev) => {
    const t = transfers[ev.data.gameId];
    if (t) t.progress = ev.data;
  });

  let refreshing = $state(false);
  let refreshError = $state("");
  // pending は、今の全ゲームの確認で頼み、まだ結果の届いていないゲーム。Go はその plan を置き換えるので、古い plan の
  // 「上書き…」を開かせない
  let pending = $state<Record<string, boolean>>({});
  // checkAllRun は、今の全ゲームの確認の番号。設定を保存して始め直した後に、前の確認の結果を捨てるのに使う。表示に使わない
  // ので $state にしない
  let checkAllRun = 0;

  // checkAll は、起動時と一覧の更新と設定の保存の後に、全ゲームを確かめる（仕様書 7 章）。結果は SyncChecked で 1 ゲームずつ
  // 届く。走っている確認があれば、それを捨てて始め直す。開いている確認ダイアログの plan を裏で置き換えないよう、そのゲームは
  // 頼まない
  async function checkAll() {
    if (!view) return;
    const run = ++checkAllRun;
    refreshing = true;
    refreshError = "";
    const ids = view.games.map((g) => g.id).filter((id) => id !== dialog?.gameId);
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
  }

  Events.On(SyncChecked, (ev) => {
    const { run, gameId, view: v } = ev.data;
    // 手動の確認を始めたゲームは pending から外してあり、その結果のほうが新しい
    if (run !== checkAllRun || !pending[gameId]) return;
    delete pending[gameId];
    cards[gameId] = { status: v.status, error: v.error, exeNotFound: false, metaError: v.metaError };
    // Go は前の plan を捨てたので、古いダイアログを残さない
    delete dialogs[gameId];
    if (v.dialog) dialogs[gameId] = v.dialog;
  });

  async function check(gameId: string, title: string) {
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
      cards[gameId] = { status: v.status, error: v.error, exeNotFound: false, metaError: v.metaError };
      if (v.dialog) {
        dialogs[gameId] = v.dialog;
        // ホームの外にいる間に確認が終わったら開かず、一覧に戻ってから「上書き…」から開けるようにする
        if (v.dialog.open && router.location === "/") dialog = { gameId, title, view: v.dialog };
      }
      // メタ情報の同期で変わったタイトル・ブランド・画像を出す
      loadHome();
    } catch (e) {
      checking[gameId] = false;
      if (gen === settingsGen) cards[gameId] = { status: "", error: String(e), exeNotFound: false, metaError: "" };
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
    transfers[gameId] = { title, progress: null, cancelError: "" };
    try {
      const v = await SyncService.Transfer(gameId, view.token, direction);
      cards[gameId] = { status: v.status, error: v.error, exeNotFound: v.exeNotFound, metaError: "" };
    } catch (e) {
      cards[gameId] = { status: "", error: String(e), exeNotFound: false, metaError: "" };
    } finally {
      delete transfers[gameId];
    }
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
    get dialogs() {
      return dialogs;
    },
    get pending() {
      return pending;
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
    checkAll,
    check,
    openBackups,
    openDialog: (gameId, title) => (dialog = { gameId, title, view: dialogs[gameId] }),
  });
</script>

<svelte:window onkeydown={onKeydown} onmouseup={onMouseup} />

<Router {routes} />

{#if Object.keys(transfers).length > 0}
  <footer class="transfers">
    {#each Object.entries(transfers) as [gameId, t] (gameId)}
      <div class="transfer">
        <span class="title">{t.title}</span>
        <span>{t.progress?.text ?? "準備中…"}</span>
        <button onclick={() => cancel(gameId)}>キャンセル</button>
      </div>
      {#if t.cancelError}<div class="error">{t.cancelError}</div>{/if}
    {/each}
  </footer>
{/if}

{#if dialog}
  <div class="backdrop">
    <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="dialog-title">
      <h2 id="dialog-title">{dialog.title}: {dialog.view.title}</h2>
      {#if dialog.view.warning}<p class="error">{dialog.view.warning}</p>{/if}
      <table>
        <thead>
          <tr><th></th><th>この PC</th><th>リモート</th></tr>
        </thead>
        <tbody>
          {#each dialog.view.compare as row (row.label)}
            <tr><th>{row.label}</th><td>{row.local}</td><td>{row.remote}</td></tr>
          {/each}
        </tbody>
      </table>
      <ul class="choices">
        {#each dialog.view.actions as action (action.direction)}
          <li>
            <button class:primary={action.primary} disabled={action.disabled} onclick={() => approve(action.direction)}>
              {action.label}
            </button>
            <span class="note">{action.note}</span>
          </li>
        {/each}
      </ul>
      <div class="actions">
        <button onclick={() => (dialog = null)}>やめる</button>
      </div>
    </div>
  </div>
{/if}

<style>
  :global(body) {
    margin: 0;
    font-family: system-ui, "Yu Gothic UI", "Noto Sans CJK JP", sans-serif;
    background: #f6f6f7;
    color: #1d1d1f;
  }
  .error {
    color: #b3261e;
  }
  .title {
    font-weight: 600;
  }
  .transfers {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    padding: 8px 24px;
    background: #fff;
    border-top: 1px solid #e0e0e3;
  }
  .transfer {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .transfer > span:nth-child(2) {
    flex: 1;
  }
  .backdrop {
    position: fixed;
    inset: 0;
    display: grid;
    place-items: center;
    background: rgb(0 0 0 / 0.3);
  }
  .dialog {
    min-width: 360px;
    padding: 16px 20px;
    background: #fff;
    border-radius: 8px;
  }
  .dialog h2 {
    margin-top: 0;
    font-size: 1.1em;
  }
  .dialog th {
    padding-right: 16px;
    text-align: left;
    font-weight: normal;
    color: #6e6e73;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }
  .primary {
    font-weight: 600;
  }
  .dialog td {
    padding-right: 16px;
  }
  .choices {
    list-style: none;
    padding: 0;
    margin: 16px 0 0;
    display: grid;
    gap: 8px;
  }
  .choices li {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .note {
    font-size: 0.875em;
    color: #6e6e73;
  }
</style>
