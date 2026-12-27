// Package quotacli implements `chatgo quota`, printing this month's estimated
// provider spend against configured monthly budgets.
package quotacli

import (
	"fmt"
	"time"

	"chatgo/internal/config"
	"chatgo/internal/quota"
	"chatgo/internal/usage"
	"chatgo/pkg/models"
)

func Run(args []string) error {
	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}
	cm, err := models.NewConversationManager()
	var convs []models.Conversation
	if err == nil {
		convs, _ = cm.ListConversations()
	}
	var aux []usage.Entry
	if st, err := usage.OpenDefault(); err == nil {
		aux, _ = st.Entries(0)
		_ = st.Close()
	}
	rows := quota.Monthly(cfg, convs, aux, time.Now())
	if len(rows) == 0 {
		fmt.Println("本月暂无用量记录")
		return nil
	}
	fmt.Printf("%-20s %10s %10s %10s %10s %8s\n", "Provider", "估算花费", "预算", "剩余", "使用率", "调用")
	for _, r := range rows {
		budget := "-"
		remain := "-"
		pct := "-"
		if r.Budget > 0 {
			budget = fmt.Sprintf("$%.2f", r.Budget)
			remain = fmt.Sprintf("$%.2f", r.Remaining())
			pct = fmt.Sprintf("%.1f%%", r.Percent())
		}
		fmt.Printf("%-20s %10s %10s %10s %10s %8d\n", r.Provider, fmt.Sprintf("$%.4f", r.Cost), budget, remain, pct, r.Calls)
	}
	return nil
}
