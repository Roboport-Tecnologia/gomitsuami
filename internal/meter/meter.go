// Package meter is an app's own extension of mitsuami's C API, for this module's
// tests: xgometer.gen.go is what cmd/mitsuami-gen writes for it, and this is the
// control an app would write on that. testdata has its registry fragment and its
// plug-in.
package meter

import (
	"unsafe"

	"github.com/Roboport-Tecnologia/gomitsuami"
	"github.com/Roboport-Tecnologia/gomitsuami/mimi"
)

// Meter is a text that says its level.
type Meter struct {
	*mitsuami.Text
	callback mimi.UserData
}

// New makes one, its level at the start of its range, or at the end.
func New(label string, within MeterRangeXGO, full bool, units ...string) *Meter {
	var c mimi.Arena
	defer c.Free()
	info := MeterCreateInfoXGO{
		Type: TypeMeterCreateInfoXGO, Label: c.String(label), Range: within,
		UnitCount: uint32(len(units)), Units: c.Strings(units),
	}
	if full {
		info.Flags |= MeterCreateFullBitXGO
	}
	var node mimi.Node
	mitsuami.Check(CreateMeterXGO(mitsuami.Instance(), &info, &node), "mimiCreateMeterXGO")
	m := &Meter{Text: mitsuami.Adopt(node).(*mitsuami.Text)}
	m.OnDestroyed(func() {
		if m.callback != 0 {
			m.callback.Delete()
		}
	})
	return m
}

// SetLevel panics with [ErrorMeterLevelXGO] if it's out of the range.
func (m *Meter) SetLevel(level float64) {
	mitsuami.Check(SetMeterLevelXGO(m.Handle(), level), "mimiSetMeterLevelXGO")
}

// SetRange sets what the level is within.
func (m *Meter) SetRange(within MeterRangeXGO) {
	mitsuami.Check(SetMeterRangeXGO(m.Handle(), within), "mimiSetMeterRangeXGO")
}

// Unit is the first of its units that fit.
func (m *Meter) Unit() string {
	var unit [MaxMeterUnitSizeXGO]byte
	mitsuami.Check(GetMeterUnitXGO(m.Handle(), &unit), "mimiGetMeterUnitXGO")
	return mimi.GoString(&unit[0])
}

// SetCallback calls f as the level changes, before [Meter.OnLevelChanged]'s handlers.
func (m *Meter) SetCallback(f MeterCallbackXGO) {
	data := mimi.NewUserData(MeterCallbackXGO(func(meter mimi.Node, within MeterRangeXGO, size mimi.Extent2Df, level float64) {
		mitsuami.Guard(func() { f(meter, within, size, level) })
	}))
	mitsuami.Check(SetMeterCallbackXGO(m.Handle(), CallMeterCallbackXGO, uintptr(data)), "mimiSetMeterCallbackXGO")
	if m.callback != 0 {
		m.callback.Delete()
	}
	m.callback = data
}

// OnLevelChanged hears each new level, and what the meter says then.
func (m *Meter) OnLevelChanged(handler func(level float64, text string)) (remove func()) {
	return m.OnEvent(TypeEventDataMeterLevelChangedXGO, func(event *mimi.EventDataBaseHeader) {
		e := (*EventDataMeterLevelChangedXGO)(unsafe.Pointer(event))
		handler(e.Level, mimi.GoString(e.Text))
	})
}

// Read reads the level, a turn later.
func (m *Meter) Read() *mitsuami.Request[float64] {
	return mitsuami.Ask("mimiReadMeterXGO", func(_ mimi.Instance, _ *mimi.Arena, request *mimi.Request) mimi.Result {
		return ReadMeterXGO(m.Handle(), 0, request)
	}, func(answer *mimi.EventDataBaseHeader, outcome mitsuami.RequestOutcome) (float64, error) {
		if outcome != mitsuami.RequestOutcomeCompleted {
			return 0, &mitsuami.RequestError{Outcome: outcome}
		}
		return (*EventDataMeterReadXGO)(unsafe.Pointer(answer)).Level, nil
	})
}

// OnCounted hears how many there are, when [Count] asks.
func OnCounted(handler func(count int)) (remove func()) {
	return mitsuami.OnEvent(TypeEventDataMetersCountedXGO, func(event *mimi.EventDataBaseHeader) {
		handler(int((*EventDataMetersCountedXGO)(unsafe.Pointer(event)).Count))
	})
}

// Count asks how many there are.
func Count() { mitsuami.Check(CountMetersXGO(mitsuami.Instance()), "mimiCountMetersXGO") }
