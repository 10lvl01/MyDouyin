//go:build !windows

package app

// Non-Windows: no native subclass; touch runs through mygo framework InputEvents.

func (a *app) touchSyncNative() {}

func (a *app) touchNativeBridgeActive() bool { return false }

func (a *app) touchNativeBridgeInstalled() bool { return false }
