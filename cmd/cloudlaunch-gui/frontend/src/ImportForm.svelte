<script lang="ts">
  import { onMount } from "svelte";
  import { ImportService } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import type { RemoteGamesView } from "../bindings/github.com/fuyu28/CloudLaunch_v3/cmd/cloudlaunch-gui";
  import { back, go, swap } from "./nav";

  let list = $state<RemoteGamesView | null>(null);
  let loading = $state(false);
  let selected = $state<Record<string, boolean>>({});
  // pending は、読み込み中の呼び出し。画面を離れたら取り消し、もう見ていない一覧をリモートから読み続けない
  let pending: ReturnType<typeof ImportService.RemoteGames> | null = null;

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
</script>

<main>
  <div class="top">
    <h1>リモートのゲームを取り込む</h1>
    <button onclick={back}>← 戻る</button>
  </div>
  <!-- push にすると、登録と取り込みの画面が履歴に積まれ、戻ったときに使っていないほうの画面が開く -->
  <p class="switch"><button onclick={() => swap("/new")}>新しく登録する</button></p>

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
      {/if}
    {/if}
  </section>
</main>

<style>
  main {
    padding: 16px 24px 80px;
    max-width: 720px;
  }
  .top {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .switch {
    margin: 0 0 12px;
  }
  section {
    display: grid;
    gap: 12px;
    padding: 12px 16px;
    background: #fff;
    border: 1px solid #e0e0e3;
    border-radius: 8px;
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
  .choice > span {
    display: grid;
    gap: 2px;
  }
  .title {
    font-weight: 600;
  }
  .hint {
    font-size: 0.875em;
    color: #6e6e73;
  }
  .error {
    color: #b3261e;
  }
</style>
