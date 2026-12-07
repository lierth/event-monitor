<script lang="ts">
  import { onMount } from "svelte";
  import EventDrawer from "./EventDrawer.svelte";
  import Icons from "./Icons.svelte";
  import SettingsDialog from "./SettingsDialog.svelte";
  import UpdateDialog from "./UpdateDialog.svelte";
  import {
    MonitorService,
    type AppSettings,
    type Event,
    type TraySummary,
    type UpdateInfo,
  } from "./mygo";

  let events: Event[] = [];
  let summary: TraySummary = {
    activeCount: 0,
    runningCount: 0,
    matchedCount: 0,
    errorCount: 0,
    pausedCount: 0,
  };
  let settings: AppSettings | null = null;

  let view: "active" | "archived" = "active";
  let selectedId: string | null = null;
  let showSettings = false;
  let showImportModal = false;
  let showUpdateDialog = false;
  let updateAutoCheck = true;
  let updateInfo: UpdateInfo | null = null;
  let pendingDelete: Event | null = null;
  let deleting = false;
  let trustConfirmed = false;

  let message = "";
  let messageIsError = false;
  let toastTimer: ReturnType<typeof setTimeout> | null = null;
  let busy = false;
  let fileInput: HTMLInputElement | null = null;

  $: selected = selectedId ? events.find((e) => e.id === selectedId) ?? null : null;
  $: visibleEvents = events.filter((event) =>
    view === "archived" ? event.status === "archived" : event.status !== "archived",
  );

  function applyTheme(theme: string) {
    const root = document.documentElement;
    if (theme === "light" || theme === "dark") {
      root.setAttribute("data-theme", theme);
    } else {
      root.removeAttribute("data-theme");
    }
  }

  onMount(() => {
    refresh();
    loadMeta();
    const timer = setInterval(refresh, 1500);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        if (pendingDelete && !deleting) pendingDelete = null;
        else if (showUpdateDialog) showUpdateDialog = false;
        else if (showImportModal) showImportModal = false;
        else if (showSettings) showSettings = false;
        else if (selectedId) selectedId = null;
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      clearInterval(timer);
      if (toastTimer) clearTimeout(toastTimer);
      window.removeEventListener("keydown", onKey);
    };
  });

  async function loadMeta() {
    try {
      const cfg = await MonitorService.getSettings();
      settings = cfg;
      applyTheme(cfg.theme);
      if (cfg.autoCheckUpdates) {
        MonitorService.checkForUpdate()
          .then((info) => {
            updateInfo = info;
          })
          .catch(() => {});
      }
    } catch {
      // Ignore transient startup error.
    }
  }

  async function refresh() {
    try {
      const [list, sum, trayCheck] = await Promise.all([
        MonitorService.listEvents(),
        MonitorService.getSummary(),
        MonitorService.consumeUpdateCheckRequest(),
      ]);
      events = list || [];
      summary = sum;
      if (trayCheck) {
        openUpdateDialog(true);
      }
    } catch (err) {
      setToast(String(err), true);
    }
  }

  function openUpdateDialog(forceCheck = false) {
    if (forceCheck) {
      updateInfo = null;
    }
    updateAutoCheck = forceCheck || !updateInfo;
    showUpdateDialog = true;
  }

  function setToast(text: string, isErr = false) {
    if (toastTimer) clearTimeout(toastTimer);
    message = text;
    messageIsError = isErr;
    if (text && !isErr) {
      toastTimer = setTimeout(() => {
        message = "";
      }, 4500);
    }
  }

  function toBase64(bytes: Uint8Array) {
    let binary = "";
    const chunk = 0x8000;
    for (let i = 0; i < bytes.length; i += chunk) {
      binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
    }
    return btoa(binary);
  }

  function openImportModal() {
    trustConfirmed = false;
    showImportModal = true;
  }

  async function importFile(e: { currentTarget: HTMLInputElement }) {
    const file = e.currentTarget.files?.[0];
    e.currentTarget.value = "";
    if (!file) return;
    busy = true;
    setToast("正在导入…");
    try {
      const content = toBase64(new Uint8Array(await file.arrayBuffer()));
      const event = file.name.toLowerCase().endsWith(".zip")
        ? await MonitorService.importPackage(file.name, content)
        : await MonitorService.importScript(file.name, content);
      showImportModal = false;
      await refresh();
      selectedId = event.id;
      setToast(`已导入「${event.name}」，请确认调度与通知配置后启用`);
    } catch (error) {
      setToast(String(error), true);
    } finally {
      busy = false;
    }
  }

  async function importDirectory() {
    busy = true;
    setToast("请选择事件包目录…");
    try {
      const event = await MonitorService.pickAndImportDirectory();
      showImportModal = false;
      await refresh();
      selectedId = event.id;
      setToast(`已导入目录事件「${event.name}」`);
    } catch (error) {
      const msg = String(error);
      if (!msg.includes("已取消")) {
        setToast(msg, true);
      } else {
        setToast("");
      }
    } finally {
      busy = false;
    }
  }

  async function toggle(event: Event) {
    try {
      await MonitorService.setEventActive(event.id, event.status !== "active");
      await refresh();
    } catch (error) {
      setToast(String(error), true);
    }
  }

  async function run(event: Event) {
    try {
      await MonitorService.runEvent(event.id);
      setToast(`已开始运行「${event.name}」`);
      await refresh();
    } catch (error) {
      setToast(String(error), true);
    }
  }

  async function restore(event: Event) {
    try {
      await MonitorService.restoreEvent(event.id);
      setToast(`已恢复「${event.name}」`);
      await refresh();
    } catch (error) {
      setToast(String(error), true);
    }
  }

  async function confirmDelete() {
    if (!pendingDelete || deleting) return;
    const target = pendingDelete;
    deleting = true;
    try {
      await MonitorService.deleteEvent(target.id);
      if (selectedId === target.id) {
        selectedId = null;
      }
      pendingDelete = null;
      setToast(`已彻底删除「${target.name}」`);
      await refresh();
    } catch (error) {
      setToast(String(error), true);
    } finally {
      deleting = false;
    }
  }

  function formatTime(value: string) {
    if (!value || value.startsWith("0001")) return "未运行";
    return new Date(value).toLocaleString([], {
      month: "numeric",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  }

  function formatNextRun(event: Event) {
    if (event.status !== "active" || !event.nextRunAt || event.nextRunAt.startsWith("0001")) {
      return "";
    }
    const diffSec = Math.max(0, Math.round((new Date(event.nextRunAt).getTime() - Date.now()) / 1000));
    if (diffSec < 60) return `约 ${diffSec} 秒后`;
    if (diffSec < 3600) return `约 ${Math.round(diffSec / 60)} 分钟后`;
    return `下次 ${formatTime(event.nextRunAt)}`;
  }

  type StatusIcon = "dot" | "check" | "x" | "pause" | "archive";
  function statusInfo(event: Event): { icon: StatusIcon; cls: string; label: string } {
    if (event.isRunning) return { icon: "dot", cls: "running", label: "运行中" };
    switch (event.status) {
      case "active":
        return { icon: "dot", cls: "active", label: "监控中" };
      case "matched_stopped":
        return { icon: "check", cls: "matched", label: "已匹配并停止" };
      case "completed":
        return { icon: "check", cls: "", label: "已完成" };
      case "error_paused":
        return { icon: "x", cls: "error", label: "错误已暂停" };
      case "archived":
        return { icon: "archive", cls: "", label: "已归档" };
      default:
        return { icon: "pause", cls: "", label: "已暂停" };
    }
  }
</script>

<svelte:head><title>Event Monitor</title></svelte:head>

<div class="header-band">
  <header class="topbar">
    <div class="brand">
      <span class="brand-mark" aria-hidden="true">
        <Icons name="owl" size={18} />
      </span>
      Event Monitor
    </div>

    <nav class="nav" aria-label="主导航">
      <button class:active={view === "active"} on:click={() => (view = "active")}>监控中</button>
      <button class:active={view === "archived"} on:click={() => (view = "archived")}>已归档</button>
    </nav>

    <div class="actions">
      {#if updateInfo?.hasUpdate}
        <button
          class="pill-badge accent update-pill"
          title="发现新版本，点击查看并一键更新"
          on:click={() => openUpdateDialog(false)}
        >
          新版本 v{updateInfo.latestVersion}
        </button>
      {/if}
      <button class="icon-button" title="刷新" aria-label="刷新" on:click={refresh}>
        <Icons name="refresh" size={15} />
      </button>
      <button
        class="icon-button"
        class:active={showSettings}
        title="设置"
        aria-label="设置"
        on:click={() => (showSettings = true)}
      >
        <Icons name="settings" size={15} />
      </button>
      <button class="primary" on:click={openImportModal}>
        <Icons name="plus" size={14} />
        导入事件
      </button>
    </div>
  </header>
</div>

<main class="shell">

  <section class="toolbar">
    <div>
      <h1>{view === "active" ? "当前监控" : "归档事件"}</h1>
      <p class="num">
        {#if view === "active"}
          监控中 {summary.activeCount} · 已匹配 {summary.matchedCount}{#if summary.errorCount > 0} · 异常 {summary.errorCount}{/if}{#if summary.runningCount > 0} · 运行中 {summary.runningCount}{/if}
        {:else}
          已归档的事件不会再被调度执行，可随时恢复。
        {/if}
      </p>
    </div>
    {#if message}
      <span class="toast selectable" class:error={messageIsError}>
        {#if messageIsError}<Icons name="alert" size={13} />{/if}
        {message}
      </span>
    {/if}
  </section>

  {#if visibleEvents.length === 0}
    <section class="card empty">
      <div class="empty-mark" aria-hidden="true">
        <Icons name="owl" size={24} />
      </div>
      <h2>{view === "active" ? "还没有监控事件" : "还没有归档事件"}</h2>
      <p>
        {view === "active"
          ? "导入一个本地脚本或事件包，按计划检查并在达成条件时通过 Telegram / Bark 通知你。"
          : "归档后的事件会保留在这里，随时可以恢复。"}
      </p>
      {#if view === "active"}
        <button class="primary" on:click={openImportModal}>
          <Icons name="plus" size={14} />
          导入第一个事件
        </button>
      {/if}
    </section>
  {:else}
    <section class="card">
      {#each visibleEvents as event (event.id)}
        {@const st = statusInfo(event)}
        {@const nextText = formatNextRun(event)}
        <article class="event-row" class:archived-row={view === "archived"}>
          <div class="status-shape {st.cls}" title={st.label} aria-label={st.label}>
            {#if event.isRunning}
              <svg class="spinner-svg" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                <circle
                  class="spinner-ring"
                  cx="8"
                  cy="8"
                  r="5.5"
                  stroke="currentColor"
                  stroke-width="1.65"
                  stroke-dasharray="22 12"
                  stroke-linecap="round"
                />
              </svg>
            {:else}
              <Icons name={st.icon} size={14} />
            {/if}
          </div>

          <button class="event-copy" on:click={() => (selectedId = event.id)}>
            <div class="event-title-line">
              <span class="event-name">{event.name}</span>
              <span class="event-entry mono">{event.fileName}</span>
            </div>
            <div class="event-meta num">
              <span>{event.schedule.kind === "once" ? "一次性" : `每 ${event.schedule.everySeconds} 秒`}</span>
              <span>{st.label}</span>
              {#if nextText}<span>{nextText}</span>{/if}
              <span>{event.runCount} 次运行</span>
              {#if event.notifyChannels && event.notifyChannels.length > 0}
                <span>通知: {event.notifyChannels.join(" / ")}</span>
              {/if}
            </div>
          </button>

          <div class="result">
            {#if event.lastStatus === "error" && event.lastError}
              <strong class="err-text selectable" title={event.lastError}>✕ {event.lastError}</strong>
            {:else}
              <strong class="selectable" title={event.lastSummary || ""}>
                {event.lastSummary || "等待第一次运行"}
              </strong>
            {/if}
            <small class="num">{formatTime(event.lastRunAt)}</small>
          </div>

          {#if view === "active"}
            <button class="text-button" disabled={event.isRunning} on:click={() => run(event)}>
              <Icons name="play" size={12} />
              {event.isRunning ? "运行中" : "运行"}
            </button>
            <button
              class="toggle"
              class:on={event.status === "active"}
              aria-label={event.status === "active" ? "暂停监控" : "启用监控"}
              aria-pressed={event.status === "active"}
              on:click={() => toggle(event)}
            >
              <span></span>
            </button>
          {:else}
            <div class="row-actions">
              <button class="text-button" on:click={() => (selectedId = event.id)}>查看</button>
              <button class="secondary" on:click={() => restore(event)}>恢复</button>
              <button class="text-button danger" on:click={() => (pendingDelete = event)}>删除</button>
            </div>
          {/if}
        </article>
      {/each}
    </section>
  {/if}
</main>

<input
  bind:this={fileInput}
  hidden
  type="file"
  accept=".zip,.sh,.py,.js,.ts,.command,.txt,*/*"
  on:change={importFile}
/>

{#if showImportModal}
  <div
    class="backdrop modal-center"
    role="presentation"
    on:click={(e) => e.currentTarget === e.target && (showImportModal = false)}
  >
    <div class="dialog compact" role="dialog" aria-modal="true" aria-label="导入事件">
      <div class="pane-header">
        <div>
          <div class="section-label">安全确认</div>
          <h2>导入监控事件</h2>
        </div>
        <button class="icon-button" aria-label="关闭" on:click={() => (showImportModal = false)}>
          <Icons name="close" size={15} />
        </button>
      </div>
      <div class="pane-body">
        <div class="notice warning">
          <span class="notice-icon"><Icons name="alert" size={15} /></span>
          <div class="notice-body">
            事件脚本会在本机直接执行代码，并拥有访问本地文件与网络的权限。请仅导入你自己编写或完全信任的脚本与事件包。
          </div>
        </div>
        <p class="hint" style="margin-bottom: 14px;">
          支持导入完整事件包（.zip 或本地目录，含 manifest.json）或单个脚本文件。文件会复制到应用目录，之后移动或删除原文件不会影响监控运行。
        </p>
        <label class="check-row" style="margin-bottom: 18px;">
          <input type="checkbox" bind:checked={trustConfirmed} />
          我确认信任将要导入的本地脚本，并了解它会在本机运行
        </label>
        <div class="inline-actions" style="margin-bottom: 0;">
          <button
            class="primary"
            disabled={!trustConfirmed || busy}
            on:click={() => fileInput?.click()}
          >
            <Icons name="plus" size={14} />
            选择脚本或 .zip 事件包
          </button>
          <button
            class="secondary"
            disabled={!trustConfirmed || busy}
            on:click={importDirectory}
          >
            <Icons name="folder" size={14} />
            选择事件包目录…
          </button>
        </div>
      </div>
      <div class="pane-footer">
        <span class="hint">导入后默认处于暂停状态</span>
        <button class="secondary" on:click={() => (showImportModal = false)}>取消</button>
      </div>
    </div>
  </div>
{/if}

{#if selected}
  <EventDrawer
    event={selected}
    on:close={() => (selectedId = null)}
    on:updated={(e) => {
      setToast(e.detail);
      refresh();
    }}
    on:requestDelete={(e) => {
      pendingDelete = e.detail;
    }}
  />
{/if}

{#if pendingDelete}
  <div
    class="backdrop modal-center"
    role="presentation"
    on:click={(e) => !deleting && e.currentTarget === e.target && (pendingDelete = null)}
  >
    <div class="dialog compact" role="dialog" aria-modal="true" aria-label="确认彻底删除">
      <div class="pane-header">
        <div>
          <div class="section-label">危险操作</div>
          <h2>彻底删除已归档事件？</h2>
        </div>
        <button class="icon-button" aria-label="关闭" disabled={deleting} on:click={() => (pendingDelete = null)}>
          <Icons name="close" size={15} />
        </button>
      </div>
      <div class="pane-body">
        <div class="notice error">
          <span class="notice-icon"><Icons name="alert" size={15} /></span>
          <div class="notice-body">
            确认要彻底删除「<strong>{pendingDelete.name}</strong>」吗？该事件的脚本副本、运行记录与通知历史会被永久清除，操作无法撤销。
          </div>
        </div>
        <p class="hint">若后续仍可能使用，建议保留在「已归档」中或先导出事件包备份。</p>
      </div>
      <div class="pane-footer">
        <span class="hint">仅删除应用内副本，不影响原始文件</span>
        <div class="footer-group">
          <button class="secondary" disabled={deleting} on:click={() => (pendingDelete = null)}>取消</button>
          <button class="danger-button" disabled={deleting} on:click={confirmDelete}>
            {deleting ? "删除中…" : "确认彻底删除"}
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}

{#if showSettings && settings}
  <SettingsDialog
    {settings}
    on:close={() => (showSettings = false)}
    on:saved={(e) => {
      settings = e.detail;
      applyTheme(settings.theme);
    }}
    on:checkUpdate={() => {
      showSettings = false;
      openUpdateDialog(true);
    }}
  />
{/if}

{#if showUpdateDialog}
  <UpdateDialog
    initialInfo={updateInfo}
    autoCheck={updateAutoCheck}
    on:close={() => (showUpdateDialog = false)}
    on:checked={(e) => (updateInfo = e.detail)}
  />
{/if}
