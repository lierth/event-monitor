package main

import (
	_ "embed"
	"fmt"
	"log"

	"github.com/egoist/mygo"
)

//go:embed resources/tray.png
var trayMark []byte

var trayAction = mygo.NewEvent[string]("trayAction")

type appShell struct {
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
	if a.window.IsMinimized() {
		a.window.Restore()
	}
	a.window.Show()
	a.window.Focus()
}

func (a *appShell) toggleWindow() {
	if a.window == nil {
		return
	}
	if a.window.IsVisible() && !a.window.IsMinimized() {
		a.window.Hide()
		return
	}
	a.showWindow()
}

func trayStatus(sum TraySummary) string {
	line := fmt.Sprintf("监控中 %d", sum.ActiveCount)
	if sum.RunningCount > 0 {
		line += fmt.Sprintf(" · 运行中 %d", sum.RunningCount)
	}
	if sum.PausedCount > 0 {
		line += fmt.Sprintf(" · 已暂停 %d", sum.PausedCount)
	}
	if sum.MatchedCount > 0 {
		line += fmt.Sprintf(" · 已匹配 %d", sum.MatchedCount)
	}
	if sum.ErrorCount > 0 {
		line += fmt.Sprintf(" · 异常 %d", sum.ErrorCount)
	}
	return line
}

func (a *appShell) buildTrayMenu() *mygo.Menu {
	sum := a.service.GetSummary()
	open := func(action string) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			a.showWindow()
			if action != "" {
				if err := trayAction.Emit(a.window, action); err != nil {
					log.Printf("tray %s: %v", action, err)
				}
			}
		}
	}
	icon, err := mygo.NewMenuIcon(trayMark, true)
	if err != nil {
		log.Printf("tray menu icon: %v", err)
	}
	items := []*mygo.MenuItem{
		{Label: "打开 Event Monitor", Icon: icon, Subtitle: trayStatus(sum), Click: open("")},
		{Label: "导入事件…", Accelerator: "CmdOrCtrl+I", Click: open("import")},
		mygo.Separator(),
	}
	if sum.ActiveCount+sum.PausedCount+sum.ErrorCount > 0 {
		items = append(items,
			&mygo.MenuItem{Label: "全部暂停", Disabled: sum.ActiveCount == 0, Click: func(*mygo.MenuItem, *mygo.Window) {
				go a.runBatch(a.service.PauseAllEvents)
			}},
			&mygo.MenuItem{Label: "全部恢复", Disabled: sum.PausedCount+sum.ErrorCount == 0, Click: func(*mygo.MenuItem, *mygo.Window) {
				go a.runBatch(a.service.ResumeAllEvents)
			}},
			mygo.Separator(),
		)
	}
	return mygo.NewMenu(append(items,
		&mygo.MenuItem{Label: "设置…", Accelerator: "CmdOrCtrl+,", Click: open("settings")},
		&mygo.MenuItem{Label: "检查更新…", Click: open("update")},
		mygo.Separator(),
		&mygo.MenuItem{Label: "退出 Event Monitor", Role: mygo.RoleQuit},
	))
}

func (a *appShell) runBatch(run func() error) {
	if err := run(); err != nil {
		log.Printf("tray: %v", err)
	}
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
	if a.quitting {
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
		})
		if err != nil {
			log.Printf("tray: %v", err)
			return
		}
		tray.OnRightClick(a.toggleWindow)
		tray.OnClick(func() {
			menu := a.buildTrayMenu()
			tray.SetMenu(menu)
			defer tray.SetMenu(nil)
			tray.PopUpMenu()
		})
		a.tray = tray
	}

	sum := a.service.GetSummary()
	a.tray.SetToolTip("Event Monitor · " + trayStatus(sum) + "\n单击打开菜单，右键显示或隐藏窗口")

	// A transient running count would move nearby menu bar icons every run.
	nextTitle := ""
	if sum.ErrorCount > 0 {
		nextTitle = fmt.Sprintf("!%d", sum.ErrorCount)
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
		if shell.tray != nil {
			shell.tray.Destroy()
			shell.tray = nil
		}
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
			mygo.RunOnMain(shell.syncTray)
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
