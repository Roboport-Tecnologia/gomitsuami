package mitsuami

import (
	"unsafe"

	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// rowsView is what a list, a table or a tree does with its rows' events.
type rowsView interface {
	rowEvent(event *mimi.EventDataBaseHeader)
}

// RowItems is what lists, tables and trees share: their items, each with a row
// while it's there. The app's items are of type T, and one is the same as
// another by the view's Key.
type RowItems[T any] struct {
	base *NodeBase
	key  func(T) any
	rows map[any]mimi.RowKey
	item map[mimi.RowKey]T
	next mimi.RowKey
	// A view's own events: a table's sort, a tree's opening.
	more func(event *mimi.EventDataBaseHeader)

	selectionChanged signal[[]T]
	activated        signal[T]
	moved            signal[RowsMoved[T]]
}

// RowsMoved is rows the user dragged within their view.
type RowsMoved[T any] struct {
	Items  []T
	Drop   RowDrop
	Target T    // What they were dropped before or onto.
	AtEnd  bool // They were dropped at the end: there's no Target.
}

func (r *RowItems[T]) init(base *NodeBase, key func(T) any) {
	if key == nil {
		key = func(item T) any { return item }
	}
	r.base, r.key = base, key
	r.rows, r.item = map[any]mimi.RowKey{}, map[mimi.RowKey]T{}
	base.rows = r
}

// row gives an item's row key, a new one if it has none. The newest value for
// the same item is the one the view gives.
func (r *RowItems[T]) row(item T) mimi.RowKey {
	identity := r.key(item)
	row, ok := r.rows[identity]
	if !ok {
		r.next++ // From 1: 0 is no row, a drop at the end's target.
		row = r.next
		r.rows[identity] = row
	}
	r.item[row] = item
	return row
}

func (r *RowItems[T]) rowsOf(items []T) []mimi.RowKey {
	rows := make([]mimi.RowKey, len(items))
	seen := make(map[mimi.RowKey]struct{}, len(items))
	for i, item := range items {
		rows[i] = r.row(item)
		seen[rows[i]] = struct{}{}
	}
	if len(seen) != len(rows) {
		panic("mitsuami: two items are the same row: give the view a Key")
	}
	return rows
}

func (r *RowItems[T]) itemsOf(rows []mimi.RowKey) []T {
	out := make([]T, 0, len(rows))
	for _, row := range rows {
		if item, ok := r.item[row]; ok {
			out = append(out, item)
		}
	}
	return out
}

func (r *RowItems[T]) keepOnly(kept map[mimi.RowKey]struct{}) {
	for identity, row := range r.rows {
		if _, ok := kept[row]; !ok {
			delete(r.rows, identity)
			delete(r.item, row)
		}
	}
}

func (r *RowItems[T]) forget(rows []mimi.RowKey) {
	for _, row := range rows {
		if item, ok := r.item[row]; ok {
			delete(r.rows, r.key(item))
			delete(r.item, row)
		}
	}
}

// Selected is the items selected now, by the user or the app.
func (r *RowItems[T]) Selected() []T {
	return r.itemsOf(twoCall("mimiGetRowSelection", func(capacity uint32, count *uint32, p *mimi.RowKey) mimi.Result {
		return mimi.GetRowSelection(r.base.handle, capacity, count, p)
	}))
}

// present is the rows of items that are in the view.
func (r *RowItems[T]) present(items []T) []mimi.RowKey {
	rows := make([]mimi.RowKey, len(items))
	for i, item := range items {
		row, ok := r.rows[r.key(item)]
		if !ok {
			panic("mitsuami: an item that isn't in the view")
		}
		rows[i] = row
	}
	return rows
}

// SetSelected selects these items, and no others.
func (r *RowItems[T]) SetSelected(items ...T) {
	rows := r.present(items)
	check(mimi.SetRowSelection(r.base.handle, uint32(len(rows)), pointer(rows)), "mimiSetRowSelection")
}

// ScrollToItem scrolls just enough to show an item's row.
func (r *RowItems[T]) ScrollToItem(item T) {
	check(mimi.ScrollToRow(r.base.handle, r.present([]T{item})[0]), "mimiScrollToRow")
}

// RowFile is the file or folder that dragging an item's row out carries.
type RowFile[T any] struct {
	Item T
	Path string
}

// SetRowFiles says what dragging rows out of the app carries.
func (r *RowItems[T]) SetRowFiles(files ...RowFile[T]) {
	var c mimi.Arena
	defer c.Free()
	items, paths := make([]T, len(files)), make([]string, len(files))
	for i, f := range files {
		items[i], paths[i] = f.Item, f.Path
	}
	mustNotNUL("SetRowFiles", paths...)
	rows := r.present(items)
	check(mimi.SetRowFiles(r.base.handle, uint32(len(rows)), pointer(rows), c.Strings(paths)), "mimiSetRowFiles")
}

// OnSelectionChanged hears the user change which items are selected: those
// selected now. It gives what takes the handler away.
func (r *RowItems[T]) OnSelectionChanged(handler func(selected []T)) (remove func()) {
	return r.selectionChanged.add(handler)
}

// OnActivated hears the user activate an item: a double click, or Return. It
// gives what takes the handler away.
func (r *RowItems[T]) OnActivated(handler func(item T)) (remove func()) {
	return r.activated.add(handler)
}

// OnMoved hears the user drag items to another place in the view, which its Move
// flags allow. Their order is the app's to change. It gives what takes the
// handler away.
func (r *RowItems[T]) OnMoved(handler func(RowsMoved[T])) (remove func()) {
	return r.moved.add(handler)
}

func (r *RowItems[T]) rowEvent(event *mimi.EventDataBaseHeader) {
	switch event.Type {
	case mimi.TypeEventDataRowSelectionChanged:
		e := (*mimi.EventDataRowSelectionChanged)(unsafe.Pointer(event))
		r.selectionChanged.emit(r.itemsOf(unsafe.Slice(e.Rows, e.RowCount)))
	case mimi.TypeEventDataRowActivated:
		e := (*mimi.EventDataRowActivated)(unsafe.Pointer(event))
		if item, ok := r.item[e.Row]; ok {
			r.activated.emit(item)
		}
	case mimi.TypeEventDataRowsMoved:
		e := (*mimi.EventDataRowsMoved)(unsafe.Pointer(event))
		moved := RowsMoved[T]{Items: r.itemsOf(unsafe.Slice(e.Rows, e.RowCount)), Drop: RowDrop(e.Drop)}
		target, ok := r.item[e.TargetRow]
		moved.Target, moved.AtEnd = target, !ok
		r.moved.emit(moved)
	default:
		if r.more != nil {
			r.more(event)
		}
	}
}

// build puts an item's row in the container the platform made for it.
func (r *RowItems[T]) build(container mimi.Node, row mimi.RowKey, build func(T) Node) {
	guarded(func() {
		item, ok := r.item[row]
		if !ok {
			return
		}
		if node := build(item); node != nil {
			Adopt(container).Base().addChildren([]Node{node})
		}
	})
}

// callback keeps a view's build callback while the view lives.
func (n *NodeBase) callback(self Node, kind mimi.NodeKind, function string, f any,
	create func(data uintptr, handle *mimi.Node) mimi.Result,
) {
	data := mimi.NewUserData(f)
	var handle mimi.Node
	result := create(uintptr(data), &handle)
	if result.Failed() {
		data.Delete()
	}
	check(result, function)
	current.listeners[data] = struct{}{}
	n.made(self, kind, handle)
	n.OnDestroyed(func() { unlisten(data) })
}

// ── Lists and tables ────────────────────────────────────────────────────────

// OrderedItems is a list's or a table's items, in order.
type OrderedItems[T any] struct {
	RowItems[T]
	order []mimi.RowKey
}

// Items is its items, in order.
func (o *OrderedItems[T]) Items() []T { return o.itemsOf(o.order) }

// SetItems gives it its items. The rows of those that stay keep their nodes.
func (o *OrderedItems[T]) SetItems(items ...T) {
	rows := o.rowsOf(items)
	check(mimi.SetRows(o.base.handle, uint32(len(rows)), pointer(rows)), "mimiSetRows")
	o.order = rows
	kept := make(map[mimi.RowKey]struct{}, len(rows))
	for _, row := range rows {
		kept[row] = struct{}{}
	}
	o.keepOnly(kept)
}

// InsertItems puts items before the one at an index. Only they go to the
// platform, as when a log or a chat grows.
func (o *OrderedItems[T]) InsertItems(index int, items ...T) {
	if len(items) == 0 {
		return
	}
	for _, item := range items {
		if _, there := o.rows[o.key(item)]; there {
			panic("mitsuami: an item inserted is in the view already")
		}
	}
	_ = o.order[index:] // Out of range, before anything changes.
	rows := o.rowsOf(items)
	check(mimi.InsertRows(o.base.handle, uint32(index), uint32(len(rows)), pointer(rows)), "mimiInsertRows")
	o.order = append(o.order[:index:index], append(rows, o.order[index:]...)...)
}

// AppendItems puts items after the last.
func (o *OrderedItems[T]) AppendItems(items ...T) {
	if len(items) == 0 {
		return
	}
	for _, item := range items {
		if _, there := o.rows[o.key(item)]; there {
			panic("mitsuami: an item appended is in the view already")
		}
	}
	rows := o.rowsOf(items)
	check(mimi.InsertRows(o.base.handle, uint32(len(o.order)), uint32(len(rows)), pointer(rows)), "mimiInsertRows")
	o.order = append(o.order, rows...)
}

// RemoveItems takes items out, with their rows.
func (o *OrderedItems[T]) RemoveItems(items ...T) {
	rows := o.present(items)
	if len(rows) == 0 {
		return
	}
	check(mimi.RemoveRows(o.base.handle, uint32(len(rows)), pointer(rows)), "mimiRemoveRows")
	gone := make(map[mimi.RowKey]struct{}, len(rows))
	for _, row := range rows {
		gone[row] = struct{}{}
	}
	kept := o.order[:0]
	for _, row := range o.order {
		if _, ok := gone[row]; !ok {
			kept = append(kept, row)
		}
	}
	o.order = kept
	o.forget(rows)
}

// ListOptions is how a list is made.
type ListOptions[T any] struct {
	// Build makes an item's row, as the platform shows it. It may make nodes and
	// set them up, and no more. Nodes go as their row scrolls away.
	Build func(item T) Node
	// Key says which item it is: items with equal keys are the same one, whose
	// row stays when SetItems gives it again. Without it an item is its own key,
	// so T must be comparable.
	Key func(item T) any

	EstimatedRowHeight float64 // In points; 0: the platform's guess.
	Move               RowMoveFlags
	Flags              RowsCreateFlags
}

// ListView is the platform's own list: it scrolls, recycles and draws its rows.
type ListView[T any] struct {
	ListViewBase
	OrderedItems[T]
}

// NewListView makes a list.
func NewListView[T any](options ListOptions[T], items ...T) *ListView[T] {
	instance := verify()
	n := &ListView[T]{}
	n.OrderedItems.init(n.Base(), options.Key)
	n.callback(n, mimi.NodeKindList, "mimiCreateList",
		mimi.BuildRowCallback(func(_, row mimi.Node, key mimi.RowKey) { n.build(row, key, options.Build) }),
		func(data uintptr, handle *mimi.Node) mimi.Result {
			return mimi.CreateList(instance, &mimi.ListCreateInfo{
				Type: mimi.TypeListCreateInfo, UserData: data, MoveFlags: mimi.RowMoveFlags(options.Move),
				Flags: mimi.RowsCreateFlags(options.Flags), EstimatedRowHeight: float32(options.EstimatedRowHeight),
				PfnBuildRow: mimi.CallBuildRowCallback,
			}, handle)
		})
	n.SetItems(items...)
	return n
}

// TableColumn is a table's column.
type TableColumn struct {
	Title string
	Width float64 // To start with, in points; 0: as the platform makes it.
	Flags TableColumnFlags
}

// TableOptions is how a table is made.
type TableOptions[T any] struct {
	Columns []TableColumn
	// Build makes an item's cell in a column, by index, as [ListOptions.Build]
	// does a row.
	Build func(item T, column int) Node
	Key   func(item T) any // As [ListOptions.Key].

	EstimatedRowHeight float64 // In points; 0: the platform's guess.
	Flags              RowsCreateFlags
}

// TableView is the platform's own table, with a header over its columns.
type TableView[T any] struct {
	TableViewBase
	OrderedItems[T]
	sortChanged signal[TableSort]
}

// TableSort is a table's sort, by a column.
type TableSort struct {
	Column int
	Order  SortOrder
}

// NewTableView makes a table.
func NewTableView[T any](options TableOptions[T], items ...T) *TableView[T] {
	instance := verify()
	n := &TableView[T]{}
	n.OrderedItems.init(n.Base(), options.Key)
	n.more = func(event *mimi.EventDataBaseHeader) {
		if event.Type == mimi.TypeEventDataTableSortChanged {
			e := (*mimi.EventDataTableSortChanged)(unsafe.Pointer(event))
			n.sortChanged.emit(TableSort{int(e.Column), SortOrder(e.Order)})
		}
	}
	var c mimi.Arena
	defer c.Free()
	columns := make([]mimi.TableColumn, len(options.Columns))
	for i, column := range options.Columns {
		columns[i] = mimi.TableColumn{
			Type: mimi.TypeTableColumn, Title: optional(&c, column.Title),
			Width: float32(column.Width), Flags: mimi.TableColumnFlags(column.Flags),
		}
	}
	n.callback(n, mimi.NodeKindTable, "mimiCreateTable",
		mimi.BuildCellCallback(func(_, cell mimi.Node, key mimi.RowKey, column uint32) {
			n.build(cell, key, func(item T) Node { return options.Build(item, int(column)) })
		}),
		func(data uintptr, handle *mimi.Node) mimi.Result {
			return mimi.CreateTable(instance, &mimi.TableCreateInfo{
				Type: mimi.TypeTableCreateInfo, UserData: data, Flags: mimi.RowsCreateFlags(options.Flags),
				EstimatedRowHeight: float32(options.EstimatedRowHeight),
				ColumnCount:        uint32(len(columns)), Columns: mimi.Array(&c, columns),
				PfnBuildCell: mimi.CallBuildCellCallback,
			}, handle)
		})
	n.SetItems(items...)
	return n
}

// SetColumnTitle renames a column.
func (n *TableView[T]) SetColumnTitle(column int, title string) {
	var c mimi.Arena
	defer c.Free()
	check(mimi.SetTableColumnTitle(n.handle, uint32(column), c.String(title)), "mimiSetTableColumnTitle")
}

// Sort is how it shows it's sorted: as SetSort said, or as the user chose by a
// header. sorted is false while it's not.
func (n *TableView[T]) Sort() (sort TableSort, sorted bool) {
	var is mimi.Bool32
	var column uint32
	var order mimi.SortOrder
	check(mimi.GetTableSort(n.handle, &is, &column, &order), "mimiGetTableSort")
	return TableSort{int(column), SortOrder(order)}, is.Bool()
}

// SetSort shows it sorted by a sortable column. It sorts nothing: the items'
// order is the app's. SortOrderNone shows it unsorted.
func (n *TableView[T]) SetSort(sort TableSort) {
	check(mimi.SetTableSort(n.handle, uint32(sort.Column), mimi.SortOrder(sort.Order)), "mimiSetTableSort")
}

// OnSortChanged hears the user press a sortable column's header: sort the items
// to match. It gives what takes the handler away.
func (n *TableView[T]) OnSortChanged(handler func(TableSort)) (remove func()) {
	return n.sortChanged.add(handler)
}

// ── Trees ───────────────────────────────────────────────────────────────────

// TreeOptions is how a tree is made.
type TreeOptions[T any] struct {
	Build func(item T) Node // As [ListOptions.Build].
	Key   func(item T) any  // As [ListOptions.Key].
	// Opens says whether an item can be opened. Without it, one can if Children
	// gives any, which is then asked as the item is put in the tree.
	Opens func(item T) bool
	// Children is asked for an item's children when it's first opened, and by
	// [TreeView.Refresh].
	Children func(item T) []T

	EstimatedRowHeight float64 // In points; 0: the platform's guess.
	Move               RowMoveFlags
	Flags              RowsCreateFlags
}

// TreeView is the platform's own tree: it draws the disclosures and indents the
// levels.
type TreeView[T any] struct {
	TreeViewBase
	RowItems[T]
	options  TreeOptions[T]
	roots    []mimi.RowKey
	children map[mimi.RowKey][]mimi.RowKey // Of the rows whose children were given.

	expandedChanged signal[TreeItemExpanded[T]]
}

// TreeItemExpanded is a tree's item the user opened or closed.
type TreeItemExpanded[T any] struct {
	Item     T
	Expanded bool
}

// NewTreeView makes a tree with its top items.
func NewTreeView[T any](options TreeOptions[T], roots ...T) *TreeView[T] {
	instance := verify()
	n := &TreeView[T]{options: options, children: map[mimi.RowKey][]mimi.RowKey{}}
	n.RowItems.init(n.Base(), options.Key)
	n.more = n.treeEvent
	n.callback(n, mimi.NodeKindTree, "mimiCreateTree",
		mimi.BuildRowCallback(func(_, row mimi.Node, key mimi.RowKey) { n.build(row, key, options.Build) }),
		func(data uintptr, handle *mimi.Node) mimi.Result {
			return mimi.CreateTree(instance, &mimi.TreeCreateInfo{
				Type: mimi.TypeTreeCreateInfo, UserData: data, MoveFlags: mimi.RowMoveFlags(options.Move),
				Flags: mimi.RowsCreateFlags(options.Flags), EstimatedRowHeight: float32(options.EstimatedRowHeight),
				PfnBuildRow: mimi.CallBuildRowCallback,
			}, handle)
		})
	n.SetRoots(roots...)
	return n
}

func (n *TreeView[T]) treeItems(c *mimi.Arena, items []T) ([]mimi.RowKey, *mimi.TreeItem) {
	rows := n.rowsOf(items)
	list := make([]mimi.TreeItem, len(rows))
	for i, item := range items {
		list[i] = mimi.TreeItem{Type: mimi.TypeTreeItem, Key: rows[i]}
		opens := false
		if n.options.Opens != nil {
			opens = n.options.Opens(item)
		} else if n.options.Children != nil {
			opens = len(n.options.Children(item)) > 0
		}
		if opens {
			list[i].Flags = mimi.TreeItemOpensBit
		}
	}
	return rows, mimi.Array(c, list)
}

// Roots is its top items.
func (n *TreeView[T]) Roots() []T { return n.itemsOf(n.roots) }

// SetRoots gives it its top items. Those that stay keep their rows, open or not.
func (n *TreeView[T]) SetRoots(items ...T) {
	var c mimi.Arena
	defer c.Free()
	rows, list := n.treeItems(&c, items)
	check(mimi.SetTreeRoots(n.handle, uint32(len(rows)), list), "mimiSetTreeRoots")
	n.roots = rows
	n.forgetGone()
}

// Refresh asks again for an item's children.
func (n *TreeView[T]) Refresh(item T) { n.giveChildren(n.present([]T{item})[0]) }

func (n *TreeView[T]) giveChildren(row mimi.RowKey) {
	var children []T
	if n.options.Children != nil {
		children = n.options.Children(n.item[row])
	}
	var c mimi.Arena
	defer c.Free()
	rows, list := n.treeItems(&c, children)
	check(mimi.SetTreeChildren(n.handle, row, uint32(len(rows)), list), "mimiSetTreeChildren")
	n.children[row] = rows
	n.forgetGone()
}

// forgetGone forgets the items no longer under the roots: the library let their
// rows go with what they were in.
func (n *TreeView[T]) forgetGone() {
	kept := map[mimi.RowKey]struct{}{}
	stack := append([]mimi.RowKey(nil), n.roots...)
	for len(stack) > 0 {
		row := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if _, seen := kept[row]; !seen {
			kept[row] = struct{}{}
			stack = append(stack, n.children[row]...)
		}
	}
	for row := range n.children {
		if _, ok := kept[row]; !ok {
			delete(n.children, row)
		}
	}
	n.keepOnly(kept)
}

// SetLoading says an item's children are being read, from a slow disk or a
// network: after a moment the platform's spinner shows where its disclosure is.
// Unset it once [TreeView.Refresh] has them.
func (n *TreeView[T]) SetLoading(item T, loading bool) {
	check(mimi.SetTreeRowLoading(n.handle, n.present([]T{item})[0], mimi.FromBool(loading)), "mimiSetTreeRowLoading")
}

// Expanded is the items open now.
func (n *TreeView[T]) Expanded() []T {
	return n.itemsOf(twoCall("mimiGetTreeExpanded", func(capacity uint32, count *uint32, p *mimi.RowKey) mimi.Result {
		return mimi.GetTreeExpanded(n.handle, capacity, count, p)
	}))
}

// SetExpanded opens these items, and closes the others.
func (n *TreeView[T]) SetExpanded(items ...T) {
	rows := n.present(items)
	for _, row := range rows {
		if _, given := n.children[row]; !given {
			n.giveChildren(row)
		}
	}
	check(mimi.SetTreeExpanded(n.handle, uint32(len(rows)), pointer(rows)), "mimiSetTreeExpanded")
}

// OnExpandedChanged hears the user open or close an item. It gives what takes
// the handler away.
func (n *TreeView[T]) OnExpandedChanged(handler func(TreeItemExpanded[T])) (remove func()) {
	return n.expandedChanged.add(handler)
}

func (n *TreeView[T]) treeEvent(event *mimi.EventDataBaseHeader) {
	if event.Type != mimi.TypeEventDataTreeRowExpandedChanged {
		return
	}
	e := (*mimi.EventDataTreeRowExpandedChanged)(unsafe.Pointer(event))
	item, ok := n.item[e.Row]
	if !ok {
		return
	}
	if _, given := n.children[e.Row]; e.Expanded.Bool() && !given {
		n.giveChildren(e.Row)
	}
	n.expandedChanged.emit(TreeItemExpanded[T]{item, e.Expanded.Bool()})
}
