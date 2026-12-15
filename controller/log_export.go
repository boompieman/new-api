package controller

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

const logExportFlushInterval = 500

var usageLogCSVHeaders = []string{
	"id",
	"created_at",
	"created_time",
	"type",
	"type_name",
	"channel",
	"channel_name",
	"user_id",
	"username",
	"token_id",
	"token_name",
	"model_name",
	"group",
	"prompt_tokens",
	"completion_tokens",
	"total_tokens",
	"quota",
	"fee_quota",
	"cost_usd",
	"use_time",
	"is_stream",
	"ip",
	"request_id",
	"upstream_request_id",
	"content",
	"other",
}

func ExportAllLogsCSV(c *gin.Context) {
	exportLogs(c, true, true)
}

func ExportUserLogsCSV(c *gin.Context) {
	exportLogs(c, false, true)
}

func validateCSVQuery(c *gin.Context, filter model.LogFilter, all bool) error {
	for _, key := range []string{"type", "channel"} {
		if !all && key == "channel" {
			continue
		}
		if value := c.Query(key); value != "" {
			if _, err := strconv.Atoi(value); err != nil {
				return fmt.Errorf("%s must be an integer", key)
			}
		}
	}
	if filter.StartTimestamp <= 0 || filter.EndTimestamp <= 0 {
		return fmt.Errorf("start_timestamp and end_timestamp must be positive Unix timestamps")
	}
	if filter.StartTimestamp > filter.EndTimestamp {
		return fmt.Errorf("start_timestamp must not be after end_timestamp")
	}
	return nil
}

// Start the download only after the query succeeds. An empty export still gets a header.
func streamLogsCSV(c *gin.Context, filter model.LogFilter, all bool) {
	writer := csv.NewWriter(c.Writer)
	writer.UseCRLF = true
	count := 0
	start := func() error {
		filename := fmt.Sprintf(
			"usage-logs-%s-%s.csv",
			time.Unix(filter.StartTimestamp, 0).UTC().Format("20060102-1504"),
			time.Unix(filter.EndTimestamp, 0).UTC().Format("20060102-1504"),
		)
		c.Header("Cache-Control", "no-store")
		c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("X-Accel-Buffering", "no")
		c.Header("X-Content-Type-Options", "nosniff")

		if _, err := c.Writer.Write([]byte{0xef, 0xbb, 0xbf}); err != nil {
			return err
		}
		return writer.Write(usageLogCSVHeaders)
	}
	writeLog := func(log *model.Log) error {
		if count == 0 {
			if err := start(); err != nil {
				return err
			}
		}
		if err := writer.Write(usageLogCSVRecord(log)); err != nil {
			return err
		}
		count++
		if count%logExportFlushInterval == 0 {
			writer.Flush()
			if err := writer.Error(); err != nil {
				return err
			}
			c.Writer.Flush()
		}
		return nil
	}
	ctx := c.Request.Context()
	var err error
	if all {
		err = model.StreamAllLogs(ctx, filter, c.GetInt("role"), writeLog)
	} else {
		err = model.StreamUserLogs(ctx, c.GetInt("id"), filter, writeLog)
	}
	if ctx.Err() != nil {
		return
	}
	if err == nil && count == 0 {
		err = start()
	}
	if err == nil {
		writer.Flush()
		err = writer.Error()
	}
	if err != nil {
		logger.LogError(ctx, "failed to export usage log CSV: "+err.Error())
		if !c.Writer.Written() {
			common.ApiErrorT(c, "Failed to export logs")
			return
		}
		// A truncated CSV cannot carry a JSON error trailer.
		panic(http.ErrAbortHandler)
	}
}

func usageLogCSVRecord(log *model.Log) []string {
	feeQuota := log.Quota
	if log.Other != "" {
		other := struct {
			FeeQuota *int `json:"fee_quota"`
		}{}
		if err := common.Unmarshal([]byte(log.Other), &other); err == nil && other.FeeQuota != nil {
			feeQuota = *other.FeeQuota
		}
	}

	costUSD := ""
	if common.QuotaPerUnit > 0 {
		costUSD = strconv.FormatFloat(float64(feeQuota)/common.QuotaPerUnit, 'f', 6, 64)
	}

	return []string{
		strconv.Itoa(log.Id),
		strconv.FormatInt(log.CreatedAt, 10),
		time.Unix(log.CreatedAt, 0).UTC().Format("2006-01-02 15:04:05"),
		strconv.Itoa(log.Type),
		usageLogTypeName(log.Type),
		strconv.Itoa(log.ChannelId),
		spreadsheetSafeCSVText(log.ChannelName),
		strconv.Itoa(log.UserId),
		spreadsheetSafeCSVText(log.Username),
		strconv.Itoa(log.TokenId),
		spreadsheetSafeCSVText(log.TokenName),
		spreadsheetSafeCSVText(log.ModelName),
		spreadsheetSafeCSVText(log.Group),
		strconv.Itoa(log.PromptTokens),
		strconv.Itoa(log.CompletionTokens),
		strconv.Itoa(log.PromptTokens + log.CompletionTokens),
		strconv.Itoa(log.Quota),
		strconv.Itoa(feeQuota),
		costUSD,
		strconv.Itoa(log.UseTime),
		strconv.FormatBool(log.IsStream),
		spreadsheetSafeCSVText(log.Ip),
		spreadsheetSafeCSVText(log.RequestId),
		spreadsheetSafeCSVText(log.UpstreamRequestId),
		spreadsheetSafeCSVText(log.Content),
		spreadsheetSafeCSVText(log.Other),
	}
}

func spreadsheetSafeCSVText(value string) string {
	if value == "" {
		return value
	}
	if strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}

func usageLogTypeName(logType int) string {
	switch logType {
	case model.LogTypeTopup:
		return "Top-up"
	case model.LogTypeConsume:
		return "Consume"
	case model.LogTypeManage:
		return "Manage"
	case model.LogTypeSystem:
		return "System"
	case model.LogTypeError:
		return "Error"
	case model.LogTypeRefund:
		return "Refund"
	case model.LogTypeLogin:
		return "Login"
	default:
		return "Unknown"
	}
}
