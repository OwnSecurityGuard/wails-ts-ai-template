package service

import "{{.ModulePath}}/internal/store"

type StatsService struct {
	store   *store.Store
	dataDir string
}

func NewStatsService(s *store.Store, dataDir string) *StatsService {
	return &StatsService{store: s, dataDir: dataDir}
}

type Overview struct {
	Sessions  int64   `json:"sessions"`
	Messages  int64   `json:"messages"`
	ItemCount int64   `json:"itemCount"`
	ItemValue float64 `json:"itemValue"`
	DBDir     string  `json:"dbDir"`
}

// Overview 只统计当前工作区。直接持多个 repo，不借道其他 service（spec §3 边界规则 2）。
func (svc *StatsService) Overview(workspaceID int64) (Overview, error) {
	sessionCount, err := svc.store.Chat.CountSessionsIn(workspaceID)
	if err != nil {
		return Overview{}, err
	}
	messages, err := svc.store.Chat.CountMessagesIn(workspaceID)
	if err != nil {
		return Overview{}, err
	}
	summary, err := svc.store.Demo.SummaryIn(workspaceID)
	if err != nil {
		return Overview{}, err
	}
	return Overview{
		Sessions:  sessionCount,
		Messages:  messages,
		ItemCount: summary.Count,
		ItemValue: summary.TotalValue,
		DBDir:     svc.dataDir,
	}, nil
}
