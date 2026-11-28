package service

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"mytodo/internal/model"
)

const menuSettingKey = "context_menu_v1"

type MenuMembershipAction struct {
	ID      string `json:"id"`
	Target  string `json:"target"`
	Mode    string `json:"mode"`
	Label   string `json:"label,omitempty"`
	Order   int    `json:"order"`
	Enabled bool   `json:"enabled"`
}

type MenuMoveRule struct {
	ID      string   `json:"id"`
	Source  string   `json:"source"`
	Targets []string `json:"targets"`
	Show    bool     `json:"show"`
	Order   int      `json:"order"`
}

type MenuConfig struct {
	Version           int                    `json:"version"`
	ShowMove          bool                   `json:"show_move"`
	ShowFlow          bool                   `json:"show_flow"`
	MembershipActions []MenuMembershipAction `json:"membership_actions"`
	MoveRules         []MenuMoveRule         `json:"move_rules"`
}

type MenuConfigView struct {
	Definition *MenuConfig       `json:"definition"`
	Groups     []FlowGroupOption `json:"groups"`
}

func (s *Service) defaultMenuConfig(groups []model.TaskGroup) *MenuConfig {
	cfg := &MenuConfig{Version: 1, ShowMove: true, ShowFlow: true, MoveRules: []MenuMoveRule{}}
	for _, g := range groups {
		role := parseConfig(g.Config).Role
		if role != "myday" && role != "important" {
			continue
		}
		order := 10
		if role == "important" {
			order = 20
		}
		cfg.MembershipActions = append(cfg.MembershipActions, MenuMembershipAction{
			ID: role, Target: g.Name, Mode: "toggle", Label: g.Name, Order: order, Enabled: true,
		})
	}
	sort.Slice(cfg.MembershipActions, func(i, j int) bool { return cfg.MembershipActions[i].Order < cfg.MembershipActions[j].Order })
	return cfg
}

func (s *Service) loadMenuConfig() (*MenuConfig, bool, error) {
	var setting model.AppSetting
	res := s.repo.DB().Limit(1).Find(&setting, "key = ?", menuSettingKey)
	if res.Error != nil {
		return nil, false, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, false, nil
	}
	var cfg MenuConfig
	if err := json.Unmarshal([]byte(setting.Value), &cfg); err != nil {
		return nil, false, err
	}
	return &cfg, true, nil
}

func (s *Service) ensureMenuConfig(groups []model.TaskGroup) (*MenuConfig, error) {
	cfg, ok, err := s.loadMenuConfig()
	if err != nil {
		return nil, err
	}
	if ok && cfg != nil {
		return cfg, nil
	}
	cfg = s.defaultMenuConfig(groups)
	b, _ := json.Marshal(cfg)
	setting := model.AppSetting{Key: menuSettingKey, Value: string(b), UpdatedAt: s.now()}
	if err := s.repo.DB().Save(&setting).Error; err != nil {
		return nil, err
	}
	return cfg, nil
}

func (s *Service) menuGroups(groups []model.TaskGroup) []FlowGroupOption {
	opts := make([]FlowGroupOption, 0, len(groups))
	for _, g := range groups {
		opts = append(opts, FlowGroupOption{ID: g.ID, Name: g.Name, Role: parseConfig(g.Config).Role})
	}
	sort.Slice(opts, func(i, j int) bool { return opts[i].Name < opts[j].Name })
	return opts
}

func (s *Service) GetMenuConfig() (*MenuConfigView, error) {
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, err
	}
	cfg, err := s.ensureMenuConfig(groups)
	if err != nil {
		return nil, err
	}
	return &MenuConfigView{Definition: cfg, Groups: s.menuGroups(groups)}, nil
}

func (s *Service) resolveMenuGroup(ref string, groups []model.TaskGroup) (*model.TaskGroup, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, errBad("INVALID_MENU", "Group cannot be empty")
	}
	for i := range groups {
		if groups[i].ID == ref {
			return &groups[i], nil
		}
	}
	matches := []model.TaskGroup{}
	for _, g := range groups {
		if g.Name == ref {
			matches = append(matches, g)
		}
	}
	if len(matches) == 1 {
		return &matches[0], nil
	}
	if len(matches) > 1 {
		return nil, errBad("AMBIGUOUS_GROUP", fmt.Sprintf("Duplicate group name %q", ref))
	}
	return nil, errBad("UNKNOWN_GROUP", fmt.Sprintf("Group %q not found", ref))
}

func (s *Service) normalizeMenuConfig(in *MenuConfig, groups []model.TaskGroup) (*MenuConfig, *AppError) {
	if in == nil {
		return nil, errBad("INVALID_MENU", "Missing context menu configuration")
	}
	if in.Version != 0 && in.Version != 1 {
		return nil, errBad("INVALID_MENU", "version must be 1")
	}
	out := &MenuConfig{Version: 1, ShowMove: in.ShowMove, ShowFlow: in.ShowFlow, MembershipActions: []MenuMembershipAction{}, MoveRules: []MenuMoveRule{}}
	seenActions := map[string]bool{}
	for i, a := range in.MembershipActions {
		target, err := s.resolveMenuGroup(a.Target, groups)
		if err != nil {
			return nil, asAppError(err)
		}
		mode := strings.TrimSpace(a.Mode)
		if mode == "" {
			mode = "toggle"
		}
		if mode != "toggle" && mode != "add" && mode != "remove" {
			return nil, errBad("INVALID_MENU", "Membership action mode must be toggle, add, or remove")
		}
		id := strings.TrimSpace(a.ID)
		if id == "" {
			id = fmt.Sprintf("membership-%d", i+1)
		}
		if seenActions[id] {
			return nil, errBad("INVALID_MENU", fmt.Sprintf("Duplicate action ID %q", id))
		}
		seenActions[id] = true
		label := strings.TrimSpace(a.Label)
		if label == "" {
			label = target.Name
		}
		out.MembershipActions = append(out.MembershipActions, MenuMembershipAction{
			ID: id, Target: target.Name, Mode: mode, Label: label, Order: a.Order, Enabled: a.Enabled,
		})
	}
	seenRules := map[string]bool{}
	for i, r := range in.MoveRules {
		source, err := s.resolveMenuGroup(r.Source, groups)
		if err != nil {
			return nil, asAppError(err)
		}
		id := strings.TrimSpace(r.ID)
		if id == "" {
			id = fmt.Sprintf("move-%d", i+1)
		}
		if seenRules[id] {
			return nil, errBad("INVALID_MENU", fmt.Sprintf("Duplicate move rule ID %q", id))
		}
		seenRules[id] = true
		targets := []string{}
		seenTargets := map[string]bool{}
		for _, tr := range r.Targets {
			target, err := s.resolveMenuGroup(tr, groups)
			if err != nil {
				return nil, asAppError(err)
			}
			if target.ID == source.ID || seenTargets[target.ID] {
				continue
			}
			seenTargets[target.ID] = true
			targets = append(targets, target.Name)
		}
		if len(targets) == 0 {
			return nil, errBad("INVALID_MENU", fmt.Sprintf("Move rule %q requires at least one target group", id))
		}
		out.MoveRules = append(out.MoveRules, MenuMoveRule{
			ID: id, Source: source.Name, Targets: targets, Show: r.Show, Order: r.Order,
		})
	}
	sort.Slice(out.MembershipActions, func(i, j int) bool { return out.MembershipActions[i].Order < out.MembershipActions[j].Order })
	sort.Slice(out.MoveRules, func(i, j int) bool { return out.MoveRules[i].Order < out.MoveRules[j].Order })
	return out, nil
}

func (s *Service) SaveMenuConfig(in *MenuConfig) (*MenuConfigView, error) {
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, err
	}
	cfg, appErr := s.normalizeMenuConfig(in, groups)
	if appErr != nil {
		return nil, appErr
	}
	b, _ := json.Marshal(cfg)
	if err := s.repo.DB().Save(&model.AppSetting{Key: menuSettingKey, Value: string(b), UpdatedAt: s.now()}).Error; err != nil {
		return nil, err
	}
	return s.GetMenuConfig()
}

func (s *Service) renameMenuGroup(oldName, newName string) error {
	cfg, ok, err := s.loadMenuConfig()
	if err != nil || !ok {
		return err
	}
	changed := false
	for i := range cfg.MembershipActions {
		if cfg.MembershipActions[i].Target == oldName {
			cfg.MembershipActions[i].Target = newName
			changed = true
		}
	}
	for i := range cfg.MoveRules {
		if cfg.MoveRules[i].Source == oldName {
			cfg.MoveRules[i].Source = newName
			changed = true
		}
		for j := range cfg.MoveRules[i].Targets {
			if cfg.MoveRules[i].Targets[j] == oldName {
				cfg.MoveRules[i].Targets[j] = newName
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	b, _ := json.Marshal(cfg)
	return s.repo.DB().Save(&model.AppSetting{Key: menuSettingKey, Value: string(b), UpdatedAt: s.now()}).Error
}

func (s *Service) removeGroupFromMenu(name string) error {
	cfg, ok, err := s.loadMenuConfig()
	if err != nil || !ok {
		return err
	}
	changed := false
	actions := cfg.MembershipActions[:0]
	for _, a := range cfg.MembershipActions {
		if a.Target == name {
			changed = true
			continue
		}
		actions = append(actions, a)
	}
	cfg.MembershipActions = actions
	rules := cfg.MoveRules[:0]
	for _, r := range cfg.MoveRules {
		if r.Source == name {
			changed = true
			continue
		}
		targets := r.Targets[:0]
		for _, t := range r.Targets {
			if t == name {
				changed = true
				continue
			}
			targets = append(targets, t)
		}
		r.Targets = targets
		if len(r.Targets) == 0 {
			changed = true
			continue
		}
		rules = append(rules, r)
	}
	cfg.MoveRules = rules
	if !changed {
		return nil
	}
	b, _ := json.Marshal(cfg)
	return s.repo.DB().Save(&model.AppSetting{Key: menuSettingKey, Value: string(b), UpdatedAt: s.now()}).Error
}
