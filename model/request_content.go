package model

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// PruneRequestContent honors the expiry of records written by older releases.
// No new installation creates this table. Stop polling once the old data is gone.
func PruneRequestContent() {
	if !DB.Migrator().HasTable("request_contents") {
		return
	}
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		empty, err := pruneLegacyContent(ctx)
		cancel()
		if err != nil {
			common.SysError(common.LogText("request content retention failed: %s", err.Error()))
		} else if empty {
			return
		}
		time.Sleep(time.Minute)
	}
}

func pruneLegacyContent(ctx context.Context) (bool, error) {
	now := common.GetTimestamp()
	for {
		var ids []int
		db := DB.WithContext(ctx)
		if err := db.Table("request_contents").Where("expires_at <= ?", now).Limit(500).Pluck("id", &ids).Error; err != nil {
			return false, err
		}
		if len(ids) == 0 {
			var remaining []int
			err := db.Table("request_contents").Limit(1).Pluck("id", &remaining).Error
			return len(remaining) == 0, err
		}
		if err := db.Table("request_contents").Where("id IN ? AND expires_at <= ?", ids, now).Delete(&struct{}{}).Error; err != nil {
			return false, err
		}
	}
}
