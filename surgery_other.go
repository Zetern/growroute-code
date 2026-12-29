//go:build !windows

package main

import "growroute/core"

func newSurgeryTool() core.SurgeryTool { return nil }
