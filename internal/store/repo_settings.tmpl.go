package store

import (
	"sort"

	"xorm.io/xorm"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"
)

type SettingsRepo struct{ engine *xorm.Engine }

var defaults = map[string]string{
	model.KeyLanguage:   model.DefaultLang,
	model.KeyAIBaseURL:  model.DefaultBaseURL,
	model.KeyAIModel:    model.DefaultModel,
	model.KeyAITemp:     model.DefaultTemp,
	model.KeyAIContextN: model.DefaultContext,
	model.KeyAITimeout:  model.DefaultTimeout,
}

// SeedDefaults 只插入缺失键，已有值一律保留——否则用户改过的设置会被每次启动冲掉。
func (r *SettingsRepo) SeedDefaults() error {
	for k, v := range defaults {
		exist, err := r.engine.Where("`key` = ?", k).Exist(new(model.Setting))
		if err != nil {
			return apperr.New(apperr.DBInitFailed, err.Error())
		}
		if exist {
			continue
		}
		if _, err := r.engine.Insert(&model.Setting{Key: k, Value: v}); err != nil {
			return apperr.New(apperr.DBInitFailed, err.Error())
		}
	}
	return nil
}

func (r *SettingsRepo) Get(key string) (string, error) {
	var row model.Setting
	ok, err := r.engine.Where("`key` = ?", key).Get(&row)
	if err != nil {
		return "", apperr.New(apperr.DBInitFailed, err.Error())
	}
	if !ok {
		return "", nil
	}
	return row.Value, nil
}

func (r *SettingsRepo) Set(key, value string) error {
	if _, known := defaults[key]; !known {
		return apperr.New(apperr.SettingsInvalid, "unknown setting key: "+key)
	}
	// 必须点名 Cols("value")：xorm 的 Update 跳过零值字符串字段，
	// 否则 Set(key, "") 只改 updated_at、值原样留着却返回 nil（实测）。
	updated, err := r.engine.Where("`key` = ?", key).Cols("value").Update(&model.Setting{Value: value})
	if err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	if updated == 0 {
		if _, err := r.engine.Insert(&model.Setting{Key: key, Value: value}); err != nil {
			return apperr.New(apperr.DBInitFailed, err.Error())
		}
	}
	return nil
}

// SetAll 一笔事务写多个键：任一失败整笔回滚，不留"半套配置"。
//
// 白名单检查也放在事务里，不是顺手：把检查留在外面等于"检查完交给另一段代码去写"，
// 中间没人保证还是同一批键。
// 键先排序再写——map 迭代顺序是随机的，不排序的话同一个非法输入两次运行会
// 在不同位置失败，回滚测试（TestSetAllRollsBackOnUnknownKey）也就成了碰运气。
func (r *SettingsRepo) SetAll(values map[string]string) error {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	session := r.engine.NewSession()
	defer session.Close()
	// 必须显式 Begin，理由同 DeleteSession（repo_chat.go:50 的注释）：
	// NewSession 出来是 isAutoCommit=true，不 Begin 时每条 UPDATE 各自成事务。
	if err := session.Begin(); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	for _, k := range keys {
		if _, known := defaults[k]; !known {
			session.Rollback()
			return apperr.New(apperr.SettingsInvalid, "unknown setting key: "+k)
		}
		// 必须点名 Cols("value")：xorm 的 Update 跳过零值字符串字段，
		// 不点名的话 SetAll(key, "") 只刷 updated_at 却返回 nil（Set 里同一条实测）。
		updated, err := session.Where("`key` = ?", k).Cols("value").Update(&model.Setting{Value: values[k]})
		if err != nil {
			session.Rollback()
			return apperr.New(apperr.DBInitFailed, err.Error())
		}
		if updated == 0 {
			if _, err := session.Insert(&model.Setting{Key: k, Value: values[k]}); err != nil {
				session.Rollback()
				return apperr.New(apperr.DBInitFailed, err.Error())
			}
		}
	}
	// Commit 失败不补 Rollback，原因见 repo_chat.go 的 DeleteSession。
	if err := session.Commit(); err != nil {
		return apperr.New(apperr.DBInitFailed, err.Error())
	}
	return nil
}

func (r *SettingsRepo) All() ([]*model.Setting, error) {
	var rows []*model.Setting
	// 必须 Asc("key")：SeedDefaults 按 map 顺序插入，不点名则每次启动行序都不一样
	// （实测 30 个新库出 5 种顺序），前端设置页会拿到随机列表。
	if err := r.engine.Asc("key").Find(&rows); err != nil {
		return nil, apperr.New(apperr.DBInitFailed, err.Error())
	}
	return rows, nil
}
