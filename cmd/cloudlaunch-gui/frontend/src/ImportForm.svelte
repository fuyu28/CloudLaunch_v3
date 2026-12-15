<script lang="ts">
  // リモートのゲームの取り込みの中身（一覧・入力・結果の段階）。入れ物（モーダル）は呼ぶ側が持ち、onClose で外す。閉じると、
  // 一覧と入力の段階の入力を下書きに残す（docs/adr/2026-12-07_01-44_gui-look-and-screens.md「取り込みの下書き」）
  import { onDestroy, onMount, tick, type Snippet } from "svelte";
  import { GameService, ImportService } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import type {
    ImportCheck,
    ImportResultView,
    ImportRow,
    LegacyView,
    RemoteGameView,
    RemoteGamesView,
  } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import { importStatus, loadImportDraft, saveImportDraft } from "./draft.svelte";
  import { go } from "./nav";
  import LegacyChooser from "./LegacyChooser.svelte";
  import PathField from "./PathField.svelte";

  // onImported は、閉じた後に届いた応答でも、1 件でも取り込めたら呼ぶ。switcher は、ほかの中身への入口の列で、引数は
  // 取り込みの応答を待っているか。onLinked は、旧版のプレイ履歴を取り込んだときに呼び、詳細の総プレイ時間を読み直させる
  let {
    onClose,
    onImported,
    onLinked,
    switcher,
  }: {
    onClose: () => void;
    onImported: (gameIds: string[]) => void;
    onLinked: () => void;
    switcher?: Snippet<[boolean]>;
  } = $props();

  type CheckField = keyof ImportCheck;
  type PathKey = Exclude<keyof ImportRow, "gameId">;

  const draft = loadImportDraft();
  let stage = $state<"list" | "input" | "result">(draft?.stage ?? "list");
  let list = $state<RemoteGamesView | null>(null);
  let loading = $state(false);
  let selected = $state<Record<string, boolean>>(draft?.selected ?? {});
  // pending は、読み込み中の呼び出し。閉じたら取り消し、もう見ていない一覧をリモートから読み続けない
  let pending: ReturnType<typeof ImportService.RemoteGames> | null = null;
  let selectedCount = $derived(list?.games?.filter((g) => selected[g.id]).length ?? 0);

  // chosen は、入力の段階に出すゲームで、index は開いているゲーム。rows は「選び直す」で一覧に戻っても残し、選び直したゲームの
  // 入力をやり直させない
  let chosen = $state<RemoteGameView[]>(draft?.chosen ?? []);
  let index = $state(draft?.index ?? 0);
  let current = $derived(chosen[index]);
  let rows = $state<Record<string, ImportRow>>(draft?.rows ?? {});
  let checks = $state<Record<string, ImportCheck>>(draft?.checks ?? {});
  // 登録のフォームと同じく、まだ触っていない空の欄に「入れてください」を出さないよう、触った欄の結果だけを出す
  let touched = $state<Record<string, Partial<Record<CheckField, boolean>>>>(draft?.touched ?? {});
  // checkSeqs は、ゲームごとに検査を始めた順の番号。後から始めた検査の後に届いた古い応答で、欄の文を戻さないために使う。
  // 表示に使わないので $state にしない
  const checkSeqs: Record<string, number> = {};
  // waiting は、ゲームごとの、離れたが、まだ最新の検査の応答で touched に移していない欄。古い応答として捨てた検査や
  // 失敗した検査の欄も残し、次に届いた最新の応答でまとめて出す。表示に使わないので $state にしない
  const waiting: Record<string, Set<CheckField>> = {};
  let checkError = $state("");
  // error は、閉じた後に届いた取り込みの失敗を、開き直したときにも出すよう、下書きに残す
  let error = $state(draft?.error ?? "");
  let busy = $state(false);
  let saveInput = $state<HTMLInputElement>();
  let resultScroll = $state<HTMLElement>();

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
  let anyLinking = $derived(Object.values(linking).some(Boolean));
  let titles = $state<Record<string, string>>({});

  // discarded は、下書きを残さないか。「やめる」と、取り込みが結果を返したときに立てる。closed は、外された後か。どちらも表示に
  // 使わないので $state にしない
  let discarded = false;
  let closed = false;

  // load は、前の読み込みを取り消してから読む。開き直した直後の読み込みの間に「選び直す」を押されたときに、古い一覧の応答で
  // 選択を戻さず、閉じたときにどれも取り消せるようにするため
  async function load() {
    pending?.cancel();
    const call = ImportService.RemoteGames();
    pending = call;
    loading = true;
    let v: RemoteGamesView;
    try {
      v = await call;
    } catch (e) {
      v = { setup: "", error: `リモートのゲームを読み込めませんでした: ${e}`, games: [], skipped: "" };
    }
    if (pending !== call) return;
    pending = null;
    loading = false;
    list = v;
    if (v.setup || v.error) return;
    // 読み直した一覧にないゲームは、ほかの PC で削除されたか、取り込めなくなったゲームなので、選択から外す。読めなかったときは
    // 外さず、読み直せたときに選択を残す
    const ids = new Set(v.games.map((g) => g.id));
    selected = Object.fromEntries(Object.entries(selected).filter(([id, on]) => on && ids.has(id)));
    // 取り込みの応答を待つ間は、入力の段階を変えない。一覧へ戻すと、待つ間に別のゲームを選べてしまい、届いた結果がそれを消すため。
    // 消えたゲームは、取り込みの直前の読み直し（仕様書 8-N12）で取り込めなかったと返る
    if (busy) return;
    const open = current?.id;
    chosen = chosen.filter((g) => ids.has(g.id));
    const i = chosen.findIndex((g) => g.id === open);
    index = i >= 0 ? i : Math.min(index, Math.max(chosen.length - 1, 0));
    if (stage === "input" && chosen.length === 0) stage = "list";
  }

  // $effect で呼ぶと、load の中で読む selected が変わるたびに読み直すので、開いたときに 1 回だけ呼ぶ
  onMount(() => {
    load();
  });

  // 結果の段階では取り込みが終わっていて、残すものがない。一覧の段階で何も選んでいなければ残さない
  onDestroy(() => {
    closed = true;
    pending?.cancel();
    if (discarded) return;
    if (stage === "list" && !Object.values(selected).some(Boolean)) saveImportDraft(null);
    else keepDraft();
  });

  // keepDraft は、結果の段階では呼ばない。結果を返した時点で discarded を立てるため
  function keepDraft() {
    saveImportDraft({
      stage: stage === "list" ? "list" : "input",
      error,
      selected: $state.snapshot(selected),
      chosen: $state.snapshot(chosen),
      index,
      rows: $state.snapshot(rows),
      checks: $state.snapshot(checks),
      touched: $state.snapshot(touched),
    });
  }

  function cancel() {
    discarded = true;
    saveImportDraft(null);
    onClose();
  }

  function openSettings() {
    onClose();
    go("/settings");
  }

  function startInput() {
    chosen = list?.games?.filter((g) => selected[g.id]) ?? [];
    for (const g of chosen) rows[g.id] ??= { gameId: g.id, saveFolderPath: "", exePath: "" };
    index = 0;
    error = "";
    checkError = "";
    stage = "input";
  }

  function reselect() {
    stage = "list";
    load();
  }

  // move は、開いたゲームの最初の欄にフォーカスを当てる。押したボタンが「取り込む」に変わって外れることがあるため。文言の
  // エラーは前のゲームのものなので消す
  async function move(to: number) {
    index = to;
    error = "";
    checkError = "";
    await tick();
    saveInput?.focus();
  }

  function fieldError(gameId: string, field: CheckField): string {
    return touched[gameId]?.[field] ? (checks[gameId]?.[field]?.error ?? "") : "";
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

  async function pick(gameId: string, field: PathKey, checkField: CheckField, call: (current: string) => Promise<string>) {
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

  // runImport は、閉じた後に応答が届いても、旧版の履歴の提案を出さない
  // （docs/adr/2026-12-07_01-44_gui-look-and-screens.md「処理を待っている間に閉じたとき」）
  async function runImport() {
    busy = true;
    importStatus.pending = true;
    error = "";
    checkError = "";
    // 送ったゲームの並びで結果を受け取る。待つ間に開き直したときの一覧の読み直しで chosen が変わっても、ずれないため
    const sent = $state.snapshot(chosen);
    for (const g of sent) {
      touched[g.id] = { saveFolder: true, exe: true };
      waiting[g.id]?.clear();
      checkSeqs[g.id] = (checkSeqs[g.id] ?? 0) + 1;
    }
    try {
      const v = await ImportService.Import(sent.map((g) => $state.snapshot(rows[g.id])));
      sent.forEach((g, i) => {
        if (v.checks?.[i]) checks[g.id] = v.checks[i];
      });
      // 生成したバインディングは Go の nil のスライスを [] にするので、件数で見分ける
      if (!v.results.length) {
        rejected(sent, v.error);
        return;
      }
      discarded = true;
      saveImportDraft(null);
      const ids = v.results.filter((r) => r.imported).map((r) => r.gameId);
      if (ids.length > 0) onImported(ids);
      titles = Object.fromEntries(sent.map((g) => [g.id, g.title]));
      const problems = v.results.filter((r) => !r.imported || r.warning);
      if (closed) {
        if (problems.length > 0) importStatus.failure = problemText(problems);
        return;
      }
      if (problems.length === 0 && !v.results.some((r) => r.legacy)) {
        onClose();
        return;
      }
      results = v.results;
      // 初期値を持つ bindable の prop に undefined をバインドすると、Svelte が描画の途中で例外を出す
      linking = Object.fromEntries(v.results.filter((r) => r.legacy).map((r) => [r.gameId, false]));
      stage = "result";
      // 押した「取り込む」が消えてフォーカスが外れるので、結果の最初の操作に当てる
      await tick();
      resultScroll?.parentElement?.querySelector<HTMLElement>("input, button")?.focus();
    } catch (e) {
      error = String(e);
      if (closed) {
        importStatus.failure = "取り込めませんでした: " + error;
        keepDraft();
      }
    } finally {
      busy = false;
      importStatus.pending = false;
    }
  }

  // rejected は、Go の検査で弾かれて何も取り込まなかったときに、エラーのある最初のゲームを開く。閉じた後なら、開き直したときに
  // そのゲームから出るよう、下書きに入れる
  async function rejected(sent: RemoteGameView[], message: string) {
    error = message;
    const bad = sent.find((g) => checks[g.id] && (checks[g.id].saveFolder.error || checks[g.id].exe.error));
    const i = bad ? chosen.findIndex((g) => g.id === bad.id) : -1;
    if (i >= 0) index = i;
    if (closed) {
      importStatus.failure =
        message || "取り込めませんでした。「ゲームを登録」から取り込みを開き直して、入力を直してください";
      keepDraft();
      return;
    }
    await tick();
    saveInput?.focus();
  }

  function problemText(problems: ImportResultView[]): string {
    return problems.map((r) => `「${titles[r.gameId]}」: ${r.imported ? r.warning : r.error}`).join("、");
  }
</script>

{#if stage === "list"}
  {@render switcher?.(false)}
  <div class="modal-scroll">
    <div class="head">
      <p class="hint">ほかの PC で登録したゲームのうち、この PC にまだ登録していないものを出します。</p>
      <button disabled={loading} onclick={load}>{loading ? "読み込み中…" : "再読み込み"}</button>
    </div>
    {#if list === null}
      <p>読み込み中…</p>
    {:else if list.setup}
      <div class="notice" role="alert">
        <span>{list.setup}</span>
        <button onclick={openSettings}>設定を開く</button>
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
      {/if}
    {/if}
  </div>
  <div class="modal-actions">
    <button onclick={cancel}>やめる</button>
    <button class="primary" disabled={loading || selectedCount === 0} onclick={startInput}>
      選んだ {selectedCount} 件を取り込む
    </button>
  </div>
{:else if stage === "input" && current}
  {@const g = current}
  {@render switcher?.(busy)}
  <div class="modal-scroll">
    <h3><span class="count">{index + 1} / {chosen.length}</span>{g.title}</h3>
    {#if g.brand}<p class="hint">{g.brand}</p>{/if}
    <fieldset disabled={busy}>
      <PathField
        label="セーブフォルダ"
        bind:value={rows[g.id].saveFolderPath}
        bind:input={saveInput}
        error={fieldError(g.id, "saveFolder")}
        onblur={() => runCheck(g.id, "saveFolder")}
        onpick={() => pick(g.id, "saveFolderPath", "saveFolder", GameService.PickSaveFolder)}
      />
      <PathField
        label="実行ファイル"
        bind:value={rows[g.id].exePath}
        error={fieldError(g.id, "exe")}
        onblur={() => runCheck(g.id, "exe")}
        onpick={() => pick(g.id, "exePath", "exe", GameService.PickExe)}
      />
    </fieldset>
    {#if checkError}<p class="error">{checkError}</p>{/if}
    {#if error}<p class="error">{error}</p>{/if}
  </div>
  <div class="modal-actions">
    <button class="reselect" disabled={busy} onclick={reselect}>選び直す</button>
    <button disabled={busy} onclick={cancel}>やめる</button>
    <button disabled={busy || index === 0} onclick={() => move(index - 1)}>前へ</button>
    {#if index < chosen.length - 1}
      <button class="primary" disabled={busy} onclick={() => move(index + 1)}>次へ</button>
    {:else}
      <button class="primary" disabled={busy} onclick={runImport}>{busy ? "取り込み中…" : "取り込む"}</button>
    {/if}
  </div>
{:else if stage === "result"}
  <div class="modal-scroll" bind:this={resultScroll}>
    <ul class="games">
      {#each results as r (r.gameId)}
        <li class="result">
          <span class="title">{titles[r.gameId]}</span>
          {#if r.imported}<span class="hint">{r.status}</span>{:else}<span class="error">{r.error}</span>{/if}
          {#if r.warning}<span class="error">{r.warning}</span>{/if}
        </li>
      {/each}
    </ul>
    {#each Object.entries(choices) as [gameId, legacy] (gameId)}
      <section>
        <h3>「{titles[gameId]}」の旧版のプレイ履歴の取り込み</h3>
        <!-- 閉じ方によらず、選んでいない分は取り込まない（仕様書 9-K1） -->
        <LegacyChooser
          {gameId}
          {legacy}
          section
          bind:busy={linking[gameId]}
          onSkip={() => (skipped[gameId] = true)}
          onLinked={(legacyGameId) => {
            linked[gameId] = legacyGameId;
            onLinked();
          }}
        />
      </section>
    {/each}
  </div>
  <div class="modal-actions">
    <!-- 取り込んでいる途中の区画を閉じると、その結果を出せない -->
    <button disabled={anyLinking} onclick={onClose}>閉じる</button>
  </div>
{/if}

<style>
  .head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: var(--space-2);
  }
  p,
  h3 {
    margin: 0;
  }
  .modal-scroll {
    display: grid;
    align-content: start;
    gap: var(--space-3);
  }
  .notice {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-2) var(--space-3);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-field);
  }
  .games {
    display: grid;
    gap: var(--space-2);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .choice {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
  }
  .choice > span,
  .result {
    display: grid;
    gap: var(--space-1);
  }
  h3 {
    display: flex;
    gap: var(--space-3);
    font-size: var(--text-md);
    overflow-wrap: anywhere;
  }
  .count {
    flex: none;
    font-weight: normal;
    color: var(--color-muted);
  }
  fieldset {
    display: grid;
    gap: var(--space-1);
    min-width: 0;
    margin: 0;
    padding: 0;
    border: none;
  }
  .title {
    font-weight: 600;
  }
  .hint {
    font-size: var(--text-xs);
    color: var(--color-muted);
  }
  section {
    display: grid;
    gap: var(--space-2);
    padding-top: var(--space-3);
    border-top: 1px solid var(--color-border);
  }
  .reselect {
    margin-right: auto;
  }
</style>
