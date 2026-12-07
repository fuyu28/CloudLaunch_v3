<script lang="ts">
  import { onMount } from "svelte";
  import { GameService, ImportService } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import type {
    FieldCheck,
    ImportCheck,
    ImportResultView,
    ImportRow,
    LegacyView,
    RemoteGameView,
    RemoteGamesView,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import { formPending, registerKey } from "./draft.svelte";
  import { getHome } from "./home";
  import { back, go, guardBack } from "./nav";
  import LegacyChooser from "./LegacyChooser.svelte";

  // onImported は、1 件でも取り込めたときに呼ぶ。結果の段階からどの戻り方で離れても、ホームで確かめさせるため
  let { onImported }: { onImported?: (gameIds: string[]) => void } = $props();
  const app = getHome();

  type CheckField = keyof ImportCheck;
  type PathField = Exclude<keyof ImportRow, "gameId">;

  let stage = $state<"list" | "input" | "result">("list");
  let list = $state<RemoteGamesView | null>(null);
  let loading = $state(false);
  let selected = $state<Record<string, boolean>>({});
  // pending は、読み込み中の呼び出し。画面を離れたら取り消し、もう見ていない一覧をリモートから読み続けない
  let pending: ReturnType<typeof ImportService.RemoteGames> | null = null;
  let selectedCount = $derived(list?.games?.filter((g) => selected[g.id]).length ?? 0);

  // chosen は、入力の段階に出すゲーム。rows は「選び直す」で一覧に戻っても残し、選び直したゲームの入力をやり直させない
  let chosen = $state<RemoteGameView[]>([]);
  let rows = $state<Record<string, ImportRow>>({});
  let checks = $state<Record<string, ImportCheck>>({});
  // 登録の画面と同じく、まだ触っていない空の欄に「入れてください」を出さないよう、触った欄の結果だけを出す
  let touched = $state<Record<string, Partial<Record<CheckField, boolean>>>>({});
  // checkSeqs は、ゲームごとに検査を始めた順の番号。後から始めた検査の後に届いた古い応答で、欄の文を戻さないために使う。
  // 表示に使わないので $state にしない
  const checkSeqs: Record<string, number> = {};
  // waiting は、ゲームごとの、離れたが、まだ最新の検査の応答で touched に移していない欄。古い応答として捨てた検査や
  // 失敗した検査の欄も残し、次に届いた最新の応答でまとめて出す。表示に使わないので $state にしない
  const waiting: Record<string, Set<CheckField>> = {};
  let checkError = $state("");
  let error = $state("");
  let busy = $state(false);

  let results = $state<ImportResultView[]>([]);
  // skipped は旧履歴を取り込まないことにしたゲームで、区画を閉じる。linked は旧ゲームを取り込んだゲームとその旧ゲームで、
  // 結果を出すために区画を残す。linking は、旧ゲームを取り込んでいる途中のゲーム
  let skipped = $state<Record<string, boolean>>({});
  let linked = $state<Record<string, string>>({});
  let linking = $state<Record<string, boolean>>({});
  // choices は、ほかのゲームへ取り込んだ旧ゲームを除いた選択肢。旧ゲームの未紐付けのプレイ履歴は、取り込むと残らないため。
  // 選択肢がなくなったゲームは区画を閉じる
  let choices = $derived.by(() => {
    const taken = new Set(Object.values(linked));
    const out: Record<string, LegacyView> = {};
    for (const r of results) {
      if (!r.legacy || skipped[r.gameId]) continue;
      if (linked[r.gameId]) {
        out[r.gameId] = r.legacy;
        continue;
      }
      const suggested = r.legacy.suggested && !taken.has(r.legacy.suggested.id) ? r.legacy.suggested : null;
      const candidates = r.legacy.candidates.filter((c) => !taken.has(c.id));
      if (suggested || candidates.length > 0) out[r.gameId] = { suggested, candidates };
    }
    return out;
  });
  let undecided = $derived(Object.keys(choices).some((id) => !linked[id]));
  let anyLinking = $derived(Object.values(linking).some(Boolean));
  let titles = $derived(Object.fromEntries(chosen.map((g) => [g.id, g.title])));
  // 旧履歴を選び終えるまで戻らせない。戻ると 9-K1 の提案を見ないまま終わるため
  $effect(() => guardBack(() => busy || undecided));

  async function load() {
    loading = true;
    let v: RemoteGamesView;
    try {
      pending = ImportService.RemoteGames();
      v = await pending;
    } catch (e) {
      v = { setup: "", error: `リモートのゲームを読み込めませんでした: ${e}`, games: [], skipped: "" };
    } finally {
      pending = null;
    }
    loading = false;
    list = v;
    if (v.setup || v.error) return;
    // 読み直した一覧にないゲームは、ほかの PC で削除されたか、取り込めなくなったゲームなので、チェックを外す。読めなかったときは
    // 外さず、読み直せたときにチェックを残す
    const ids = new Set(v.games.map((g) => g.id));
    selected = Object.fromEntries(Object.entries(selected).filter(([id, on]) => on && ids.has(id)));
  }

  // $effect で呼ぶと、load の中で読む selected が変わるたびに読み直すので、開いたときに 1 回だけ呼ぶ
  onMount(() => {
    load();
    return () => pending?.cancel();
  });

  function startInput() {
    chosen = list?.games?.filter((g) => selected[g.id]) ?? [];
    for (const g of chosen) rows[g.id] ??= { gameId: g.id, saveFolderPath: "", exePath: "" };
    error = "";
    checkError = "";
    stage = "input";
  }

  function reselect() {
    stage = "list";
    load();
  }

  // runCheck と pick は、取り込みの間は何もしない。取り込みの応答の欄ごとのエラーを、古い検査の応答で戻さないため
  async function runCheck(gameId: string, field: CheckField) {
    if (busy) return;
    (waiting[gameId] ??= new Set()).add(field);
    const seq = (checkSeqs[gameId] = (checkSeqs[gameId] ?? 0) + 1);
    try {
      const c = await ImportService.CheckRow($state.snapshot(rows[gameId]));
      if (seq !== checkSeqs[gameId]) return;
      // touched は応答と一緒に立てる。呼ぶ前に立てると、前の検査の古い結果が離れた瞬間に出て画面の高さが変わり、
      // 押しているボタンがずれて押下が失われる（#201）
      touched[gameId] ??= {};
      for (const w of waiting[gameId]) touched[gameId][w] = true;
      waiting[gameId].clear();
      checks[gameId] = c;
      checkError = "";
    } catch (e) {
      if (seq === checkSeqs[gameId]) checkError = "入力を確かめられませんでした: " + String(e);
    }
  }

  async function pick(gameId: string, field: PathField, checkField: CheckField, call: (current: string) => Promise<string>) {
    if (busy) return;
    try {
      const path = await call(rows[gameId][field]);
      checkError = "";
      // ダイアログを開いている間に取り込みを押されたら、選んだパスで取り込みの後の欄を書き換えない
      if (!path || busy) return;
      rows[gameId][field] = path;
      runCheck(gameId, checkField);
    } catch (e) {
      checkError = "選べませんでした: " + String(e);
    }
  }

  async function runImport() {
    busy = true;
    error = "";
    checkError = "";
    for (const g of chosen) {
      touched[g.id] = { saveFolder: true, exe: true };
      waiting[g.id]?.clear();
      checkSeqs[g.id] = (checkSeqs[g.id] ?? 0) + 1;
    }
    try {
      const v = await ImportService.Import(chosen.map((g) => $state.snapshot(rows[g.id])));
      chosen.forEach((g, i) => {
        if (v.checks?.[i]) checks[g.id] = v.checks[i];
      });
      // 生成したバインディングは Go の nil のスライスを [] にするので、件数で見分ける
      if (!v.results.length) {
        error = v.error;
        return;
      }
      results = v.results;
      // 初期値を持つ bindable の prop に undefined をバインドすると、Svelte が描画の途中で例外を出す
      linking = Object.fromEntries(v.results.filter((r) => r.legacy).map((r) => [r.gameId, false]));
      const ids = v.results.filter((r) => r.imported).map((r) => r.gameId);
      if (ids.length > 0) onImported?.(ids);
      stage = "result";
    } catch (e) {
      error = String(e);
    } finally {
      busy = false;
    }
  }

  function skipRest() {
    for (const id of Object.keys(choices)) if (!linked[id]) skipped[id] = true;
  }
</script>

{#snippet fieldNote(gameId: string, field: CheckField)}
  {@const c: FieldCheck | undefined = touched[gameId]?.[field] ? checks[gameId]?.[field] : undefined}
  <!-- 文がなくても 1 行分の場所を取る。検査の応答で文が出入りして、押している間にボタンがずれないため（#201） -->
  <span class="note error">{c?.error ?? ""}</span>
{/snippet}

<main>
  <div class="top">
    <h1>リモートのゲームを取り込む</h1>
    <button disabled={busy || undecided} onclick={back}>← 戻る</button>
  </div>
  {#if stage === "list"}
    <!-- 登録はホームのモーダルなので、ホームへ戻ってから開く。取り込みもモーダルにする PR 4 で、モーダルどうしの切り替えにする -->
    <p class="switch">
      <!-- 登録の応答を待つ間は、ホームで開けないので押させない -->
      <button
        aria-disabled={!!formPending[registerKey]}
        onclick={() => {
          if (formPending[registerKey]) return;
          app.openRegisterOnHome();
          back();
        }}>新しく登録する</button
      >
    </p>
  {/if}

  {#if stage === "list"}
    <section>
      <div class="head">
        <p class="hint">ほかの PC で登録したゲームのうち、この PC にまだ登録していないものを出します。</p>
        <button disabled={loading} onclick={load}>{loading ? "読み込み中…" : "再読み込み"}</button>
      </div>
      {#if list === null}
        <p>読み込み中…</p>
      {:else if list.setup}
        <div class="notice" role="alert">
          <span>{list.setup}</span>
          <button onclick={() => go("/settings")}>設定を開く</button>
        </div>
      {:else if list.error}
        <p class="error">{list.error}</p>
      {:else}
        {#if list.skipped}<p class="hint">{list.skipped}</p>{/if}
        {#if !list.games?.length}
          <p>取り込めるゲームはありません</p>
        {:else}
          <ul class="games">
            {#each list.games as g (g.id)}
              <li>
                <label class="choice">
                  <input type="checkbox" bind:checked={selected[g.id]} />
                  <span>
                    <span class="title">{g.title}</span>
                    {#if g.brand}<span class="hint">{g.brand}</span>{/if}
                    <span class="hint">最終更新: {g.updatedAt}</span>
                  </span>
                </label>
              </li>
            {/each}
          </ul>
          <div class="actions">
            <button class="primary" disabled={loading || selectedCount === 0} onclick={startInput}>
              選んだ {selectedCount} 件を取り込む
            </button>
          </div>
        {/if}
      {/if}
    </section>
  {:else if stage === "input"}
    <section>
      <p class="hint">
        実行ファイルは、ランチャーではなく、ゲーム本体の exe を選んでください。ランチャーを選ぶと、実行中かどうかを見分けられず、遊んでいる間のセーブを同期してしまうことがあります
      </p>
      <fieldset disabled={busy}>
        {#each chosen as g (g.id)}
          <div class="row">
            <div class="name">
              <span class="title">{g.title}</span>
              {#if g.brand}<span class="hint">{g.brand}</span>{/if}
            </div>
            <label>
              セーブフォルダ
              <span class="path">
                <input bind:value={rows[g.id].saveFolderPath} onblur={() => runCheck(g.id, "saveFolder")} />
                <button onclick={() => pick(g.id, "saveFolderPath", "saveFolder", GameService.PickSaveFolder)}>参照…</button>
              </span>
              {@render fieldNote(g.id, "saveFolder")}
            </label>
            <label>
              実行ファイル
              <span class="path">
                <input bind:value={rows[g.id].exePath} onblur={() => runCheck(g.id, "exe")} />
                <button onclick={() => pick(g.id, "exePath", "exe", GameService.PickExe)}>参照…</button>
              </span>
              {@render fieldNote(g.id, "exe")}
            </label>
          </div>
        {/each}
      </fieldset>
      <div class="actions">
        <button disabled={busy} onclick={reselect}>選び直す</button>
        <button class="primary" disabled={busy} onclick={runImport}>{busy ? "取り込み中…" : "取り込む"}</button>
      </div>
      {#if checkError}<p class="error">{checkError}</p>{/if}
      {#if error}<p class="error">{error}</p>{/if}
    </section>
  {:else}
    <section>
      <ul class="games">
        {#each results as r (r.gameId)}
          <li class="name">
            <span class="title">{titles[r.gameId]}</span>
            {#if r.imported}<span class="status">{r.status}</span>{:else}<span class="error">{r.error}</span>{/if}
            {#if r.warning}<span class="error">{r.warning}</span>{/if}
          </li>
        {/each}
      </ul>
    </section>
    {#each Object.entries(choices) as [gameId, legacy] (gameId)}
      <section>
        <h2>「{titles[gameId]}」の旧版のプレイ履歴の取り込み</h2>
        <LegacyChooser
          {gameId}
          {legacy}
          bind:busy={linking[gameId]}
          onSkip={() => (skipped[gameId] = true)}
          onLinked={(legacyGameId) => (linked[gameId] = legacyGameId)}
        />
      </section>
    {/each}
    <div class="actions">
      <!-- 取り込んでいる途中の区画を閉じると、その結果を出せない -->
      {#if undecided}<button disabled={anyLinking} onclick={skipRest}>残りは取り込まない</button>{/if}
      <button class="primary" disabled={undecided} onclick={back}>ホームへ</button>
    </div>
  {/if}
</main>

<style>
  main {
    padding: 16px 24px 80px;
    max-width: 720px;
    display: grid;
    gap: 12px;
  }
  .top {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .switch {
    margin: 0;
  }
  section {
    display: grid;
    gap: 12px;
    padding: 12px 16px;
    background: #fff;
    border: 1px solid #e0e0e3;
    border-radius: 8px;
  }
  h2 {
    margin: 0;
    font-size: 1.05em;
  }
  .head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .head p {
    margin: 0;
  }
  .notice {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    padding: 8px 12px;
    background: #fff4d6;
    border: 1px solid #e8c766;
    border-radius: 4px;
  }
  .games {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    gap: 8px;
  }
  .choice {
    display: flex;
    align-items: flex-start;
    gap: 8px;
  }
  .choice > span,
  .name {
    display: grid;
    gap: 2px;
  }
  fieldset {
    display: grid;
    gap: 16px;
    margin: 0;
    padding: 0;
    border: none;
  }
  .row {
    display: grid;
    gap: 8px;
    padding-top: 12px;
    border-top: 1px solid #e0e0e3;
  }
  label {
    display: grid;
    gap: 4px;
  }
  input:not([type="checkbox"]) {
    padding: 4px 6px;
  }
  .path {
    display: flex;
    gap: 8px;
  }
  .path input {
    flex: 1;
  }
  .title {
    font-weight: 600;
  }
  .hint,
  .status {
    font-size: 0.875em;
    color: #6e6e73;
  }
  .error {
    color: #b3261e;
  }
  .note {
    min-height: 1lh;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
  .primary {
    font-weight: 600;
  }
</style>
