package main

import (
	_ "embed"
	"fmt"
	"log"
	"sync"

	"github.com/egoist/mygo"
)

//go:embed resources/tray.png
var trayMark []byte

type appShell struct {
	mu        sync.Mutex
	service   *MonitorService
	window    *mygo.Window
	tray      *mygo.Tray
	trayTitle string
	policy    mygo.ActivationPolicy
	quitting  bool
}

func (a *appShell) showWindow() {
	if a.window == nil {
		return
	}
	a.window.Show()
	a.window.Focus()
}

func (a *appShell) toggleWindow() {
	if a.window == nil {
		return
	}
	if a.window.IsVisible() {
		a.window.Hide()
		return
	}
	a.showWindow()
}

func (a *appShell) buildTrayMenu() *mygo.Menu {
	sum := a.service.GetSummary()
	statusLine := fmt.Sprintf("监控中 %d · 已匹配 %d", sum.ActiveCount, sum.MatchedCount)
	if sum.ErrorCount > 0 {
		statusLine += fmt.Sprintf(" · 异常 %d", sum.ErrorCount)
	}
	if sum.RunningCount > 0 {
		statusLine += fmt.Sprintf(" · 运行中 %d", sum.RunningCount)
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: statusLine, Disabled: true},
		mygo.Separator(),
		{Label: "打开 Event Monitor", Click: func(*mygo.MenuItem, *mygo.Window) { a.showWindow() }},
		{Label: "全部暂停", Disabled: sum.ActiveCount == 0, Click: func(*mygo.MenuItem, *mygo.Window) { _ = a.service.PauseAllEvents() }},
		{Label: "全部恢复", Disabled: sum.PausedCount == 0 && sum.ErrorCount == 0, Click: func(*mygo.MenuItem, *mygo.Window) { _ = a.service.ResumeAllEvents() }},
		mygo.Separator(),
		{Label: "检查更新…", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.service.requestUpdateCheckFromTray()
			a.showWindow()
		}},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	})
}

func (a *appShell) applyPolicy(target mygo.ActivationPolicy) {
	if a.policy == target {
		return
	}
	a.policy = target
	mygo.App.SetActivationPolicy(target)
	if a.window != nil && a.window.IsVisible() {
		a.window.Focus()
	}
}

func (a *appShell) syncTray() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.service == nil {
		return
	}
	settings := a.service.GetSettings()
	if !settings.ShowInMenuBar {
		if a.tray != nil {
			a.tray.Destroy()
			a.tray = nil
			a.trayTitle = ""
		}
		a.applyPolicy(mygo.ActivationPolicyRegular)
		return
	}
	a.applyPolicy(mygo.ActivationPolicyAccessory)
	if a.tray == nil {
		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "event-monitor",
			Icon:           trayMark,
			IconIsTemplate: true,
			ToolTip:        "Event Monitor — 点击打开",
		})
		if err != nil {
			log.Printf("tray: %v", err)
			return
		}
		tray.OnClick(a.toggleWindow)
		tray.OnRightClick(func() {
			menu := a.buildTrayMenu()
			tray.SetMenu(menu)
			defer tray.SetMenu(nil)
			tray.PopUpMenu()
		})
		a.tray = tray
	}

	sum := a.service.GetSummary()
	tip := fmt.Sprintf("Event Monitor — 监控中 %d", sum.ActiveCount)
	if sum.ErrorCount > 0 {
		tip += fmt.Sprintf(" · 异常 %d", sum.ErrorCount)
	}
	if sum.MatchedCount > 0 {
		tip += fmt.Sprintf(" · 已匹配 %d", sum.MatchedCount)
	}
	a.tray.SetToolTip(tip)

	// Keep the menu bar quiet: only update title when it actually changes.
	nextTitle := ""
	switch {
	case sum.ErrorCount > 0:
		nextTitle = fmt.Sprintf("×%d", sum.ErrorCount)
	case sum.RunningCount > 0:
		nextTitle = fmt.Sprintf("%d", sum.RunningCount)
	}
	if nextTitle != a.trayTitle {
		a.trayTitle = nextTitle
		a.tray.SetTitle(nextTitle)
	}
}

func main() {
	mygo.App.SetName("Event Monitor")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	service, err := newMonitorService()
	if err != nil {
		log.Fatalf("init monitor service: %v", err)
	}
	mygo.Bind(service)

	shell := &appShell{service: service}
	if service.GetSettings().ShowInMenuBar {
		shell.policy = mygo.ActivationPolicyAccessory
	} else {
		shell.policy = mygo.ActivationPolicyRegular
	}
	mygo.App.SetActivationPolicy(shell.policy)
	service.appVersion = mygo.App.Version()
	service.openPath = func(path string) error {
		return mygo.Shell.OpenPath(path)
	}
	service.openExternal = func(u string) error {
		return mygo.Shell.OpenExternal(u)
	}
	service.relaunchApp = func() {
		mygo.App.Relaunch()
	}
	service.pickDirectory = func() (string, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      shell.window,
			Title:       "选择事件包目录",
			ButtonLabel: "导入目录",
			Directory:   true,
		})
		if err != nil || len(paths) == 0 {
			return "", err
		}
		return paths[0], nil
	}
	service.setLoginItem = func(enabled bool) error {
		return mygo.App.SetOpenAtLogin(enabled)
	}
	service.notifyDesktop = func(title, body string) {
		if !mygo.NotificationsSupported() {
			return
		}
		n := mygo.NewNotification(mygo.NotificationOptions{
			Title: title,
			Body:  body,
			Group: "event-monitor",
		})
		_ = n.Show()
	}

	mygo.App.OnSecondInstance(func([]string, string) {
		shell.showWindow()
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		shell.quitting = true
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		shell.mu.Lock()
		if shell.tray != nil {
			shell.tray.Destroy()
			shell.tray = nil
		}
		shell.mu.Unlock()
		service.Shutdown()
	})

	mygo.App.WhenReady(func() {
		startHidden := mygo.App.WasOpenedAtLogin()
		shell.window = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Event Monitor",
			Width:           1040,
			Height:          740,
			MinWidth:        760,
			MinHeight:       520,
			BackgroundColor: "light-dark(#f4f4f6, #1a1a1e)",
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			StateKey:        "main",
			URL:             "/",
			Hidden:          startHidden,
		})
		shell.window.OnClose(func(event *mygo.CloseEvent) {
			if !shell.quitting && service.GetSettings().ShowInMenuBar {
				event.PreventDefault()
				shell.window.Hide()
			}
		})

		service.onStateChange = func() {
			shell.syncTray()
		}
		shell.syncTray()
		if !startHidden {
			shell.showWindow()
		}
		service.startScheduler()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
