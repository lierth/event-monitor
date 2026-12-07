<script lang="ts">
  import { createEventDispatcher, onMount } from "svelte";
  import Icons from "./Icons.svelte";
  import { MonitorService, type AppSettings } from "./mygo";

  export let settings: AppSettings;

  const dispatch = createEventDispatcher<{
    close: void;
    saved: AppSettings;
    checkUpdate: void;
  }>();

  let tab: "notify" | "proxy" | "general" = "notify";
  let form: AppSettings = { ...settings };
  let appVersion = "0.2.0";

  let busy = false;
  let testingChannel = "";
  let message = "";
  let isError = false;

  onMount(async () => {
    const [cfg, ver] = await Promise.all([
      MonitorService.getSettings(),
      MonitorService.getAppVersion(),
    ]);
    form = { ...cfg };
    appVersion = ver;
  });

  function showMsg(text: string, err = false) {
    message = text;
    isError = err;
  }

  async function saveAll() {
    busy = true;
    showMsg("");
    try {
      const updated = await MonitorService.updateSettings({
        ...form,
        telegramBotToken: form.telegramBotToken.trim(),
        telegramChatId: form.telegramChatId.trim(),
        barkServerUrl: form.barkServerUrl.trim(),
        barkKey: form.barkKey.trim(),
        proxyUrl: form.proxyUrl.trim(),
        proxyUsername: form.proxyUsername.trim(),
        proxyPassword: form.proxyPassword,
        defaultTimeoutSec: Number(form.defaultTimeoutSec) || 30,
        defaultMaxRetries: Number(form.defaultMaxRetries) || 3,
        maxConcurrency: Number(form.maxConcurrency) || 4,
      });
      form = updated;
      dispatch("saved", updated);
      showMsg("设置已保存");
    } catch (err) {
      showMsg(String(err), true);
    } finally {
      busy = false;
    }
  }

  async function sendTest(channel: "telegram" | "bark") {
    testingChannel = channel;
    showMsg("");
    try {
      await saveAll();
      await MonitorService.testNotification(channel);
      showMsg(`${channel === "telegram" ? "Telegram" : "Bark"} 测试通知已发送`);
    } catch (err) {
      showMsg(String(err), true);
    } finally {
      testingChannel = "";
    }
  }
</script>

<div
  class="backdrop modal-center"
  role="presentation"
  on:click={(e) => e.currentTarget === e.target && dispatch("close")}
>
  <div class="dialog" role="dialog" aria-modal="true" aria-label="应用设置">
    <div class="pane-header">
      <div>
        <div class="section-label">Preferences</div>
        <h2>设置</h2>
      </div>
      <button class="icon-button" title="关闭" aria-label="关闭" on:click={() => dispatch("close")}>
        <Icons name="close" size={15} />
      </button>
    </div>

    <div class="subtabs" role="tablist">
      <button role="tab" aria-selected={tab === "notify"} class:active={tab === "notify"} on:click={() => (tab = "notify")}>
        通知渠道
      </button>
      <button role="tab" aria-selected={tab === "proxy"} class:active={tab === "proxy"} on:click={() => (tab = "proxy")}>
        网络代理
      </button>
      <button role="tab" aria-selected={tab === "general"} class:active={tab === "general"} on:click={() => (tab = "general")}>
        常规与外观
      </button>
    </div>

    <div class="pane-body">
      {#if message}
        <div class="notice selectable {isError ? 'error' : 'success'}">
          <span class="notice-icon"><Icons name={isError ? "alert" : "check"} size={14} /></span>
          <div class="notice-body">{message}</div>
        </div>
      {/if}

      {#if tab === "notify"}
        <div class="section-block">
          <div class="vault-bar-head">
            <div class="section-label" style="margin: 0">Telegram</div>
            <button
              class="secondary"
              disabled={testingChannel !== "" || busy}
              on:click={() => sendTest("telegram")}
            >
              {testingChannel === "telegram" ? "发送中…" : "发送测试通知"}
            </button>
          </div>
          <div class="field-row">
            <div class="field">
              <label for="tg-token">Bot Token</label>
              <input
                id="tg-token"
                type="password"
                bind:value={form.telegramBotToken}
                placeholder="123456:ABC-DEF..."
              />
            </div>
            <div class="field">
              <label for="tg-chat">Chat ID</label>
              <input id="tg-chat" type="text" bind:value={form.telegramChatId} placeholder="-100123456789" />
            </div>
          </div>
          <div class="field">
            <label for="tg-tmpl">消息模板（支持 {"{{event}}"} {"{{summary}}"} {"{{time}}"} {"{{url}}"} {"{{urlLine}}"}）</label>
            <textarea id="tg-tmpl" rows="3" bind:value={form.telegramTemplate}></textarea>
          </div>
        </div>

        <div class="section-block">
          <div class="vault-bar-head">
            <div class="section-label" style="margin: 0">Bark</div>
            <button
              class="secondary"
              disabled={testingChannel !== "" || busy}
              on:click={() => sendTest("bark")}
            >
              {testingChannel === "bark" ? "发送中…" : "发送测试通知"}
            </button>
          </div>
          <div class="field-row">
            <div class="field">
              <label for="bark-url">服务器地址</label>
              <input id="bark-url" type="text" bind:value={form.barkServerUrl} placeholder="https://api.day.app" />
            </div>
            <div class="field">
              <label for="bark-key">Bark Key</label>
              <input
                id="bark-key"
                type="password"
                bind:value={form.barkKey}
                placeholder="你的设备 Key"
              />
            </div>
          </div>
          <div class="field-row">
            <div class="field">
              <label for="bark-level">通知级别</label>
              <select id="bark-level" bind:value={form.barkLevel}>
                <option value="active">默认（active）</option>
                <option value="timeSensitive">时效性（timeSensitive）</option>
                <option value="passive">静默（passive）</option>
              </select>
            </div>
            <div class="field">
              <label for="bark-group">分组名</label>
              <input id="bark-group" type="text" bind:value={form.barkGroup} placeholder="Event Monitor" />
            </div>
          </div>
        </div>
      {:else if tab === "proxy"}
        <div class="section-block">
          <div class="section-label">网络代理策略</div>
          <div class="field">
            <label for="proxy-mode">代理模式</label>
            <select id="proxy-mode" bind:value={form.proxyMode}>
              <option value="system">跟随 macOS 系统代理（默认）</option>
              <option value="off">关闭代理（直连）</option>
              <option value="custom">自定义 HTTP / SOCKS5 代理</option>
            </select>
            <p class="hint">
              通知请求会按此模式发送；运行脚本时会同步注入 HTTP_PROXY / HTTPS_PROXY / ALL_PROXY 环境变量，是否使用由脚本自行决定。
            </p>
          </div>

          {#if form.proxyMode === "custom"}
            <div class="field">
              <label for="proxy-url">代理地址</label>
              <input
                id="proxy-url"
                type="text"
                bind:value={form.proxyUrl}
                placeholder="http://127.0.0.1:7890 或 socks5://127.0.0.1:1080"
              />
            </div>
            <div class="field-row">
              <div class="field">
                <label for="proxy-user">代理用户名（可选）</label>
                <input
                  id="proxy-user"
                  type="text"
                  bind:value={form.proxyUsername}
                  placeholder="无需认证可留空"
                />
              </div>
              <div class="field">
                <label for="proxy-pass">代理密码（可选）</label>
                <input
                  id="proxy-pass"
                  type="password"
                  bind:value={form.proxyPassword}
                  placeholder="无需认证可留空"
                />
              </div>
            </div>
          {/if}
        </div>
      {:else}
        <div class="section-block">
          <div class="section-label">外观与行为</div>
          <div class="field">
            <label for="theme-select">界面主题</label>
            <select id="theme-select" bind:value={form.theme}>
              <option value="system">跟随系统（默认）</option>
              <option value="light">浅色</option>
              <option value="dark">深色</option>
            </select>
          </div>
          <div class="field">
            <label class="check-row"><input type="checkbox" bind:checked={form.showInMenuBar} /> 在顶部菜单栏显示快捷图标</label>
          </div>
          <div class="field">
            <label class="check-row"><input type="checkbox" bind:checked={form.launchAtLogin} /> 登录 macOS 时自动在后台启动</label>
          </div>
          <div class="field">
            <label class="check-row"><input type="checkbox" bind:checked={form.systemNotify} /> 匹配或错误暂停时发送 macOS 本地通知</label>
          </div>
        </div>

        <div class="section-block">
          <div class="section-label">默认调度限制</div>
          <div class="field-row-3">
            <div class="field">
              <label for="def-timeout">默认超时（秒）</label>
              <input id="def-timeout" type="number" min="1" bind:value={form.defaultTimeoutSec} />
            </div>
            <div class="field">
              <label for="def-retries">默认重试次数</label>
              <input id="def-retries" type="number" min="1" max="10" bind:value={form.defaultMaxRetries} />
            </div>
            <div class="field">
              <label for="max-conc">全局最大并发</label>
              <input id="max-conc" type="number" min="1" max="32" bind:value={form.maxConcurrency} />
            </div>
          </div>
        </div>

        <div class="section-block">
          <div class="vault-bar-head">
            <div>
              <div class="section-label" style="margin-bottom: 3px">应用更新</div>
              <p class="hint num">当前版本 v{appVersion} · 从 GitHub Releases 检查并一键更新</p>
            </div>
            <button class="secondary" on:click={() => dispatch("checkUpdate")}>
              <Icons name="download" size={14} />
              检查更新
            </button>
          </div>
          <div class="field">
            <label class="check-row"><input type="checkbox" bind:checked={form.autoCheckUpdates} /> 启动应用时自动检查新版本</label>
          </div>
        </div>
      {/if}
    </div>

    <div class="pane-footer">
      <span class="hint">修改后点击保存立即生效，日志与导出自动脱敏</span>
      <div class="footer-group">
        <button class="secondary" on:click={() => dispatch("close")}>关闭</button>
        <button class="primary" disabled={busy} on:click={saveAll}>
          {busy ? "保存中…" : "保存设置"}
        </button>
      </div>
    </div>
  </div>
</div>
