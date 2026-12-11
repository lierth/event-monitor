<script lang="ts">
  import { createEventDispatcher, onMount } from "svelte";
  import Icons from "./Icons.svelte";
  import {
    MonitorService,
    type AppSettings,
    type DeliveryRecord,
    type Event,
    type RunRecord,
    type TestScriptResult,
  } from "./mygo";

  export let event: Event;
  export let settings: AppSettings | null = null;

  const dispatch = createEventDispatcher<{
    close: void;
    updated: string;
    requestDelete: Event;
    openSettings: "notify" | "proxy" | "general";
  }>();

  const INTERVAL_PRESETS = [
    { label: "30秒", seconds: 30 },
    { label: "1分钟", seconds: 60 },
    { label: "5分钟", seconds: 300 },
    { label: "15分钟", seconds: 900 },
    { label: "1小时", seconds: 3600 },
  ];

  let tab: "config" | "runs" | "deliveries" = "config";
  let saving = false;
  let testing = false;
  let resettingState = false;
  let testResult: TestScriptResult | null = null;
  let feedback = "";
  let feedbackIsError = false;

  let runs: RunRecord[] = [];
  let deliveries: DeliveryRecord[] = [];
  let loadingHistory = false;
  let openLogIds: Record<string, boolean> = {};
  let runLogs: Record<string, string> = {};
  let loadingLogId = "";
  let openPayloadIds: Record<string, boolean> = {};

  let loadedId = "";
  let lastHistoryKey = "";
  let name = "";
  let description = "";
  let kind = "interval";
  let everySeconds = 300;
  let startAtLocal = "";
  let onMatch = "stop";
  let onError = "continue";
  let errorThreshold = 3;
  let timeoutSecond = 30;
  let notifyTelegram = false;
  let notifyBark = false;
  let notifyPolicy = "first_match";
  let notifyCooldownSeconds = 0;
  let configJson = "{}";

  $: if (event && event.id !== loadedId) {
    loadedId = event.id;
    syncFormFromEvent(event);
    testResult = null;
    feedback = "";
    openLogIds = {};
    runLogs = {};
    openPayloadIds = {};
    lastHistoryKey = `${event.id}:${event.runCount}:${event.lastRunAt}:${event.isRunning}`;
    loadHistory();
  }

  $: if (event && event.id === loadedId) {
    const key = `${event.id}:${event.runCount}:${event.lastRunAt}:${event.isRunning}`;
    if (key !== lastHistoryKey) {
      lastHistoryKey = key;
      loadHistory(true);
    }
  }

  $: configError = validateJson(configJson);

  $: isDirty = Boolean(
    event &&
      (name !== event.name ||
        description !== (event.description || "") ||
        kind !== (event.schedule.kind || "interval") ||
        Number(everySeconds) !== (event.schedule.everySeconds || 300) ||
        (kind === "once" && startAtLocal !== toLocalDatetimeInput(event.schedule.startAt)) ||
        onMatch !== (event.onMatch || "stop") ||
        onError !== (event.onError || "continue") ||
        Number(errorThreshold) !== (event.errorThreshold || 3) ||
        Number(timeoutSecond) !== (event.timeoutSecond || 30) ||
        notifyTelegram !== (event.notifyChannels || []).includes("telegram") ||
        notifyBark !== (event.notifyChannels || []).includes("bark") ||
        notifyPolicy !== (event.notifyPolicy || "first_match") ||
        Number(notifyCooldownSeconds) !== (event.notifyCooldownSeconds || 0) ||
        configJson.trim() !== (event.configJson || "{}").trim()),
  );

  $: unconfiguredChannels = [
    ...(notifyTelegram && settings && (!settings.telegramBotToken || !settings.telegramChatId)
      ? ["Telegram"]
      : []),
    ...(notifyBark && settings && !settings.barkKey ? ["Bark"] : []),
  ];

  $: hasPersistedState = Boolean(
    (event.lastStateJson && event.lastStateJson !== "{}") ||
      (event.lastDataJson && event.lastDataJson !== "{}") ||
      event.lastFingerprint ||
      event.consecutiveErrors > 0 ||
      event.lastError,
  );

  onMount(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s" && tab === "config") {
        e.preventDefault();
        if (!saving && !configError) save();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  function syncFormFromEvent(e: Event) {
    name = e.name;
    description = e.description || "";
    kind = e.schedule.kind || "interval";
    everySeconds = e.schedule.everySeconds || 300;
    startAtLocal = toLocalDatetimeInput(e.schedule.startAt);
    onMatch = e.onMatch || "stop";
    onError = e.onError || "continue";
    errorThreshold = e.errorThreshold || 3;
    timeoutSecond = e.timeoutSecond || 30;
    const ch = e.notifyChannels || [];
    notifyTelegram = ch.includes("telegram");
    notifyBark = ch.includes("bark");
    notifyPolicy = e.notifyPolicy || "first_match";
    notifyCooldownSeconds = e.notifyCooldownSeconds || 0;
    configJson = e.configJson || "{}";
  }

  function validateJson(raw: string): string {
    const trimmed = raw.trim();
    if (!trimmed) return "";
    try {
      JSON.parse(trimmed);
      return "";
    } catch {
      return "JSON 格式无效";
    }
  }

  function formatConfigJson() {
    const trimmed = configJson.trim() || "{}";
    try {
      configJson = JSON.stringify(JSON.parse(trimmed), null, 2);
    } catch {
      setNote("Config JSON 格式无效，无法格式化", true);
    }
  }

  function toLocalDatetimeInput(rfc3339: string): string {
    if (!rfc3339) return "";
    const d = new Date(rfc3339);
    if (Number.isNaN(d.getTime())) return "";
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }

  function fromLocalDatetimeInput(local: string): string {
    if (!local) return "";
    const d = new Date(local);
    if (Number.isNaN(d.getTime())) return "";
    return d.toISOString();
  }

  function setNote(text: string, isError = false) {
    feedback = text;
    feedbackIsError = isError;
  }

  async function loadHistory(silent = false) {
    if (!event) return;
    if (!silent) loadingHistory = true;
    try {
      const [r, d] = await Promise.all([
        MonitorService.listRuns(event.id),
        MonitorService.listDeliveries(event.id),
      ]);
      runs = r || [];
      deliveries = d || [];
    } catch (err) {
      if (!silent) setNote(String(err), true);
    } finally {
      loadingHistory = false;
    }
  }

  async function save() {
    if (configError) {
      setNote("请先修正 Config JSON 格式错误", true);
      return;
    }
    saving = true;
    setNote("");
    try {
      const channels: string[] = [];
      if (notifyTelegram) channels.push("telegram");
      if (notifyBark) channels.push("bark");
      await MonitorService.updateEventSettings(event.id, {
        name: name.trim() || event.name,
        description: description.trim(),
        kind,
        everySeconds: Number(everySeconds),
        startAt: kind === "once" ? fromLocalDatetimeInput(startAtLocal) : "",
        onMatch,
        onError,
        errorThreshold: Number(errorThreshold) || 3,
        timeoutSecond: Number(timeoutSecond) || 30,
        notifyChannels: channels,
        notifyPolicy,
        notifyCooldownSeconds: Number(notifyCooldownSeconds) || 0,
        configJson: configJson.trim() || "{}",
      });
      dispatch("updated", `已保存「${name.trim() || event.name}」`);
      dispatch("close");
    } catch (err) {
      setNote(String(err), true);
    } finally {
      saving = false;
    }
  }

  async function testScript() {
    if (configError) {
      setNote("请先修正 Config JSON 格式后再测试", true);
      return;
    }
    testing = true;
    testResult = null;
    setNote("");
    try {
      testResult = await MonitorService.testEventScriptWithConfig(
        event.id,
        configJson.trim() || "{}",
      );
    } catch (err) {
      setNote(String(err), true);
    } finally {
      testing = false;
    }
  }

  async function runNow() {
    try {
      await MonitorService.runEvent(event.id);
      setNote("已触发一次运行");
      dispatch("updated", `已开始运行「${event.name}」`);
    } catch (err) {
      setNote(String(err), true);
    }
  }

  async function resetState() {
    resettingState = true;
    setNote("");
    try {
      await MonitorService.resetEventState(event.id);
      setNote("已重置持久状态与错误计数");
      dispatch("updated", `已重置「${event.name}」的状态`);
    } catch (err) {
      setNote(String(err), true);
    } finally {
      resettingState = false;
    }
  }

  async function openFolder() {
    try {
      await MonitorService.openEventFolder(event.id);
    } catch (err) {
      setNote(String(err), true);
    }
  }

  async function exportPkg() {
    try {
      const res = await MonitorService.exportEventPackage(event.id);
      const bin = atob(res.contentBase64);
      const bytes = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
      const blob = new Blob([bytes], { type: "application/zip" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = res.fileName;
      a.click();
      URL.revokeObjectURL(url);
      setNote(`已导出 ${res.fileName}（不含密钥）`);
    } catch (err) {
      setNote(String(err), true);
    }
  }

  async function archiveOrRestore() {
    try {
      if (event.status === "archived") {
        await MonitorService.restoreEvent(event.id);
        dispatch("updated", `已恢复「${event.name}」`);
      } else {
        await MonitorService.archiveEvent(event.id);
        dispatch("updated", `已归档「${event.name}」`);
      }
      dispatch("close");
    } catch (err) {
      setNote(String(err), true);
    }
  }

  async function retryDelivery(id: string) {
    try {
      await MonitorService.retryDelivery(id);
      setNote("已重新触发通知发送");
      setTimeout(() => loadHistory(true), 600);
    } catch (err) {
      setNote(String(err), true);
    }
  }

  async function toggleFullLog(runId: string) {
    if (openLogIds[runId]) {
      openLogIds = { ...openLogIds, [runId]: false };
      return;
    }
    if (runLogs[runId] === undefined) {
      loadingLogId = runId;
      try {
        const text = await MonitorService.readRunLog(runId);
        runLogs = { ...runLogs, [runId]: text || "（日志为空）" };
      } catch (err) {
        setNote(String(err), true);
        loadingLogId = "";
        return;
      } finally {
        loadingLogId = "";
      }
    }
    openLogIds = { ...openLogIds, [runId]: true };
  }

  function formatPayload(raw: string) {
    try {
      return JSON.stringify(JSON.parse(raw), null, 2);
    } catch {
      return raw;
    }
  }

  function formatTime(value: string) {
    if (!value || value.startsWith("0001")) return "—";
    return new Date(value).toLocaleString([], {
      month: "numeric",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
    });
  }

  type BadgeIcon = "check" | "pause" | "x" | "dot";
  function runBadge(status: string): { icon: BadgeIcon; cls: string; label: string } {
    if (status === "matched") return { icon: "check", cls: "accent", label: "已匹配" };
    if (status === "not_matched") return { icon: "pause", cls: "neutral", label: "未匹配" };
    return { icon: "x", cls: "error", label: "错误" };
  }

  function deliveryBadge(status: string): { icon: BadgeIcon; cls: string; label: string } {
    if (status === "sent") return { icon: "check", cls: "success", label: "已发送" };
    if (status === "pending") return { icon: "dot", cls: "warning", label: "重试中" };
    return { icon: "x", cls: "error", label: "失败" };
  }
</script>

<div
  class="backdrop drawer-side"
  role="presentation"
  on:click={(e) => e.currentTarget === e.target && dispatch("close")}
>
  <aside class="drawer" aria-label="事件详情">
    <div class="pane-header">
      <div class="pane-header-title">
        <h2>
          {event.name}
          {#if isDirty}<span class="dirty-dot" title="有未保存修改"></span>{/if}
        </h2>
        <div class="pane-subtitle mono">
          {event.fileName} · {event.runtime}{event.version ? ` · v${event.version}` : ""}
        </div>
      </div>
      <button class="icon-button" title="关闭 (Esc)" aria-label="关闭" on:click={() => dispatch("close")}>
        <Icons name="close" size={15} />
      </button>
    </div>

    <div class="subtabs">
      <div class="subtabs-list" role="tablist">
        <button
          role="tab"
          aria-selected={tab === "config"}
          class:active={tab === "config"}
          on:click={() => (tab = "config")}
        >
          配置
        </button>
        <button
          role="tab"
          aria-selected={tab === "runs"}
          class:active={tab === "runs"}
          on:click={() => {
            tab = "runs";
            loadHistory();
          }}
        >
          运行记录 <span class="num">({runs.length})</span>
        </button>
        <button
          role="tab"
          aria-selected={tab === "deliveries"}
          class:active={tab === "deliveries"}
          on:click={() => {
            tab = "deliveries";
            loadHistory();
          }}
        >
          通知投递 <span class="num">({deliveries.length})</span>
        </button>
      </div>
      {#if tab !== "config"}
        <button
          class="icon-button"
          title="刷新记录"
          aria-label="刷新记录"
          disabled={loadingHistory}
          on:click={() => loadHistory()}
          style="margin-bottom: 4px;"
        >
          <Icons name="refresh" size={14} />
        </button>
      {/if}
    </div>

    <div class="pane-body">
      {#if feedback}
        <div class="notice selectable {feedbackIsError ? 'error' : 'neutral'}">
          <span class="notice-icon"><Icons name={feedbackIsError ? "x" : "check"} size={14} /></span>
          <div class="notice-body">{feedback}</div>
        </div>
      {/if}

      <div class="inline-actions">
        <button class="secondary" disabled={testing || Boolean(configError)} on:click={testScript}>
          <Icons name="flask" size={14} />
          {testing ? "测试中…" : "测试脚本"}
        </button>
        {#if event.status !== "archived"}
          <button class="secondary" disabled={event.isRunning} on:click={runNow}>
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
              运行中…
            {:else}
              <Icons name="play" size={13} />
              立即运行
            {/if}
          </button>
        {/if}
        <button class="secondary" on:click={openFolder}>
          <Icons name="folder" size={14} />
          打开目录
        </button>
        <button class="secondary" on:click={exportPkg}>
          <Icons name="download" size={14} />
          导出
        </button>
      </div>

      {#if testResult}
        <div
          class="notice selectable {testResult.status === 'error'
            ? 'error'
            : testResult.status === 'matched'
              ? 'success'
              : 'neutral'}"
        >
          <span class="notice-icon">
            <Icons
              name={testResult.status === "error"
                ? "x"
                : testResult.status === "matched"
                  ? "check"
                  : "pause"}
              size={14}
            />
          </span>
          <div class="notice-body">
            <strong>
              {testResult.status === "matched"
                ? "已匹配"
                : testResult.status === "not_matched"
                  ? "未匹配"
                  : "执行错误"}
              <span class="num">（退出码 {testResult.exitCode} · {testResult.durationMs}ms）</span>
            </strong>
            {#if testResult.summary}<div>{testResult.summary}</div>{/if}
            {#if testResult.error}<div>{testResult.error}</div>{/if}
            {#if testResult.fingerprint}<div class="mono">fingerprint: {testResult.fingerprint}</div>{/if}
            {#if testResult.stderrExcerpt}
              <div class="code-box selectable">stderr: {testResult.stderrExcerpt}</div>
            {/if}
            {#if testResult.stdoutExcerpt}
              <div class="code-box selectable">stdout: {testResult.stdoutExcerpt}</div>
            {/if}
          </div>
        </div>
      {/if}

      {#if tab === "config"}
        {#if event.lastError}
          <div class="notice error selectable">
            <span class="notice-icon"><Icons name="x" size={14} /></span>
            <div class="notice-body">最近错误：{event.lastError}</div>
          </div>
        {/if}

        <div class="section-block">
          <div class="section-label">基本信息</div>
          <div class="field">
            <label for="ev-name">名称</label>
            <input id="ev-name" type="text" bind:value={name} />
          </div>
          <div class="field">
            <label for="ev-desc">备注</label>
            <input id="ev-desc" type="text" bind:value={description} placeholder="可选" />
          </div>
          {#if event.readme}
            <div class="field">
              <span class="field-label">README</span>
              <div class="code-box selectable">{event.readme}</div>
            </div>
          {/if}
        </div>

        <div class="section-block">
          <div class="section-label">调度与容错</div>
          <div class="field">
            <span class="field-label">调度方式</span>
            <div class="seg full" role="radiogroup" aria-label="调度方式">
              <button
                type="button"
                role="radio"
                aria-checked={kind === "interval"}
                class:active={kind === "interval"}
                on:click={() => (kind = "interval")}
              >
                按间隔循环
              </button>
              <button
                type="button"
                role="radio"
                aria-checked={kind === "once"}
                class:active={kind === "once"}
                on:click={() => (kind = "once")}
              >
                一次性执行
              </button>
            </div>
          </div>

          {#if kind === "interval"}
            <div class="field">
              <label for="schedule-interval">循环间隔（秒）</label>
              <input id="schedule-interval" type="number" min="1" bind:value={everySeconds} />
              <div class="preset-row">
                {#each INTERVAL_PRESETS as preset}
                  <button
                    type="button"
                    class="preset-chip num"
                    class:active={Number(everySeconds) === preset.seconds}
                    on:click={() => (everySeconds = preset.seconds)}
                  >
                    {preset.label}
                  </button>
                {/each}
              </div>
            </div>
          {:else}
            <div class="field">
              <label for="schedule-start">执行时间（留空则立即执行）</label>
              <input id="schedule-start" type="datetime-local" bind:value={startAtLocal} />
            </div>
          {/if}

          {#if kind === "interval" && Number(everySeconds) > 0 && Number(everySeconds) < 10}
            <div class="notice warning">
              <span class="notice-icon"><Icons name="alert" size={14} /></span>
              <div class="notice-body">
                间隔小于 10 秒会高频请求目标服务，请确认允许该频率。
              </div>
            </div>
          {/if}

          <div class="field-row">
            <div class="field">
              <label for="on-match">匹配后</label>
              <select id="on-match" bind:value={onMatch}>
                <option value="stop">停止监控</option>
                <option value="continue">继续监控</option>
              </select>
            </div>
            <div class="field">
              <label for="on-error">出错策略</label>
              <select id="on-error" bind:value={onError}>
                <option value="continue">等待下次</option>
                <option value="retry">退避重试</option>
                <option value="pause">连续失败后暂停</option>
              </select>
            </div>
          </div>

          <div class="field-row">
            <div class="field">
              <label for="timeout-sec">单次超时（秒）</label>
              <input id="timeout-sec" type="number" min="1" bind:value={timeoutSecond} />
            </div>
            {#if onError === "pause"}
              <div class="field">
                <label for="err-threshold">连续失败阈值（次）</label>
                <input id="err-threshold" type="number" min="1" bind:value={errorThreshold} />
              </div>
            {/if}
          </div>
        </div>

        <div class="section-block">
          <div class="section-label">匹配通知</div>
          <div class="field">
            <div class="check-group">
              <label class="check-row"><input type="checkbox" bind:checked={notifyTelegram} /> Telegram</label>
              <label class="check-row"><input type="checkbox" bind:checked={notifyBark} /> Bark</label>
            </div>
          </div>

          {#if unconfiguredChannels.length > 0}
            <div class="notice warning">
              <span class="notice-icon"><Icons name="alert" size={14} /></span>
              <div class="notice-body">
                {unconfiguredChannels.join("、")} 尚未填写密钥，匹配时将无法送达。
              </div>
              <button
                type="button"
                class="text-button notice-action"
                on:click={() => dispatch("openSettings", "notify")}
              >
                去配置
              </button>
            </div>
          {/if}

          <div class="field-row">
            <div class="field">
              <label for="notify-policy">去重策略</label>
              <select id="notify-policy" bind:value={notifyPolicy}>
                <option value="first_match">首次匹配通知一次</option>
                <option value="on_change">变化时通知</option>
                <option value="every_match">每次匹配都通知</option>
              </select>
            </div>
            <div class="field">
              <label for="notify-cooldown">冷却（秒，0 不限）</label>
              <input id="notify-cooldown" type="number" min="0" bind:value={notifyCooldownSeconds} />
            </div>
          </div>
        </div>

        <div class="section-block">
          <div class="section-head">
            <div class="section-label">Config JSON</div>
            <button type="button" class="text-button" on:click={formatConfigJson}>格式化</button>
          </div>
          <div class="field">
            <textarea
              class="mono"
              class:invalid={Boolean(configError)}
              bind:value={configJson}
              rows="3"
              placeholder={`{"threshold": 1}`}
            ></textarea>
            {#if configError}
              <p class="hint err-text">✕ {configError}</p>
            {:else}
              <p class="hint">仅存放非敏感参数；测试脚本会直接使用当前内容。</p>
            {/if}
          </div>
        </div>

        <div class="section-block">
          <div class="section-head">
            <div class="section-label">运行状态</div>
            {#if hasPersistedState}
              <button
                type="button"
                class="text-button"
                disabled={resettingState || event.isRunning}
                on:click={resetState}
              >
                <Icons name="rotate-ccw" size={12} />
                {resettingState ? "重置中…" : "重置状态"}
              </button>
            {/if}
          </div>
          <div class="field-row">
            <div class="field">
              <span class="field-label">持久 State</span>
              <div class="code-box compact selectable">{event.lastStateJson || "{}"}</div>
            </div>
            <div class="field">
              <span class="field-label">上次 Data</span>
              <div class="code-box compact selectable">{event.lastDataJson || "{}"}</div>
            </div>
          </div>
          {#if event.lastFingerprint}
            <p class="hint mono selectable" style="margin-top: 6px;">
              fingerprint: {event.lastFingerprint}
            </p>
          {/if}
        </div>
      {:else if tab === "runs"}
        {#if loadingHistory && runs.length === 0}
          <p class="hint">加载中…</p>
        {:else if runs.length === 0}
          <div class="empty" style="padding: 32px 16px;">
            <p class="empty-title">暂无运行记录</p>
          </div>
        {:else}
          <div class="record-list">
            {#each runs as r (r.id)}
              {@const badge = runBadge(r.status)}
              <div class="record-item">
                <div class="record-head">
                  <div class="record-title">
                    <span class="pill-badge {badge.cls}">
                      <Icons name={badge.icon} size={11} />
                      {badge.label}
                    </span>
                    <span class="record-meta num">退出码 {r.exitCode} · {r.durationMs}ms</span>
                  </div>
                  <div class="footer-group">
                    <span class="record-meta num">{formatTime(r.startedAt)}</span>
                    {#if r.logPath}
                      <button
                        class="text-button"
                        disabled={loadingLogId === r.id}
                        on:click={() => toggleFullLog(r.id)}
                      >
                        {loadingLogId === r.id
                          ? "读取中…"
                          : openLogIds[r.id]
                            ? "收起日志"
                            : "完整日志"}
                      </button>
                    {/if}
                  </div>
                </div>
                {#if r.summary}<div class="selectable">{r.summary}</div>{/if}
                {#if r.error}<div class="selectable err-text">✕ {r.error}</div>{/if}
                {#if openLogIds[r.id]}
                  <div class="code-box selectable" style="max-height: 260px;">{runLogs[r.id]}</div>
                {:else}
                  {#if r.stderrExcerpt}<div class="code-box selectable">stderr: {r.stderrExcerpt}</div>{/if}
                  {#if r.stdoutExcerpt}<div class="code-box selectable">stdout: {r.stdoutExcerpt}</div>{/if}
                {/if}
              </div>
            {/each}
          </div>
        {/if}
      {:else}
        {#if loadingHistory && deliveries.length === 0}
          <p class="hint">加载中…</p>
        {:else if deliveries.length === 0}
          <div class="empty" style="padding: 32px 16px;">
            <p class="empty-title">暂无通知投递记录</p>
          </div>
        {:else}
          <div class="record-list">
            {#each deliveries as d (d.id)}
              {@const badge = deliveryBadge(d.status)}
              <div class="record-item">
                <div class="record-head">
                  <div class="record-title">
                    <span class="pill-badge {badge.cls}">
                      <Icons name={badge.icon} size={11} />
                      {badge.label}
                    </span>
                    <span>{d.channel === "telegram" ? "Telegram" : "Bark"}</span>
                    <span class="record-meta num">{d.attempts}/{d.maxAttempts}</span>
                  </div>
                  <div class="footer-group">
                    <span class="record-meta num">{formatTime(d.updatedAt)}</span>
                    {#if d.payloadJson}
                      <button
                        class="text-button"
                        on:click={() =>
                          (openPayloadIds = { ...openPayloadIds, [d.id]: !openPayloadIds[d.id] })}
                      >
                        {openPayloadIds[d.id] ? "收起" : "详情"}
                      </button>
                    {/if}
                    {#if d.status === "failed"}
                      <button class="text-button" on:click={() => retryDelivery(d.id)}>重试</button>
                    {/if}
                  </div>
                </div>
                {#if d.lastError}
                  <div class="selectable err-text">✕ {d.lastError}</div>
                {/if}
                {#if openPayloadIds[d.id] && d.payloadJson}
                  <div class="code-box selectable">{formatPayload(d.payloadJson)}</div>
                {/if}
              </div>
            {/each}
          </div>
        {/if}
      {/if}
    </div>

    <div class="pane-footer">
      <div class="footer-group">
        <button class="text-button" class:danger={event.status !== "archived"} on:click={archiveOrRestore}>
          {event.status === "archived" ? "恢复" : "归档"}
        </button>
        {#if event.status === "archived"}
          <button class="text-button danger" on:click={() => dispatch("requestDelete", event)}>
            彻底删除
          </button>
        {/if}
      </div>
      <div class="footer-group">
        <button class="secondary" on:click={() => dispatch("close")}>关闭</button>
        {#if tab === "config"}
          <button class="primary" disabled={saving || Boolean(configError)} on:click={save}>
            {saving ? "保存中…" : "保存"}
          </button>
        {/if}
      </div>
    </div>
  </aside>
</div>
