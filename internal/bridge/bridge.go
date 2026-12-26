// Package bridge lets this module's other packages reach what package
// mitsuami keeps to itself. mitsuami fills it as it's initialised.
package bridge

import "github.com/Roboport-Tecnologia/gomitsuami/mimi"

// Check panics with mitsuami's error for a refused call.
var Check func(result mimi.Result, function string)

// MenuItemID finds the id of a menu's item by its title: a node's menu, or with
// no node the menu bar's or the tray's. A sidebar's item's menu is found by the
// item's title too.
var MenuItemID func(node mimi.Node, target mimi.MenuTarget, item, title string) (id uint32, found bool)
