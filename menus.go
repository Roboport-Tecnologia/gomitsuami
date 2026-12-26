package mitsuami

import (
	"slices"

	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// Shortcut is a key with modifiers: Shortcut{Character: 's', Modifiers:
// ShortcutModifierPrimary} is Command-S on macOS and Control-S elsewhere.
type Shortcut struct {
	Key       Key  // KeyCharacter, the zero Key, is Character's.
	Character rune // For KeyFunction, the key's number.
	Modifiers ShortcutModifierFlags
}

// FunctionKey is a function key: FunctionKey(2, 0) is F2.
func FunctionKey(number int, modifiers ShortcutModifierFlags) Shortcut {
	return Shortcut{KeyFunction, rune(number), modifiers}
}

func (s Shortcut) c() mimi.Shortcut {
	return mimi.Shortcut{
		Key: mimi.Key(s.Key), Character: uint32(s.Character),
		Modifiers: mimi.ShortcutModifierFlags(s.Modifiers),
	}
}

func (n *NodeBase) keys() []Shortcut {
	keys := twoCall("mimiGetKeys", func(capacity uint32, count *uint32, p *mimi.Shortcut) mimi.Result {
		return mimi.GetKeys(n.handle, capacity, count, p)
	})
	out := make([]Shortcut, len(keys))
	for i, k := range keys {
		out[i] = Shortcut{Key(k.Key), rune(k.Character), ShortcutModifierFlags(k.Modifiers)}
	}
	return out
}

func (n *NodeBase) setKeys(keys []Shortcut) {
	list := make([]mimi.Shortcut, len(keys))
	for i, k := range keys {
		list[i] = k.c()
	}
	check(mimi.SetKeys(n.handle, uint32(len(list)), pointer(list)), "mimiSetKeys")
}

// MenuEntry is what a menu holds: a [MenuItem], a [Submenu] or a
// [MenuSeparator].
type MenuEntry interface{ entry() }

// MenuItem is an item: choosing it calls Action.
type MenuItem struct {
	Title    string
	Action   func()
	Shortcut Shortcut  // The zero one is none.
	Check    MenuCheck // Its mark.
	Role     MenuRole  // An item every app has, in a menu bar.
	Disabled bool
	Hidden   bool // Left out of the menu.

	// Update, if there's one, changes the item to how it is now. It's called on
	// a copy of it each time the menu is read: see [RefreshMenus].
	Update func(*MenuItem)
}

// Submenu is a menu in a menu.
type Submenu struct {
	Title  string
	Items  []MenuEntry
	Hidden bool

	// Update, if there's one, changes the submenu to how it is now, as
	// [MenuItem.Update] does an item: a menu of recent files sets Items.
	Update func(*Submenu)
}

// MenuSeparator is a line between groups of items.
type MenuSeparator struct{}

func (MenuItem) entry()      {}
func (Submenu) entry()       {}
func (MenuSeparator) entry() {}

// Checked is the mark of a checkbox item that's on, or off.
func Checked(on bool) MenuCheck {
	if on {
		return MenuCheckCheckboxOn
	}
	return MenuCheckCheckboxOff
}

// Radio is the mark of one of a group of items, chosen or not.
func Radio(on bool) MenuCheck {
	if on {
		return MenuCheckRadioOn
	}
	return MenuCheckRadioOff
}

// menuRow is an entry as it's sent, to compare with what was.
type menuRow struct {
	kind     MenuItemKind
	title    string
	check    MenuCheck
	role     MenuRole
	shortcut Shortcut
	disabled bool
}

// menu is one that was set: its entries, in groups (a sidebar has one for each
// of its items; other menus have one), and what was sent of them.
type menu struct {
	groups  [][]MenuEntry
	live    bool // Something in it has an Update.
	sent    []menuRow
	first   uint32   // The first item's id: 0 is 1.
	actions []func() // By id, from the first.
	send    func()   // Sends it again.
}

// menus is a node's menus, or the app's own.
type menus struct {
	set      map[MenuTarget]*menu
	builders map[MenuTarget]func() []MenuEntry
}

func (m *menus) put(target MenuTarget, one *menu) {
	if m.set == nil {
		m.set = map[MenuTarget]*menu{}
	}
	delete(current.live, m.set[target])
	m.set[target] = one
	if one.live && current.live != nil {
		current.live[one] = struct{}{}
	}
}

// forget stops following a gone node's menus.
func (m *menus) forget() {
	if m != nil {
		for _, one := range m.set {
			delete(current.live, one)
		}
	}
}

func (m *menus) choose(target MenuTarget, id uint32) {
	one := m.set[target]
	if one == nil {
		return
	}
	index := int64(id) - int64(max(one.first, 1))
	if index < 0 || index >= int64(len(one.actions)) {
		return
	}
	if action := one.actions[index]; action != nil {
		action()
	}
}

// readMenu flattens a group's entries as they are now, after rows and actions
// of others.
func readMenu(entries []MenuEntry, rows []menuRow, actions []func()) ([]menuRow, []func()) {
	for _, entry := range entries {
		switch e := entry.(type) {
		case MenuSeparator:
			rows = append(rows, menuRow{kind: MenuItemKindSeparator})
		case Submenu:
			if e.Update != nil {
				e.Update(&e)
			}
			if e.Hidden {
				continue
			}
			rows = append(rows, menuRow{kind: MenuItemKindSubmenuBegin, title: e.Title})
			rows, actions = readMenu(e.Items, rows, actions)
			rows = append(rows, menuRow{kind: MenuItemKindSubmenuEnd})
		case MenuItem:
			if e.Update != nil {
				e.Update(&e)
			}
			if e.Hidden {
				continue
			}
			rows = append(rows, menuRow{MenuItemKindItem, e.Title, e.Check, e.Role, e.Shortcut, e.Disabled})
			actions = append(actions, e.Action) // Its id is how many there are.
		default:
			panic("mitsuami: a nil menu entry")
		}
	}
	return rows, actions
}

func live(entries []MenuEntry) bool {
	return slices.ContainsFunc(entries, func(entry MenuEntry) bool {
		switch e := entry.(type) {
		case MenuItem:
			return e.Update != nil
		case Submenu:
			return e.Update != nil || live(e.Items)
		}
		return false
	})
}

// newMenu reads entries, in groups. Each group's rows are given too.
func newMenu(groups [][]MenuEntry) (*menu, [][]menuRow) {
	m := &menu{groups: groups, live: slices.ContainsFunc(groups, live)}
	var parts [][]menuRow
	for _, entries := range groups {
		start := len(m.sent)
		m.sent, m.actions = readMenu(entries, m.sent, m.actions)
		parts = append(parts, m.sent[start:len(m.sent):len(m.sent)])
	}
	return m, parts
}

// menuItemsC is rows as C has them, their ids from first.
func menuItemsC(c *mimi.Arena, rows []menuRow, first uint32) (items *mimi.MenuItem, next uint32) {
	out := make([]mimi.MenuItem, len(rows))
	for i, r := range rows {
		out[i] = mimi.MenuItem{
			Type: mimi.TypeMenuItem, Title: optional(c, r.title), Kind: mimi.MenuItemKind(r.kind),
			Check: mimi.MenuCheck(r.check), Role: mimi.MenuRole(r.role), Shortcut: r.shortcut.c(),
			Disabled: mimi.FromBool(r.disabled),
		}
		if r.kind == MenuItemKindItem {
			out[i].Id = first
			first++
		}
	}
	return mimi.Array(c, out), first
}

// RefreshMenus reads every menu that has an Update in it again, and sends those
// that changed. It runs by itself after each turn that had an event (a click, typing, a timer, a
// posted function), so call it only for a change made elsewhere.
func RefreshMenus() {
	verify()
	for one := range current.live {
		var rows []menuRow
		for _, entries := range one.groups {
			rows, _ = readMenu(entries, rows, nil)
		}
		if !slices.Equal(rows, one.sent) {
			one.send() // It's put again, in this one's place.
		}
	}
}

func (n *NodeBase) ownMenus() *menus {
	if n.menus == nil {
		n.menus = &menus{}
	}
	return n.menus
}

func (n *NodeBase) setMenu(target MenuTarget, entries []MenuEntry) {
	var c mimi.Arena
	defer c.Free()
	m, _ := newMenu([][]MenuEntry{entries})
	m.send = func() { n.setMenu(target, entries) }
	items, _ := menuItemsC(&c, m.sent, 1)
	check(mimi.SetMenu(n.handle, mimi.MenuTarget(target), uint32(len(m.sent)), items), "mimiSetMenu")
	n.ownMenus().put(target, m)
}

func (n *NodeBase) buildMenu(target MenuTarget, builds mimi.BoolProperty, build func() []MenuEntry) {
	check(mimi.SetBoolProperty(n.handle, builds, mimi.FromBool(build != nil)), "mimiSetBoolProperty")
	m := n.ownMenus()
	if m.builders == nil {
		m.builders = map[MenuTarget]func() []MenuEntry{}
	}
	m.builders[target] = build
}

// menuOpening answers a menu built as it opens: what's set now is what shows.
func (n *NodeBase) menuOpening(target MenuTarget) {
	if n.menus == nil || n.menus.builders[target] == nil {
		return
	}
	n.setMenu(target, n.menus.builders[target]())
	delete(current.live, n.menus.set[target]) // It's read again as it opens.
}

// SetMenuBar sets the app's menu bar: macOS's, at the top of the screen, and
// elsewhere every window's that has none of its own. Its menus are the entries,
// each a [Submenu].
func SetMenuBar(entries ...MenuEntry) {
	verify()
	current.menus.put(MenuTargetMenuBar, sendMenuBar(0, 1, entries, func() { SetMenuBar(entries...) }))
}

// SetMenuBar gives the window menus of its own, in the app's place.
func (n *Window) SetMenuBar(entries ...MenuEntry) {
	// Its items' ids are its own, as the app's bar's show beside them. They stay
	// as the menus are sent again.
	var first uint32
	if before := n.ownMenus().set[MenuTargetMenuBar]; before != nil {
		first = before.first
	} else {
		current.bars++
		first = current.bars<<16 + 1
	}
	n.menus.put(MenuTargetMenuBar, sendMenuBar(n.handle, first, entries, func() { n.SetMenuBar(entries...) }))
}

func sendMenuBar(window mimi.Node, first uint32, entries []MenuEntry, again func()) *menu {
	var c mimi.Arena
	defer c.Free()
	m, _ := newMenu([][]MenuEntry{entries})
	m.send, m.first = again, first
	items, _ := menuItemsC(&c, m.sent, first)
	check(mimi.SetMenuBar(verify(), window, uint32(len(m.sent)), items), "mimiSetMenuBar")
	return m
}

// ── The tray ────────────────────────────────────────────────────────────────

// Tray is the app's tray icon: a status item on macOS, an icon in the
// notification area elsewhere. Its icon is one of the theme's by name, an image
// file, or an image's bytes (a PNG everywhere).
type Tray struct {
	Title        string
	IconName     string
	IconFile     string
	IconData     []byte
	DarkIconFile string // For a dark panel, where the platform asks for one.
	DarkIconData []byte
	Tooltip      string
	Menu         []MenuEntry
}

// SetTray shows the app's tray icon, or changes it.
func SetTray(tray Tray) {
	mustNotNUL("SetTray", tray.IconFile, tray.DarkIconFile)
	instance := verify()
	var c mimi.Arena
	defer c.Free()
	m, _ := newMenu([][]MenuEntry{tray.Menu})
	m.send = func() { SetTray(tray) }
	items, _ := menuItemsC(&c, m.sent, 1)
	check(mimi.SetTray(instance, &mimi.TrayInfo{
		Type: mimi.TypeTrayInfo, Title: optional(&c, tray.Title),
		IconName: optional(&c, tray.IconName), IconFile: optional(&c, tray.IconFile),
		Tooltip: optional(&c, tray.Tooltip), ItemCount: uint32(len(m.sent)), Items: items,
		IconDataSize: uint32(len(tray.IconData)), IconData: mimi.Array(&c, tray.IconData),
		DarkIconFile:     optional(&c, tray.DarkIconFile),
		DarkIconDataSize: uint32(len(tray.DarkIconData)), DarkIconData: mimi.Array(&c, tray.DarkIconData),
	}), "mimiSetTray")
	current.menus.put(MenuTargetTray, m)
}

// RemoveTray takes the tray icon away.
func RemoveTray() {
	check(mimi.RemoveTray(verify()), "mimiRemoveTray")
	delete(current.live, current.menus.set[MenuTargetTray])
	delete(current.menus.set, MenuTargetTray)
}

// TrayShown says whether the tray icon shows: a desktop may have no place for
// one.
func TrayShown() bool {
	var shown mimi.Bool32
	check(mimi.GetTrayShown(verify(), &shown), "mimiGetTrayShown")
	return shown.Bool()
}

// ── A sidebar's sections ────────────────────────────────────────────────────

// SidebarSection is some of a sidebar's items, under a title.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarItem is one of a sidebar's items.
type SidebarItem struct {
	Title    string
	Icon     string      // By name, from the platform's own set.
	Subtitle string      // A second line.
	Menu     []MenuEntry // Its context menu.
}

// Sections is its items, in sections, as SetSections gave them.
func (n *Sidebar) Sections() []SidebarSection { return n.sections }

func (n *NodeBase) setSections(sections []SidebarSection) {
	var c mimi.Arena
	defer c.Free()
	var groups [][]MenuEntry
	for _, section := range sections {
		for _, item := range section.Items {
			groups = append(groups, item.Menu)
		}
	}
	m, parts := newMenu(groups)
	m.send = func() { n.setSections(sections) }
	id := uint32(1) // Unique across the items' menus.
	list := make([]mimi.SidebarSection, len(sections))
	for i, section := range sections {
		items := make([]mimi.SidebarItem, len(section.Items))
		for j, item := range section.Items {
			rows := parts[0]
			parts = parts[1:]
			items[j] = mimi.SidebarItem{
				Type: mimi.TypeSidebarItem, Title: optional(&c, item.Title),
				Icon: optional(&c, item.Icon), Subtitle: optional(&c, item.Subtitle),
				MenuItemCount: uint32(len(rows)),
			}
			items[j].MenuItems, id = menuItemsC(&c, rows, id)
		}
		list[i] = mimi.SidebarSection{
			Type: mimi.TypeSidebarSection, Title: optional(&c, section.Title),
			ItemCount: uint32(len(items)), Items: mimi.Array(&c, items),
		}
	}
	check(mimi.SetSidebarSections(n.handle, uint32(len(list)), mimi.Array(&c, list)), "mimiSetSidebarSections")
	n.sections = sections
	n.ownMenus().put(MenuTargetSidebarItem, m)
}

// menuItemID is bridge.MenuItemID.
func menuItemID(node mimi.Node, target mimi.MenuTarget, item, title string) (uint32, bool) {
	owners := []*menus{&current.menus}
	if n := current.nodes[node]; n != nil {
		owners = []*menus{n.menus}
	} else {
		for _, n := range current.nodes {
			owners = append(owners, n.menus)
		}
	}
	for _, owner := range owners {
		if owner == nil {
			continue
		}
		if build := owner.builders[MenuTarget(target)]; build != nil {
			if id, ok := itemID([][]MenuEntry{build()}, nil, "", title); ok {
				return id, true
			}
		} else if m := owner.set[MenuTarget(target)]; m != nil {
			var names []string
			if n := current.nodes[node]; n != nil && MenuTarget(target) == MenuTargetSidebarItem {
				for _, section := range n.sections {
					for _, item := range section.Items {
						names = append(names, item.Title)
					}
				}
			}
			if id, ok := itemID(m.groups, names, item, title); ok {
				return id + max(m.first, 1) - 1, true
			}
		}
	}
	return 0, false
}

func itemID(groups [][]MenuEntry, names []string, name, title string) (uint32, bool) {
	id := uint32(0)
	for i, entries := range groups {
		rows, _ := readMenu(entries, nil, nil)
		for _, r := range rows {
			if r.kind != MenuItemKindItem {
				continue
			}
			id++
			if r.title == title && (names == nil || names[i] == name) {
				return id, true
			}
		}
	}
	return 0, false
}
