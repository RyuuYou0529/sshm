package tui

// view_hosts.go implements ModuleHosts:
// - Left pane: group navigation (All, ungrouped, user groups)
// - Right pane: host list (browse mode by default) + detail panel
// - Key actions: Enter (ssh), Space (toggle active), t (toggle type),
//   k (select local key), g (assign group), a/e/d (add/edit/delete), / (filter)
