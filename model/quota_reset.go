package model

import (
	"time"

	"github.com/songquanpeng/one-api/common/logger"
)

var quotaResetTicker *time.Ticker

func StartQuotaResetScheduler() {
	if quotaResetTicker != nil {
		logger.SysLog("quota reset scheduler already started")
		return
	}

	quotaResetTicker = time.NewTicker(1 * time.Minute)
	go func() {
		for range quotaResetTicker.C {
			checkAndResetAllTokensQuota()
		}
	}()
	logger.SysLog("quota reset scheduler started, checking every minute")
}

func StopQuotaResetScheduler() {
	if quotaResetTicker != nil {
		quotaResetTicker.Stop()
		quotaResetTicker = nil
		logger.SysLog("quota reset scheduler stopped")
	}
}

func checkAndResetAllTokensQuota() {
	var tokens []Token
	err := DB.Find(&tokens).Error
	if err != nil {
		logger.SysError("failed to fetch tokens for quota reset check: " + err.Error())
		return
	}

	resetCount := 0
	for _, token := range tokens {
		if token.ResetInterval == 0 {
			continue
		}

		err := token.CheckAndResetQuota()
		if err != nil {
			logger.SysError("failed to reset quota for token "+token.Name+" (#"+string(rune(token.Id))+"): " + err.Error())
			continue
		}

		if token.LastResetTime > 0 {
			resetCount++
			logger.SysLogf("quota reset for token %s (#%d) with interval %d", token.Name, token.Id, token.ResetInterval)
		}
	}

	if resetCount > 0 {
		logger.SysLogf("reset quota for %d tokens", resetCount)
	}
}