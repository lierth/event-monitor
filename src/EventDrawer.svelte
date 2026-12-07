<script lang="ts">
  import { createEventDispatcher } from "svelte";
  import Icons from "./Icons.svelte";
  import {
    MonitorService,
    type DeliveryRecord,
    type Event,
    type RunRecord,
    type TestScriptResult,
  } from "./mygo";

  export let event: Event;

  const dispatch = createEventDispatcher<{
    close: void;
    updated: string;
    requestDelete: Event;
  }>();

  let tab: "config" | "runs" | "deliveries" = "config";
  let saving = false;
  let testing = false;
  let testResult: TestScriptResult | null = null;
  let feedback = "";
  let feedbackIsError = false;

  let runs: RunRecord[] = [];
  let deliveries: DeliveryRecord[] = [];
  let loadingHistory = false;

  let loadedId = "";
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
    name = event.name;
    description = event.description || "";
    kind = event.schedule.kind || "interval";
    everySeconds = event.schedule.everySeconds || 300;
    startAtLocal = toLocalDatetimeInput(event.schedule.startAt);
    onMatch = event.onMatch || "stop";
    onError = event.onError || "continue";
    errorThreshold = event.errorThreshold || 3;
    timeoutSecond = event.timeoutSecond || 30;
    const ch = event.notifyChannels || [];
    notifyTelegram = ch.includes("telegram");
    notifyBark = ch.includes("bark");
    notifyPolicy = event.notifyPolicy || "first_match";
    notifyCooldownSeconds = event.notifyCooldownSeconds || 0;
    configJson = event.configJson || "{}";
    testResult = null;
    feedback = "";
    loadHistory();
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

  async function loadHistory() {
    if (!event) return;
    loadingHistory = true;
    try {
      const [r, d] = await Promise.all([
        MonitorService.listRuns(event.id),
        MonitorService.listDeliveries(event.id),
      ]);
      runs = r || [];
      deliveries = d || [];
    } catch (err) {
      setNote(String(err), true);
    } finally {
      loadingHistory = false;
    }
  }

  async function save() {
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
      dispatch("updated", `已保存「${name.trim() || event.name}」的设置`);
      dispatch("close");
    } catch (err) {
      setNote(String(err), true);
    } finally {
      saving = false;
    }
  }

  async function testScript() {
    testing = true;
    testResult = null;
    setNote("");
    try {
      testResult = await MonitorService.testEventScript(event.id);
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
      setTimeout(loadHistory, 600);
    } catch (err) {
      setNote(String(err), true);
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
      setNote(`已导出事件包 ${res.fileName}（不含任何密钥）`);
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
      setTimeout(loadHistory, 600);
    } catch (err) {
      setNote(String(err), true);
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
      <div>
        <div class="section-label">
          事件详情 · {event.fileName} ({event.runtime}){event.version ? ` · v${event.version}` : ""}
        </div>
        <h2>{event.name}</h2>
      </div>
      <button class="icon-button" title="关闭" aria-label="关闭" on:click={() => dispatch("close")}>
        <Icons name="close" size={15} />
      </button>
    </div>

    <div class="subtabs" role="tablist">
      <button role="tab" aria-selected={tab === "config"} class:active={tab === "config"} on:click={() => (tab = "config")}>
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

    <div class="pane-body">
      {#if feedback}
        <div class="notice selectable {feedbackIsError ? 'error' : 'neutral'}">
          <span class="notice-icon"><Icons name={feedbackIsError ? "alert" : "check"} size={14} /></span>
          <div class="notice-body">{feedback}</div>
        </div>
      {/if}

      <div class="inline-actions">
        <button class="secondary" disabled={testing} on:click={testScript}>
          <Icons name="flask" size={14} />
          {testing ? "测试中…" : "测试脚本"}
        </button>
        {#if event.status !== "archived"}
          <button class="secondary" on:click={runNow}>
            <Icons name="play" size={13} />
            立即运行
          </button>
        {/if}
        <button class="secondary" on:click={openFolder}>
          <Icons name="folder" size={14} />
          打开目录
        </button>
        <button class="secondary" on:click={exportPkg}>
          <Icons name="download" size={14} />
          导出事件包
        </button>
      </div>

      {#if testResult}
        <div class="notice selectable {testResult.status === 'error' ? 'error' : testResult.status === 'matched' ? 'success' : 'neutral'}">
          <span class="notice-icon">
            <Icons name={testResult.status === "error" ? "x" : testResult.status === "matched" ? "check" : "pause"} size={14} />
          </span>
          <div class="notice-body">
            <strong>
              测试结果：{testResult.status === "matched" ? "已匹配" : testResult.status === "not_matched" ? "未匹配" : "执行错误"}
              （退出码 <span class="num">{testResult.exitCode}</span> · <span class="num">{testResult.durationMs}ms</span>）
            </strong>
            {#if testResult.summary}<div>摘要：{testResult.summary}</div>{/if}
            {#if testResult.error}<div>错误：{testResult.error}</div>{/if}
            {#if testResult.fingerprint}<div>Fingerprint：{testResult.fingerprint}</div>{/if}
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
            <label for="ev-name">事件名称</label>
            <input id="ev-name" type="text" bind:value={name} />
          </div>
          <div class="field">
            <label for="ev-desc">备注说明（可选）</label>
            <input id="ev-desc" type="text" bind:value={description} placeholder="记录这个脚本监控的目标" />
          </div>
          {#if event.readme}
            <div class="field">
              <span class="field-label">事件包 README</span>
              <div class="code-box selectable">{event.readme}</div>
            </div>
          {/if}
        </div>

        <div class="section-block">
          <div class="section-label">调度与容错</div>
          <div class="field-row">
            <div class="field">
              <label for="schedule-kind">调度方式</label>
              <select id="schedule-kind" bind:value={kind}>
                <option value="interval">按间隔循环</option>
                <option value="once">一次性执行</option>
              </select>
            </div>
            {#if kind === "interval"}
              <div class="field">
                <label for="schedule-interval">循环间隔（秒）</label>
                <input id="schedule-interval" type="number" min="1" bind:value={everySeconds} />
              </div>
            {:else}
              <div class="field">
                <label for="schedule-start">执行时间（留空则立即执行）</label>
                <input id="schedule-start" type="datetime-local" bind:value={startAtLocal} />
              </div>
            {/if}
          </div>

          {#if kind === "interval" && Number(everySeconds) > 0 && Number(everySeconds) < 10}
            <div class="notice warning">
              <span class="notice-icon"><Icons name="alert" size={14} /></span>
              <div class="notice-body">
                循环间隔小于 10 秒可能会带来较高的请求频率与通知压力，请确认目标服务允许高频检查。
              </div>
            </div>
          {/if}

          <div class="field-row">
            <div class="field">
              <label for="on-match">达到目标状态后</label>
              <select id="on-match" bind:value={onMatch}>
                <option value="stop">停止监控（默认）</option>
                <option value="continue">继续按计划监控</option>
              </select>
            </div>
            <div class="field">
              <label for="on-error">执行错误策略</label>
              <select id="on-error" bind:value={onError}>
                <option value="continue">记录错误并等待下次</option>
                <option value="retry">退避重试</option>
                <option value="pause">连续失败后自动暂停</option>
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
                <label for="err-threshold">自动暂停失败阈值（次）</label>
                <input id="err-threshold" type="number" min="1" bind:value={errorThreshold} />
              </div>
            {:else}
              <div class="field">
                <span class="field-label">上次持久状态</span>
                <div class="code-box selectable" style="margin-top: 0; max-height: 54px;">{event.lastStateJson || "{}"}</div>
              </div>
            {/if}
          </div>
        </div>

        <div class="section-block">
          <div class="section-label">匹配通知</div>
          <div class="field">
            <span class="field-label">发送渠道（在「设置」中配置密钥）</span>
            <div class="check-group">
              <label class="check-row"><input type="checkbox" bind:checked={notifyTelegram} /> Telegram</label>
              <label class="check-row"><input type="checkbox" bind:checked={notifyBark} /> Bark</label>
            </div>
          </div>
          <div class="field-row">
            <div class="field">
              <label for="notify-policy">去重策略</label>
              <select id="notify-policy" bind:value={notifyPolicy}>
                <option value="first_match">首次匹配通知一次</option>
                <option value="on_change">结果或 Fingerprint 变化时通知</option>
                <option value="every_match">每次匹配都通知</option>
              </select>
            </div>
            <div class="field">
              <label for="notify-cooldown">冷却时间（秒，0 为不限制）</label>
              <input id="notify-cooldown" type="number" min="0" bind:value={notifyCooldownSeconds} />
            </div>
          </div>
        </div>

        <div class="section-block">
          <div class="section-label">传递给脚本的 Config JSON</div>
          <div class="field">
            <textarea class="mono" bind:value={configJson} rows="3" placeholder={`{"threshold": 1}`}></textarea>
            <p class="hint">不要在此处填写明文密钥；通知与代理配置请在「设置」中管理。</p>
          </div>
        </div>
      {:else if tab === "runs"}
        {#if loadingHistory}
          <p class="hint">正在加载运行记录…</p>
        {:else if runs.length === 0}
          <p class="hint">暂无运行记录。</p>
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
                  <span class="record-meta num">{formatTime(r.startedAt)}</span>
                </div>
                {#if r.summary}<div class="selectable">{r.summary}</div>{/if}
                {#if r.error}<div class="selectable err-text">错误：{r.error}</div>{/if}
                {#if r.stderrExcerpt}<div class="code-box selectable">stderr: {r.stderrExcerpt}</div>{/if}
                {#if r.stdoutExcerpt}<div class="code-box selectable">stdout: {r.stdoutExcerpt}</div>{/if}
              </div>
            {/each}
          </div>
        {/if}
      {:else}
        {#if loadingHistory}
          <p class="hint">正在加载通知投递记录…</p>
        {:else if deliveries.length === 0}
          <p class="hint">暂无通知投递记录。</p>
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
                    <span class="record-meta num">尝试 {d.attempts}/{d.maxAttempts}</span>
                  </div>
                  <div class="footer-group">
                    <span class="record-meta num">{formatTime(d.updatedAt)}</span>
                    {#if d.status === "failed"}
                      <button class="text-button" on:click={() => retryDelivery(d.id)}>重试</button>
                    {/if}
                  </div>
                </div>
                {#if d.lastError}
                  <div class="selectable err-text">原因：{d.lastError}</div>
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
          {event.status === "archived" ? "恢复事件" : "归档事件"}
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
          <button class="primary" disabled={saving} on:click={save}>
            {saving ? "保存中…" : "保存设置"}
          </button>
        {/if}
      </div>
    </div>
  </aside>
</div>
