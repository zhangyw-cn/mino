package config

func SetLoadGap(fn func()) { loadGap = fn }

func SetApplyLocked(fn func()) { applyLocked = fn }
