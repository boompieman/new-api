package model

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestLegacyContentExpiry(t *testing.T) {
	for _, kind := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(kind, func(t *testing.T) {
			var driver gorm.Dialector
			switch kind {
			case "sqlite":
				driver = sqlite.Open(":memory:")
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{})
			require.NoError(t, err)
			pool, err := db.DB()
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, pool.Close()) })
			// Pin all operations to this connection's temporary table.
			require.NoError(t, db.Connection(func(conn *gorm.DB) error {
				conn = conn.Session(&gorm.Session{NewDB: true})
				previous := DB
				DB = conn
				defer func() { DB = previous }()
				if kind == "sqlite" {
					PruneRequestContent()
					assert.False(t, conn.Migrator().HasTable("request_contents"))
				}
				require.NoError(t, conn.Exec("CREATE TEMPORARY TABLE request_contents (id INTEGER PRIMARY KEY, expires_at BIGINT)").Error)
				now := common.GetTimestamp()
				require.NoError(t, conn.Exec("INSERT INTO request_contents (id, expires_at) VALUES (1, ?), (2, ?)", now-1, now+3600).Error)
				empty, err := pruneLegacyContent(t.Context())
				require.NoError(t, err)
				assert.False(t, empty)
				var ids []int
				require.NoError(t, conn.Table("request_contents").Pluck("id", &ids).Error)
				assert.Equal(t, []int{2}, ids)
				require.NoError(t, conn.Table("request_contents").Where("id = ?", 2).Update("expires_at", now).Error)
				empty, err = pruneLegacyContent(t.Context())
				require.NoError(t, err)
				assert.True(t, empty)
				return nil
			}))
		})
	}
}
