package model

import "time"

// Event is a discrete domain occurrence, produced by synth from consecutive
// Snapshots.
// Emitters (internal/wire) are the only consumers that turn Events into
// wire payloads.
type Event interface {
	EventKind() string
	EventDeviceID() string
	EventDeviceKind() string
	EventOccurredAt() time.Time
}

// LogEvent is an event an EventReader reads from a device's own log rather
// than one synth derives from a diff. The core stamps the device's identity
// onto it — as it does a Snapshot's — so an adapter cannot publish an event
// as another device, or under a kind that disagrees with its registration.
type LogEvent interface {
	Event
	// Stamped returns the event with DeviceID and DeviceKind set.
	Stamped(deviceID, deviceKind string) Event
}

// Base carries the fields every event has; embed it.
type Base struct {
	DeviceID string
	// DeviceKind is the emitting device's kind ("asc", "dms", ...). It exists
	// because the catalog defines fault-raised/fault-cleared and mode-changed
	// ONCE and reuses them across every service: the same proto is published
	// as dms.fault-raised.v1 or signal-control.fault-raised.v1 depending only
	// on the device. Without it an emitter cannot route a shared event.
	// Stamped by the runner from the adapter's Descriptor — never by adapters.
	DeviceKind string
	OccurredAt time.Time
}

func (b Base) EventDeviceID() string      { return b.DeviceID }
func (b Base) EventDeviceKind() string    { return b.DeviceKind }
func (b Base) EventOccurredAt() time.Time { return b.OccurredAt }

// OperationalStatusReport is the periodic current-state report for a
// signal controller (emitted every poll, not just on change).
type OperationalStatusReport struct {
	Base
	Mode             ControllerMode
	CabinetOutput    CabinetOutput
	FlashCause       FlashCause
	PreemptionActive bool
	ActivePlanID     uint32
}

func (OperationalStatusReport) EventKind() string { return "operational-status-report" }

// ModeChanged fires when the coordination mode transitions to a known value.
type ModeChanged struct {
	Base
	From, To ControllerMode
}

func (ModeChanged) EventKind() string { return "mode-changed" }

// CabinetOutputChanged fires when what the signal heads show transitions to
// a known value (normal, flash, dark). Cause is set when To is OutputFlash.
type CabinetOutputChanged struct {
	Base
	From, To CabinetOutput
	Cause    FlashCause
}

func (CabinetOutputChanged) EventKind() string { return "cabinet-output-changed" }

// PlanChanged fires when the active timing plan transitions.
type PlanChanged struct {
	Base
	FromPlanID, ToPlanID uint32
}

func (PlanChanged) EventKind() string { return "plan-changed" }

// PreemptionActivated fires when preemption becomes active.
type PreemptionActivated struct {
	Base
	Source string
}

func (PreemptionActivated) EventKind() string { return "preemption-activated" }

// PreemptionCleared fires when preemption ends.
type PreemptionCleared struct{ Base }

func (PreemptionCleared) EventKind() string { return "preemption-cleared" }

// FaultRaised fires when a fault appears that was not raised on the previous
// poll. Its OccurredAt IS the first observation — the facet carries no
// timestamp of its own, because the adapter has no memory to know one.
type FaultRaised struct {
	Base
	FaultID       string
	Severity      FaultSeverity
	Category      FaultCategory
	Description   string
	FirstObserved time.Time // when the fault began (ADR 0024)
	Type          FaultType
	GateID        string
}

func (FaultRaised) EventKind() string { return "fault-raised" }

// FaultCleared fires when a previously raised fault is absent from a
// SUCCESSFUL poll. A failed read never produces this: synth suspends a facet
// it could not read, so absence of evidence is never a clear.
type FaultCleared struct {
	Base
	FaultID       string
	Category      FaultCategory // the cleared fault's, so the clear names the same class as its raise
	FirstObserved time.Time     // when the cleared fault began (ADR 0024)
	Type          FaultType     // remembered with the raise so the clear maps the same kind
	GateID        string
}

func (FaultCleared) EventKind() string { return "fault-cleared" }

// DetectorReading is one channel's contribution to a report. VolumeDelta is
// the count over the report's interval, not a cumulative total.
type DetectorReading struct {
	Channel         uint32
	VolumeDelta     uint32
	OccupancyTenths uint16
	PhaseServed     uint8 // 0: none or unknown, omitted on the wire
}

// DetectorReport is the per-interval detector summary, emitted every poll
// after the first. There is no report on the first poll: with no previous
// sample there is no interval to attribute counts to.
type DetectorReport struct {
	Base
	IntervalStart time.Time
	// IntervalDuration is the true elapsed time since IntervalStart, carried
	// losslessly — same reason OccupancyTenths is tenths rather than percent.
	// A sub-second poll interval is common and legitimate; rounding it here
	// to whole seconds would collide it with zero while VolumeDelta stays
	// non-zero, corrupting any rate a consumer computes. The wire's
	// interval-duration-s field constrains the interval to whole seconds >=1;
	// that constraint belongs to the emitter, which rounds once at the edge,
	// not to the domain, which must not pre-break itself to satisfy it.
	IntervalDuration time.Duration
	Readings         []DetectorReading // sorted by Channel
}

func (DetectorReport) EventKind() string { return "detector-report" }

// DMSControlModeChanged fires when control of the sign moves between local,
// central, override, etc. Separate from DMSDisplayStateChanged: they are
// independent axes and an operator taking local control is a different
// occurrence from the display going blank.
type DMSControlModeChanged struct {
	Base
	From, To DMSControlMode
}

func (DMSControlModeChanged) EventKind() string { return "control-mode-changed" }

// DMSDisplayStateChanged fires when what the sign is showing changes state
// (off / blank / test / normal).
type DMSDisplayStateChanged struct {
	Base
	From, To DMSDisplayState
}

func (DMSDisplayStateChanged) EventKind() string { return "display-state-changed" }

// DMSMessageChanged fires when the message on the sign face changes — a new
// activation, one stored message replacing another, a slot's content
// rewritten in place (CRC moves, identity doesn't), or the face going
// blank. It carries the sign's own readback of what is now displayed, not
// the command that requested it, so it also reports fallback messages the
// sign selected on its own with no central command involved.
//
// From describes the previously observed display so a single event renders
// as changed-from-X-to-Y. A blank face is MemoryBlank plus empty text —
// blank is a real observation, not an unknown.
type DMSMessageChanged struct {
	Base
	FromMemoryType MessageMemoryType
	FromSlot       uint32
	FromText       string
	FromCRC        uint32
	ToMemoryType   MessageMemoryType
	ToSlot         uint32
	ToText         string
	ToCRC          uint32
	Trigger        DMSActivationTrigger // why the new message reached the face
}

func (DMSMessageChanged) EventKind() string { return "message-changed" }

// DMSSignStatusReport is the periodic display/environment report for a sign
// (emitted every poll, not just on change — same contract as
// OperationalStatusReport). It exists because its values vary continuously:
// a housing temperature has no meaningful "transition" to diff, so it rides
// a cadence instead, and the poll interval is that cadence.
type DMSSignStatusReport struct {
	Base
	DMSEnvironment
}

func (DMSSignStatusReport) EventKind() string { return "sign-status-report" }

// DMSMessageActivationFailed fires when a message slot transitions INTO an
// error state — once per transition, not once per poll while it stays broken.
type DMSMessageActivationFailed struct {
	Base
	MemoryType    MessageMemoryType
	Slot          uint32
	Error         MultiSyntaxError
	ErrorPosition uint32 // character offset into the MULTI string
}

func (DMSMessageActivationFailed) EventKind() string { return "message-activation-failed" }

// TrafficIntervalReport is one completed measurement interval from a traffic
// sensor, emitted when the device presents a NEW interval — not once per poll.
//
// It carries the device's own interval bounds rather than poll timing, and so
// differs from DetectorReport in where the interval comes from: an NTCIP
// controller exposes cumulative counters the collector must difference, while
// these sensors bin internally and hand over a finished interval.
type TrafficIntervalReport struct {
	Base
	IntervalStart    time.Time
	IntervalDuration time.Duration
	Lanes            []LaneMeasurement // sorted by LaneID
}

func (TrafficIntervalReport) EventKind() string { return "traffic-interval-report" }

// ZoneIncidentDetected fires when an incident appears that was not active on
// the previous poll. Like FaultRaised, its OccurredAt IS the first
// observation: the facet carries no timing of its own.
type ZoneIncidentDetected struct {
	Base
	ZoneIncident
}

func (ZoneIncidentDetected) EventKind() string { return "zone-incident-detected" }

// ZoneIncidentUpdated fires when an ACTIVE incident's assessment changes —
// severity, speed, or confidence. It deliberately does not fire for changes to
// identity or classification: an incident whose zone or object class changed is
// a different incident, and reporting it as an update would hide that.
type ZoneIncidentUpdated struct {
	Base
	IncidentID         string
	ZoneID             string
	Severity           IncidentSeverity
	SpeedHundredthsKPH uint32
	SpeedReported      bool
	ConfidencePercent  uint8
}

func (ZoneIncidentUpdated) EventKind() string { return "zone-incident-updated" }

// ZoneIncidentCleared fires when a previously active incident is absent from a
// SUCCESSFUL poll. A failed read never produces this — synth suspends a facet
// it could not read, so absence of evidence is never a clear.
type ZoneIncidentCleared struct {
	Base
	IncidentID string
	ZoneID     string
}

func (ZoneIncidentCleared) EventKind() string { return "zone-incident-cleared" }

// ZoneIntervalReport is one completed aggregate interval from a perception
// sensor, emitted when the device presents a NEW interval. Same contract as
// TrafficIntervalReport: the device does the binning, the collector does not
// invent a window.
type ZoneIntervalReport struct {
	Base
	IntervalStart    time.Time
	IntervalDuration time.Duration
	Zones            []ZoneMeasurement // sorted by ZoneID
}

func (ZoneIntervalReport) EventKind() string { return "zone-interval-report" }

// ZoneOccupancyIntervalReport is the presence half of the same completed
// interval ZoneIntervalReport covers: how many distinct objects were in the
// zone and what fraction of the interval it was occupied, as opposed to how
// many traversed it.
//
// Two events rather than one because they are two different measurements of
// one interval, and ZoneMeasurement's own doc comment is the reason: a stopped
// vehicle is observed repeatedly and crosses once, which is precisely the
// condition these sensors exist to notice. Conflating throughput with presence
// erases it. The catalog draws the same line — crossing stays on
// openits.perception, presence is its own zone-occupancy service — so one
// facet fanning out to two events is the collector adapting to the catalog's
// shape rather than the reverse (ADR 0016).
type ZoneOccupancyIntervalReport struct {
	Base
	IntervalStart    time.Time
	IntervalDuration time.Duration
	Zones            []ZoneMeasurement // sorted by ZoneID
}

func (ZoneOccupancyIntervalReport) EventKind() string { return "zone-occupancy-interval-report" }

// CCTVControlModeChanged fires when control of a camera moves between central,
// local and override.
type CCTVControlModeChanged struct {
	Base
	From, To CCTVControlMode
}

func (CCTVControlModeChanged) EventKind() string { return "cctv-control-mode-changed" }

// CCTVTourStateChanged fires when one preset tour starts, stops or pauses.
// Tours are independent: two tours changing in one poll produce two events.
type CCTVTourStateChanged struct {
	Base
	TourID   uint32
	From, To TourRunState
}

func (CCTVTourStateChanged) EventKind() string { return "cctv-tour-state-changed" }

// GateStatusChanged fires when one gate's position or operating mode
// changes. Both axes are carried on the one event: the wire notification
// is a single gate-status snapshot, and a poll that moves both is one
// change. Gates are independent, so two gates moving in one poll produce
// two events.
type GateStatusChanged struct {
	Base
	GateID           string
	Position         GatePosition
	PreviousPosition GatePosition
	Mode             GateMode
	PreviousMode     GateMode
}

func (GateStatusChanged) EventKind() string { return "gate-status-changed" }
