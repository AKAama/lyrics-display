package main

import (
	"context"
	"os/exec"
)

const automationSettingsURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_Automation"

const onboardingMessage = `歌词会显示在屏幕顶部的菜单栏。两个 App 的打开顺序不限。

1. 打开「音乐」并播放一首歌曲。
2. 系统询问是否允许控制「音乐」时，点击「允许」，以读取歌曲、播放进度和歌词。
3. 如果之前选了「不允许」，前往「系统设置 → 隐私与安全性 → 自动化」，打开 lyrics-display 下的「音乐」开关。从终端启动时，请检查终端对应的条目。

若自动化列表还没有该条目，请先打开「音乐」触发权限请求。以后可从菜单栏重新打开此引导。`

func (a *app) startExperience(ctx context.Context) {
	state, err := a.experience.load()
	if err != nil {
		a.logger.Printf("load app state: %v", err)
	}
	if !state.OnboardingShown {
		a.showOnboarding()
		if err := a.experience.update(func(s *experienceState) { s.OnboardingShown = true }); err != nil {
			a.logger.Printf("save onboarding state: %v", err)
		}
	}
	if ctx.Err() != nil {
		return
	}
	go a.watchConfig(ctx)
	go a.handleMenuActions(ctx)
	go a.handleExperienceActions(ctx)
	go a.watchUpdates(ctx)
	go a.run(ctx)
}

func (a *app) showOnboarding() {
	a.dialogMu.Lock()
	defer a.dialogMu.Unlock()
	switch showAppDialog("欢迎使用 lyrics-display", onboardingMessage, "打开音乐", "权限设置", "稍后") {
	case 0:
		a.openMusic()
	case 1:
		a.openExternal(automationSettingsURL)
	}
}

func (a *app) openMusic() {
	if err := exec.Command("open", "-b", "com.apple.Music").Run(); err != nil {
		a.logger.Printf("open Music: %v", err)
		showAppDialog("无法打开音乐", "请从「应用程序」中手动打开「音乐」，再播放一首歌曲。", "知道了", "", "")
	}
}

func (a *app) openExternal(url string) {
	if err := exec.Command("open", url).Run(); err != nil {
		a.logger.Printf("open link: %v", err)
		showAppDialog("无法打开页面", "请手动打开：\n"+url, "知道了", "", "")
	}
}

func (a *app) handleExperienceActions(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.guideItem.ClickedCh:
			a.showOnboarding()
		case <-a.musicItem.ClickedCh:
			a.dialogMu.Lock()
			a.openMusic()
			a.dialogMu.Unlock()
		case <-a.permissionsItem.ClickedCh:
			a.dialogMu.Lock()
			a.openExternal(automationSettingsURL)
			a.dialogMu.Unlock()
		case <-a.updateItem.ClickedCh:
			go a.checkUpdates(ctx, true)
		}
	}
}
