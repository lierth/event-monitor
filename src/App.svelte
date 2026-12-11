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
  let statusFilter: "all" | "active" | "running" | "matched" | "error" = "all";
  let searchQuery = "";
  let selectedId: string | null = null;

  let showSettings = false;
  let settingsTab: "notify" | "proxy" | "general" = "notify";
  let showImportModal = false;
  let pendingImportFile: File | null = null;
  let showUpdateDialog = false;
  let updateAutoCheck = true;
  let updateInstalling = false;
  let updateInfo: UpdateInfo | null = null;
  let pendingDelete: Event | null = null;
  let deleting = false;
  let trustConfirmed = false;

  let dragging = false;
  let dragDepth = 0;

  let message = "";
  let messageIsError = false;
  let toastTimer: ReturnType<typeof setTimeout> | null = null;
  let busy = false;
  let batchBusy = false;
  let fileInput: HTMLInputElement | null = null;

  $: activeEvents = events.filter((e) => e.status !== "archived");
  $: archivedEvents = events.filter((e) => e.status === "archived");
  $: viewEvents = view === "archived" ? archivedEvents : activeEvents;
  $: selected = selectedId ? events.find((e) => e.id === selectedId) ?? null : null;

  $: visibleEvents = viewEvents.filter((event) => {
    if (view === "active" && statusFilter !== "all") {
      if (statusFilter === "active" && event.status !== "active") return false;
      if (statusFilter === "running" && !event.isRunning) return false;
      if (
        statusFilter === "matched" &&
        event.status !== "matched_stopped" &&
        !(event.status === "active" && event.lastStatus === "matched")
      ) {
        return false;
      }
      if (statusFilter === "error" && event.status !== "error_paused" && event.lastStatus !== "error") {
        return false;
      }
    }
    const q = searchQuery.trim().toLowerCase();
    if (!q) return true;
    return (
      event.name.toLowerCase().includes(q) ||
      event.fileName.toLowerCase().includes(q) ||
      (event.description || "").toLowerCase().includes(q) ||
      (event.lastSummary || "").toLowerCase().includes(q) ||
      (event.lastError || "").toLowerCase().includes(q)
    );
  });

  function applyTheme(theme: string) {
    const root = document.documentElement;
    if (theme === "light" || theme === "dark") {
      root.setAttribute("data-theme", theme);
    } else {
      root.removeAttribute("data-theme");
    }
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) {
      const dark =
        theme === "dark" ||
        (theme !== "light" && window.matchMedia?.("(prefers-color-scheme: dark)").matches);
      meta.setAttribute("content", dark ? "#1a1a1e" : "#f4f4f6");
    }
  }

  onMount(() => {
    refresh();
    loadMeta();
    const timer = setInterval(refresh, 1500);
    const mq = window.matchMedia?.("(prefers-color-scheme: dark)");
    const onSchemeChange = () => {
      if (!settings || settings.theme === "system") {
        applyTheme("system");
      }
    };
    mq?.addEventListener?.("change", onSchemeChange);

    const onKey = (e: KeyboardEvent) => {
      const mod = e.metaKey || e.ctrlKey;
      const tag = (e.target as HTMLElement | null)?.tagName;
      const inInput = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT";

      if (e.key === "Escape") {
        if (pendingDelete && !deleting) pendingDelete = null;
        else if (showUpdateDialog && !updateInstalling) showUpdateDialog = false;
        else if (showImportModal) closeImportModal();
        else if (showSettings) closeSettings();
        else if (selectedId) selectedId = null;
        else if (searchQuery) searchQuery = "";
        else if (statusFilter !== "all") statusFilter = "all";
        return;
      }

      if (mod && e.key === ",") {
        e.preventDefault();
        openSettings("notify");
      } else if (mod && e.key.toLowerCase() === "r" && !inInput) {
        e.preventDefault();
        refresh();
      } else if (mod && e.key.toLowerCase() === "i" && !inInput && !showSettings && !showUpdateDialog) {
        e.preventDefault();
        openImportModal();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      clearInterval(timer);
      if (toastTimer) clearTimeout(toastTimer);
      mq?.removeEventListener?.("change", onSchemeChange);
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
      // Retry on demand when opening Settings.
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

  async function openSettings(tab: "notify" | "proxy" | "general" = "notify") {
    settingsTab = tab;
    if (!settings) {
      try {
        settings = await MonitorService.getSettings();
        applyTheme(settings.theme);
      } catch (err) {
        setToast(`无法加载设置：${String(err)}`, true);
        return;
      }
    }
    showSettings = true;
  }

  function closeSettings() {
    showSettings = false;
    if (settings) {
      applyTheme(settings.theme);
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
    if (text) {
      toastTimer = setTimeout(() => {
        message = "";
      }, isErr ? 8000 : 4000);
    }
  }

  function dismissToast() {
    if (toastTimer) clearTimeout(toastTimer);
    message = "";
  }

  function switchView(next: "active" | "archived") {
    view = next;
    statusFilter = "all";
  }

  function toggleFilter(next: "active" | "running" | "matched" | "error") {
    statusFilter = statusFilter === next ? "all" : next;
  }

  function toBase64(bytes: Uint8Array) {
    let binary = "";
    const chunk = 0x8000;
    for (let i = 0; i < bytes.length; i += chunk) {
      binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
    }
    return btoa(binary);
  }

  function openImportModal(file: File | null = null) {
    trustConfirmed = false;
    pendingImportFile = file;
    showImportModal = true;
  }

  function closeImportModal() {
    if (busy) return;
    showImportModal = false;
    pendingImportFile = null;
  }

  async function importSelectedFile(file: File) {
    busy = true;
    try {
      const content = toBase64(new Uint8Array(await file.arrayBuffer()));
      const event = file.name.toLowerCase().endsWith(".zip")
        ? await MonitorService.importPackage(file.name, content)
        : await MonitorService.importScript(file.name, content);
      showImportModal = false;
      pendingImportFile = null;
      view = "active";
      statusFilter = "all";
      await refresh();
      selectedId = event.id;
      setToast(`已导入「${event.name}」`);
    } catch (error) {
      setToast(String(error), true);
    } finally {
      busy = false;
    }
  }

  async function onFileInputChange(e: { currentTarget: HTMLInputElement }) {
    const file = e.currentTarget.files?.[0];
    e.currentTarget.value = "";
    if (!file) return;
    await importSelectedFile(file);
  }

  async function importDirectory() {
    busy = true;
    try {
      const event = await MonitorService.pickAndImportDirectory();
      showImportModal = false;
      pendingImportFile = null;
      view = "active";
      statusFilter = "all";
      await refresh();
      selectedId = event.id;
      setToast(`已导入「${event.name}」`);
    } catch (error) {
      const msg = String(error);
      if (!msg.includes("已取消")) {
        setToast(msg, true);
      }
    } finally {
      busy = false;
    }
  }

  function onDragEnter(e: DragEvent) {
    if (!e.dataTransfer?.types?.includes("Files")) return;
    e.preventDefault();
    dragDepth++;
    dragging = true;
  }

  function onDragOver(e: DragEvent) {
    if (!e.dataTransfer?.types?.includes("Files")) return;
    e.preventDefault();
  }

  function onDragLeave(e: DragEvent) {
    if (!dragging) return;
    e.preventDefault();
    dragDepth = Math.max(0, dragDepth - 1);
    if (dragDepth === 0) dragging = false;
  }

  function onDrop(e: DragEvent) {
    if (!dragging) return;
    e.preventDefault();
    dragDepth = 0;
    dragging = false;
    const file = e.dataTransfer?.files?.[0];
    if (file) {
      openImportModal(file);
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

  async function pauseAll() {
    batchBusy = true;
    try {
      await MonitorService.pauseAllEvents();
      setToast("已暂停全部监控");
      await refresh();
    } catch (error) {
      setToast(String(error), true);
    } finally {
      batchBusy = false;
    }
  }

  async function resumeAll() {
    batchBusy = true;
    try {
      await MonitorService.resumeAllEvents();
      setToast("已恢复全部监控");
      await refresh();
    } catch (error) {
      setToast(String(error), true);
    } finally {
      batchBusy = false;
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
      setToast(`已删除「${target.name}」`);
      await refresh();
    } catch (error) {
      setToast(String(error), true);
    } finally {
      deleting = false;
    }
  }

  function formatInterval(seconds: number) {
    if (!seconds || seconds < 60) return `每 ${seconds || 1} 秒`;
    if (seconds % 86400 === 0) return `每 ${seconds / 86400} 天`;
    if (seconds % 3600 === 0) return `每 ${seconds / 3600} 小时`;
    if (seconds % 60 === 0) return `每 ${seconds / 60} 分钟`;
    const mins = Math.floor(seconds / 60);
    const rem = seconds % 60;
    return `每 ${mins} 分 ${rem} 秒`;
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
    if (diffSec < 60) return `${diffSec} 秒后`;
    if (diffSec < 3600) return `${Math.round(diffSec / 60)} 分钟后`;
    return `下次 ${formatTime(event.nextRunAt)}`;
  }

  type StatusIcon = "dot" | "check" | "x" | "pause" | "archive";
  function statusInfo(event: Event): { icon: StatusIcon; cls: string; label: string } {
    if (event.isRunning) return { icon: "dot", cls: "running", label: "运行中" };
    switch (event.status) {
      case "active":
        return event.lastStatus === "error"
          ? { icon: "x", cls: "error", label: "最近出错" }
          : { icon: "dot", cls: "active", label: "监控中" };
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
<svelte:window
  on:dragenter={onDragEnter}
  on:dragover={onDragOver}
  on:dragleave={onDragLeave}
  on:drop={onDrop}
/>

<div class="header-band">
  <header class="topbar">
    <div class="brand">
      <span class="brand-mark" aria-hidden="true">
        <Icons name="logo" size={18} />
      </span>
      Event Monitor
    </div>

    <nav class="nav" aria-label="主导航">
      <button class:active={view === "active"} on:click={() => switchView("active")}>
        监控中
        {#if activeEvents.length > 0}<span class="nav-count num">{activeEvents.length}</span>{/if}
      </button>
      <button class:active={view === "archived"} on:click={() => switchView("archived")}>
        已归档
        {#if archivedEvents.length > 0}<span class="nav-count num">{archivedEvents.length}</span>{/if}
      </button>
    </nav>

    <div class="actions">
      {#if updateInfo?.hasUpdate}
        <button
          class="pill-badge accent update-pill"
          title="查看更新并一键安装"
          on:click={() => openUpdateDialog(false)}
        >
          <span class="new-dot" aria-hidden="true"></span>
          v{updateInfo.latestVersion}
        </button>
      {/if}
      <button class="icon-button" title="刷新 (⌘R)" aria-label="刷新" on:click={refresh}>
        <Icons name="refresh" size={15} />
      </button>
      <button
        class="icon-button"
        class:active={showSettings}
        title="设置 (⌘,)"
        aria-label="设置"
        on:click={() => openSettings("notify")}
      >
        <Icons name="settings" size={15} />
      </button>
      <button class="primary" title="导入事件 (⌘I)" on:click={() => openImportModal()}>
        <Icons name="plus" size={14} />
        导入
      </button>
    </div>
  </header>
</div>

<main class="shell">
  {#if view === "active"}
    <section class="kpi-grid" aria-label="监控状态统计">
      <button
        class="kpi-tile"
        class:active={statusFilter === "active"}
        on:click={() => toggleFilter("active")}
      >
        <span class="kpi-label">
          监控中
          <span class="kpi-dot" class:ok={summary.activeCount > 0}></span>
        </span>
        <span class="kpi-value num">{summary.activeCount}</span>
      </button>
      <button
        class="kpi-tile"
        class:active={statusFilter === "running"}
        on:click={() => toggleFilter("running")}
      >
        <span class="kpi-label">
          运行中
          <span class="kpi-dot" class:accent={summary.runningCount > 0}></span>
        </span>
        <span class="kpi-value num">{summary.runningCount}</span>
      </button>
      <button
        class="kpi-tile"
        class:active={statusFilter === "matched"}
        on:click={() => toggleFilter("matched")}
      >
        <span class="kpi-label">
          已匹配
          <span class="kpi-dot" class:accent={summary.matchedCount > 0}></span>
        </span>
        <span class="kpi-value num">{summary.matchedCount}</span>
      </button>
      <button
        class="kpi-tile"
        class:active={statusFilter === "error"}
        class:has-err={summary.errorCount > 0}
        on:click={() => toggleFilter("error")}
      >
        <span class="kpi-label">
          异常
          {#if summary.errorCount > 0}
            <span class="err-text" aria-hidden="true"><Icons name="x" size={12} /></span>
          {:else}
            <span class="kpi-dot"></span>
          {/if}
        </span>
        <span class="kpi-value num">{summary.errorCount}</span>
      </button>
    </section>
  {/if}

  {#if viewEvents.length > 0}
    <section class="control-bar">
      <div class="search-box">
        <span class="search-icon" aria-hidden="true">
          <Icons name="search" size={13} />
        </span>
        <input
          type="text"
          bind:value={searchQuery}
          placeholder="搜索事件或脚本…"
          aria-label="搜索事件"
        />
        {#if searchQuery}
          <button
            class="search-clear"
            aria-label="清空搜索"
            on:click={() => (searchQuery = "")}
          >
            <Icons name="close" size={12} />
          </button>
        {/if}
      </div>

      <div class="control-right">
        {#if statusFilter !== "all" || searchQuery}
          <button
            class="text-button"
            on:click={() => {
              statusFilter = "all";
              searchQuery = "";
            }}
          >
            显示全部
          </button>
        {/if}
        {#if view === "active"}
          {#if summary.activeCount > 0}
            <button class="text-button" disabled={batchBusy} on:click={pauseAll}>
              <Icons name="pause-bars" size={13} />
              全部暂停
            </button>
          {/if}
          {#if summary.pausedCount > 0 || summary.errorCount > 0}
            <button class="text-button" disabled={batchBusy} on:click={resumeAll}>
              <Icons name="play" size={13} />
              全部恢复
            </button>
          {/if}
        {/if}
      </div>
    </section>
  {/if}

  {#if visibleEvents.length === 0}
    <section class="card empty">
      {#if viewEvents.length > 0}
        <p class="empty-title">没有匹配的事件</p>
        <button
          class="secondary"
          on:click={() => {
            statusFilter = "all";
            searchQuery = "";
          }}
        >
          清除筛选
        </button>
      {:else if view === "active"}
        <p class="empty-title">还没有监控事件</p>
        <p class="empty-hint">拖入脚本或 .zip 事件包，按计划检查并在匹配时通知。</p>
        <button class="secondary" on:click={() => openImportModal()}>
          <Icons name="plus" size={14} />
          导入事件
        </button>
      {:else}
        <p class="empty-title">没有归档事件</p>
      {/if}
    </section>
  {:else}
    <section class="card">
      {#each visibleEvents as event (event.id)}
        {@const st = statusInfo(event)}
        {@const nextText = formatNextRun(event)}
        <article
          class="event-row"
          class:archived-row={view === "archived"}
          class:selected={selectedId === event.id}
        >
          <div class="status-mark {st.cls}" title={st.label} aria-label={st.label}>
            {#if event.isRunning}
              <svg class="spinner-svg" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                <circle
                  class="spinner-ring"
                  cx="8"
                  cy="8"
                  r="5.5"
                  stroke="currentColor"
                  stroke-width="1.5"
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
              <span>{event.schedule.kind === "once" ? "一次性" : formatInterval(event.schedule.everySeconds)}</span>
              <span>{st.label}</span>
              {#if nextText}<span>{nextText}</span>{/if}
              <span>{event.runCount} 次</span>
              {#if event.notifyChannels && event.notifyChannels.length > 0}
                <span>{event.notifyChannels.map((c) => (c === "telegram" ? "Telegram" : "Bark")).join(" / ")}</span>
              {/if}
            </div>
          </button>

          <div class="result">
            {#if event.lastStatus === "error" && event.lastError}
              <strong class="err-text selectable" title={event.lastError}>✕ {event.lastError}</strong>
            {:else}
              <strong class="selectable" title={event.lastSummary || ""}>
                {event.lastSummary || "等待首次运行"}
              </strong>
            {/if}
            <small class="num">{formatTime(event.lastRunAt)}</small>
          </div>

          {#if view === "active"}
            <button
              class="text-button"
              disabled={event.isRunning}
              title="立即运行"
              on:click={() => run(event)}
            >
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

{#if message}
  <div class="toast-float" class:error={messageIsError} role="status" aria-live="polite">
    <span class="toast-icon" aria-hidden="true">
      <Icons name={messageIsError ? "x" : "check"} size={14} />
    </span>
    <span class="toast-text selectable">{message}</span>
    <button class="toast-close" aria-label="关闭提示" on:click={dismissToast}>
      <Icons name="close" size={12} />
    </button>
  </div>
{/if}

{#if dragging}
  <div class="drop-overlay" aria-hidden="true">
    <div class="drop-card">
      <Icons name="upload" size={24} />
      <strong>松开以导入事件</strong>
      <span>支持 .zip 事件包或单个脚本文件</span>
    </div>
  </div>
{/if}

<input
  bind:this={fileInput}
  hidden
  type="file"
  accept=".zip,.sh,.py,.js,.ts,.command,.txt,*/*"
  on:change={onFileInputChange}
/>

{#if showImportModal}
  <div
    class="backdrop modal-center"
    role="presentation"
    on:click={(e) => e.currentTarget === e.target && closeImportModal()}
  >
    <div class="dialog compact" role="dialog" aria-modal="true" aria-label="导入事件">
      <div class="pane-header">
        <div class="pane-header-title">
          <h2>导入监控事件</h2>
        </div>
        <button class="icon-button" aria-label="关闭" disabled={busy} on:click={closeImportModal}>
          <Icons name="close" size={15} />
        </button>
      </div>
      <div class="pane-body">
        <div class="notice warning">
          <span class="notice-icon"><Icons name="alert" size={14} /></span>
          <div class="notice-body">
            脚本将在本机直接执行并可访问本地文件与网络，请仅导入信任的脚本或事件包。
          </div>
        </div>

        {#if pendingImportFile}
          <div class="drop-file-chip">
            <div class="drop-file-info">
              <Icons name="file-text" size={14} />
              <span class="mono">{pendingImportFile.name}</span>
            </div>
            <button
              class="text-button"
              disabled={busy}
              on:click={() => (pendingImportFile = null)}
            >
              更换
            </button>
          </div>
        {/if}

        <label class="check-row" style="margin-bottom: 16px;">
          <input type="checkbox" bind:checked={trustConfirmed} />
          我信任此本地脚本，了解它将在本机运行
        </label>

        <div class="inline-actions" style="margin-bottom: 0;">
          {#if pendingImportFile}
            <button
              class="primary"
              disabled={!trustConfirmed || busy}
              on:click={() => pendingImportFile && importSelectedFile(pendingImportFile)}
            >
              <Icons name="plus" size={14} />
              {busy ? "导入中…" : "确认导入"}
            </button>
          {:else}
            <button
              class="primary"
              disabled={!trustConfirmed || busy}
              on:click={() => fileInput?.click()}
            >
              <Icons name="plus" size={14} />
              {busy ? "导入中…" : "选择脚本或 .zip"}
            </button>
            <button
              class="secondary"
              disabled={!trustConfirmed || busy}
              on:click={importDirectory}
            >
              <Icons name="folder" size={14} />
              选择目录…
            </button>
          {/if}
        </div>
      </div>
      <div class="pane-footer">
        <span class="hint">文件会复制到应用目录，默认暂停</span>
        <button class="secondary" disabled={busy} on:click={closeImportModal}>取消</button>
      </div>
    </div>
  </div>
{/if}

{#if selected}
  <EventDrawer
    event={selected}
    {settings}
    on:close={() => (selectedId = null)}
    on:updated={(e) => {
      setToast(e.detail);
      refresh();
    }}
    on:requestDelete={(e) => {
      pendingDelete = e.detail;
    }}
    on:openSettings={(e) => {
      openSettings(e.detail || "notify");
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
        <div class="pane-header-title">
          <h2>彻底删除「{pendingDelete.name}」？</h2>
        </div>
        <button
          class="icon-button"
          aria-label="关闭"
          disabled={deleting}
          on:click={() => (pendingDelete = null)}
        >
          <Icons name="close" size={15} />
        </button>
      </div>
      <div class="pane-body">
        <div class="notice error" style="margin-bottom: 0;">
          <span class="notice-icon"><Icons name="x" size={14} /></span>
          <div class="notice-body">
            应用内脚本副本、运行日志与通知历史将被永久清除，无法撤销。原始文件不受影响。
          </div>
        </div>
      </div>
      <div class="pane-footer">
        <span></span>
        <div class="footer-group">
          <button class="secondary" disabled={deleting} on:click={() => (pendingDelete = null)}>
            取消
          </button>
          <button class="danger-button" disabled={deleting} on:click={confirmDelete}>
            {deleting ? "删除中…" : "彻底删除"}
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}

{#if showSettings && settings}
  <SettingsDialog
    {settings}
    initialTab={settingsTab}
    on:close={closeSettings}
    on:previewTheme={(e) => applyTheme(e.detail)}
    on:saved={(e) => {
      settings = e.detail;
      applyTheme(settings.theme);
      setToast("设置已保存");
    }}
    on:checkUpdate={() => {
      closeSettings();
      openUpdateDialog(true);
    }}
  />
{/if}

{#if showUpdateDialog}
  <UpdateDialog
    initialInfo={updateInfo}
    autoCheck={updateAutoCheck}
    bind:installing={updateInstalling}
    on:close={() => (showUpdateDialog = false)}
    on:checked={(e) => (updateInfo = e.detail)}
  />
{/if}
