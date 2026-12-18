package tui

// view_sync.go implements ModuleSync:
// - Export flow: preview type=sync hosts and write portable JSON bundle
// - Import flow: step 1 multi-select hosts -> step 2 per-item duplicate-IP
//   conflict review (overwrite / skip / keep both with new alias)
