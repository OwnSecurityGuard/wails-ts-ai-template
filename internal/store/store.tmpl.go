// Package store 持有唯一的 xorm 引擎，并按聚合暴露仓储。
// 引擎不外泄：调用方只能拿到 Store 上的仓储字段（Settings/Chat/Demo/Trace/Workspace）。
package store

import (
	"path/filepath"

	"xorm.io/xorm"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"

	_ "modernc.org/sqlite"
)

type Store struct {
	engine    *xorm.Engine
	Settings  *SettingsRepo
	Chat      *ChatRepo
	Demo      *DemoRepo
	Trace     *AITraceRepo
	Workspace *WorkspaceRepo
}

// CodeOf 是给测试用的取码简写：断言里 store.CodeOf(err) 比引进 apperr 包少一层。
// 生产路径直接用 apperr.Code（main.go 就是这么写的），不要为了这一行让非测试代码依赖 store。
func CodeOf(err error) string { return apperr.Code(err) }

func New(dbPath string) (*Store, error) {
	engine, err := xorm.NewEngine("sqlite", dsn(dbPath))
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if err := engine.Sync(
		new(model.Setting),
		new(model.ChatSession),
		new(model.ChatMessage),
		new(model.DemoItem),
		new(model.AITrace),
		new(model.AITraceStep),
		new(model.Workspace),
		new(model.WorkspaceMemory),
		new(model.WorkspaceSkill),
	); err != nil {
		engine.Close()
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	if err := runMigrations(engine, filepath.Dir(dbPath)); err != nil {
		engine.Close()
		return nil, err
	}
	s := &Store{
		engine:    engine,
		Settings:  &SettingsRepo{engine: engine},
		Chat:      &ChatRepo{engine: engine},
		Demo:      &DemoRepo{engine: engine},
		Trace:     &AITraceRepo{engine: engine},
		Workspace: &WorkspaceRepo{engine: engine, dataDir: filepath.Dir(dbPath)},
	}
	if err := s.Settings.SeedDefaults(); err != nil {
		engine.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.engine.Close() }
