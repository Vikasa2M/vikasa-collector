package openits

import (
	"fmt"

	cctvv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/cctv/v1"
	dmsv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/dms/v1"
	pcpv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/perception/v1"
	rlv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/reversible_lane/v1"
	scv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/signal_control/v1"
	tsv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/traffic_sensor/v1"
	typesv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/types/v1"

	"github.com/Vikasa2M/vikasa-collector/sdk/model"
)

// Identity module prefixes. Wire identityref leaves are plain strings
// rendered as "defining-module:identity-name", so every mapped value is a
// constant here rather than a generated enum.
const (
	scTypes         = "openits-signal-control-types:"
	dmsTypes        = "openits-dms-types:"
	cctvTypes       = "openits-cctv-types:"
	trafficSenTypes = "openits-traffic-sensor-types:"
	perceptionTypes = "openits-perception-types:"
	rlTypes         = "openits-reversible-lane-types:"

	// cameleonRLTypes is the Cameleon vendor identity module. Its
	// identities derive from open reversible-lane classes, so a consumer
	// that does not load it still sees the core base (for example
	// reversible-lane-fault-gate).
	cameleonRLTypes = "openits-vendor-cameleon-reversible-lane-types:"

	// openits-types is the foundation layer. object-class and its object-*
	// leaves lived in openits-perception-types until the v0.3.0 hoist
	// (openits-perception-types revision 2026-08-15: "Hoist the object-class
	// identity hierarchy to openits-types"), because a detected object is not
	// a perception-only concept — zone-occupancy classifies the same way.
	// Nothing about this relocation is visible to the Go compiler: these are
	// plain identityref strings, so a stale prefix here keeps building and
	// ships an identity no consumer can resolve.
	openitsTypes = "openits-types:"

	zoneOccTypes = "openits-zone-occupancy-types:"
)

// controllerModeIdentity maps the domain coordination mode to its
// controller-mode identity (openits-models v0.8.0: coordinated, free,
// unknown). ok=false for an unknown mode: a transition is reported only to a
// known value (ADR 0024), and an absent leaf is truer than mode-unknown when
// coordination was simply not read.
func controllerModeIdentity(m model.ControllerMode) (string, bool) {
	switch m {
	case model.ModeCoordinated:
		return scTypes + "mode-coordinated", true
	case model.ModeFree:
		return scTypes + "mode-free", true
	default:
		return "", false
	}
}

// cabinetOutputFor maps the domain cabinet output to the wire enum.
// ok=false for unknown: the domain reports a cabinet-output transition only
// to a known value, and the status report leaves it absent.
func cabinetOutputFor(o model.CabinetOutput) (scv1.CabinetOutput, bool) {
	switch o {
	case model.OutputNormal:
		return scv1.CabinetOutput_CABINET_OUTPUT_NORMAL, true
	case model.OutputFlash:
		return scv1.CabinetOutput_CABINET_OUTPUT_FLASH, true
	case model.OutputDark:
		return scv1.CabinetOutput_CABINET_OUTPUT_DARK, true
	default:
		return scv1.CabinetOutput_CABINET_OUTPUT_UNKNOWN, false
	}
}

// flashCauseIdentity maps the domain flash cause to its flash-cause
// identity; ok=false (leaf absent) when the cause was not reported.
func flashCauseIdentity(c model.FlashCause) (string, bool) {
	switch c {
	case model.FlashMonitor:
		return scTypes + "flash-monitor", true
	case model.FlashControllerFault:
		return scTypes + "flash-controller-fault", true
	case model.FlashAutomatic:
		return scTypes + "flash-automatic", true
	case model.FlashManual:
		return scTypes + "flash-manual", true
	case model.FlashStartup:
		return scTypes + "flash-startup", true
	case model.FlashPreempt:
		return scTypes + "flash-preempt", true
	case model.FlashScheduled:
		return scTypes + "flash-programmed-tod", true
	case model.FlashOther:
		return scTypes + "flash-other", true
	default:
		return "", false
	}
}

// faultKindIdentity maps a domain fault category to the per-service `kind`
// identityref, which is MANDATORY on fault-raised and fault-cleared.
//
// This is where model.FaultCategory lands. The domain kept Category even
// though the catalog has no category field on its fault events, on the theory
// that the domain may be richer than the wire; it turns out the wire wants it
// after all, just spelled as an event-class identity rather than an enum.
//
// Categories with no per-service leaf identity fall back to the service's BASE
// fault identity rather than declining the event. openits-dms-types documents
// that base as exactly this — "the fallback kind when a decoder cannot map a
// more specific leaf identity" — and the signal-control base fills the same
// structural role. This is deliberately unlike the mode mapping: a fault whose
// class we cannot name is still a real fault worth reporting, and the base
// identity says "a fault, class unmapped" honestly. A mode we cannot name has
// no such honest rendering, because `current` must assert a specific state.
//
// CategoryUnknown is the zero value, so it is the common case for any adapter
// that has not classified its faults yet; it must not silently suppress them.
func faultKindIdentity(c model.FaultCategory, deviceKind string, ft model.FaultType) (string, bool) {
	switch deviceKind {
	case "asc":
		switch c {
		case model.CategoryConflict:
			return scTypes + "sc-fault-conflict", true
		case model.CategoryCabinet:
			return scTypes + "sc-fault-cabinet", true
		case model.CategoryPower:
			return scTypes + "sc-fault-power", true
		case model.CategoryCommunication:
			return scTypes + "sc-fault-communication", true
		case model.CategoryDetector:
			return scTypes + "sc-fault-detector", true
		case model.CategoryLamp:
			return scTypes + "sc-fault-lamp", true
		case model.CategoryController:
			// The controller's own logic failing — NTCIP's cycle and
			// coordination faults — is what sc-fault-software names: "the
			// controller software/firmware", not the cabinet around it.
			return scTypes + "sc-fault-software", true
		default:
			// Includes the DMS-only categories (pixel, environment):
			// meaningless on a controller, so the base rather than a
			// cross-service identity that would misdescribe the fault.
			return scTypes + "sc-fault-event-kind", true
		}
	case "cctv":
		// The domain's category vocabulary predates this service: it has
		// nothing for video loss, focus, iris, or position feedback, which is
		// most of what a camera actually reports. Only the genuinely shared
		// causes map; the rest fall back, honestly, to the base.
		switch c {
		case model.CategoryCommunication:
			return cctvTypes + "cctv-fault-comms", true
		case model.CategoryEnvironment:
			return cctvTypes + "cctv-fault-enclosure", true
		default:
			return cctvTypes + "cctv-fault-event-kind", true
		}
	case "traffic-sensor":
		switch c {
		case model.CategoryPower:
			return trafficSenTypes + "traffic-sensor-fault-power", true
		case model.CategoryCommunication:
			return trafficSenTypes + "traffic-sensor-fault-communication", true
		case model.CategoryEnvironment:
			return trafficSenTypes + "traffic-sensor-fault-temperature", true
		default:
			// Deliberately NOT mapping CategoryDetector here. The service has
			// stuck-on, chattering and no-activity, which are three distinct
			// detector pathologies; picking one for a category that means
			// "something detector-ish" would assert a specific failure the
			// device never reported.
			return trafficSenTypes + "traffic-sensor-fault-event-kind", true
		}
	case "perception":
		switch c {
		case model.CategoryPower:
			return perceptionTypes + "perception-fault-power", true
		case model.CategoryCommunication:
			return perceptionTypes + "perception-fault-communication", true
		case model.CategoryEnvironment:
			return perceptionTypes + "perception-fault-temperature", true
		default:
			return perceptionTypes + "perception-fault-event-kind", true
		}
	case "dms":
		switch c {
		case model.CategoryLamp:
			return dmsTypes + "dms-fault-lamp", true
		case model.CategoryPixel:
			return dmsTypes + "dms-fault-pixel", true
		case model.CategoryController:
			return dmsTypes + "dms-fault-controller", true
		case model.CategoryEnvironment:
			return dmsTypes + "dms-fault-environment", true
		case model.CategoryPower:
			return dmsTypes + "dms-fault-power", true
		case model.CategoryCommunication:
			return dmsTypes + "dms-fault-communication", true
		default:
			return dmsTypes + "dms-fault-event-kind", true
		}
	case "acs":
		// ACS faults map only onto declared reversible-lane leaf identities,
		// or onto Cameleon vendor identities derived from them. The pinned
		// openits-models v0.9.0 conformance rule rejects the service base
		// kind (reversible-lane-fault-event-kind), so unmapped types decline
		// rather than fall back. Declined deliberately:
		// cabinet gate-estop, because each gate's own emergency-stop leaf
		// already covers per-gate e-stop; and cabinet-id-changed, because a
		// cabinet-ID input changing state is an event, not a mismatch with
		// what the site expects (cabinet-id-mismatch reports that). Clears
		// carry Category and Type (ADR 0024).
		if c == model.CategoryUnknown {
			return "", false
		}
		switch ft {
		case model.FaultTypeGateFailedToClose:
			return rlTypes + "reversible-lane-fault-gate-failed-to-close", true
		case model.FaultTypeGateFailedToOpen:
			return rlTypes + "reversible-lane-fault-gate-failed-to-open", true
		case model.FaultTypeGateEmergencyStop:
			return rlTypes + "reversible-lane-fault-gate-emergency-stop", true
		case model.FaultTypeGateInvalidInputs:
			// The alarm's inputs are set per project, so it is a vendor
			// identity derived from reversible-lane-fault-gate, not a core leaf.
			return cameleonRLTypes + "cameleon-gate-invalid-inputs", true
		case model.FaultTypeGateCommandRefused:
			// The alarm is active. It does not say whether the cause was an
			// interlock, an offline device, or an invalid cabinet ID, and it
			// does not identify who issued the command.
			return cameleonRLTypes + "cameleon-gate-command-refused", true
		case model.FaultTypePLCNotScanning:
			// A successful read observed a counter that stopped. That is the
			// controller watchdog leaf. The description stays the observation;
			// a failed read never reaches this case.
			return rlTypes + "reversible-lane-fault-controller", true
		case model.FaultTypePLCFault:
			return rlTypes + "reversible-lane-fault-controller", true
		case model.FaultTypePLCCabinetIDMismatch,
			model.FaultTypePLCProgramCRCMismatch, model.FaultTypePLCConfigCRCMismatch:
			return rlTypes + "reversible-lane-fault-controller-configuration", true
		case model.FaultTypeCabinetLineFilter, model.FaultTypeCabinetSurgeProtector:
			return rlTypes + "reversible-lane-fault-power", true
		case model.FaultTypeCabinetDoor:
			return rlTypes + "reversible-lane-fault-cabinet-door-open", true
		default:
			// FaultTypeCabinetGateEstop, FaultTypePLCCabinetIDChanged and any
			// future unclassified type.
			return "", false
		}
	default:
		return "", false
	}
}

// gateComponent names the gate a gate-scoped fault concerns. Empty GateID
// (cabinet and PLC faults) returns nil.
func gateComponent(gateID string) *typesv1.ComponentRef {
	if gateID == "" {
		return nil
	}
	return &typesv1.ComponentRef{
		ComponentClass: rlTypes + "rl-component-gate",
		ComponentId:    gateID,
	}
}

// gatePositionFor maps domain gate motion/rest state onto the wire enum.
func gatePositionFor(p model.GatePosition) rlv1.GatePosition {
	switch p {
	case model.GatePositionClosing:
		return rlv1.GatePosition_GATE_POSITION_CLOSING
	case model.GatePositionClosed:
		return rlv1.GatePosition_GATE_POSITION_CLOSED
	case model.GatePositionOpening:
		return rlv1.GatePosition_GATE_POSITION_OPENING
	case model.GatePositionOpened:
		return rlv1.GatePosition_GATE_POSITION_OPEN
	default:
		return rlv1.GatePosition_GATE_POSITION_UNKNOWN
	}
}

// gateOperatingModeFor maps domain gate mode onto the identityref string.
func gateOperatingModeFor(m model.GateMode) string {
	switch m {
	case model.GateModeAuto:
		return rlTypes + "reversible-lane-gate-mode-automatic"
	case model.GateModeManual, model.GateModeManualNonInterlocked:
		return rlTypes + "reversible-lane-gate-mode-manual"
	case model.GateModeOffline:
		return rlTypes + "reversible-lane-gate-mode-offline"
	default:
		return ""
	}
}

// interlockBypassedFor maps Cameleon mode onto the optional wire leaf.
// Automatic and Manual assert false; Manual Non-Interlocked asserts true;
// Offline and Unknown leave the leaf unset (open question for the maintainer:
// Offline could honestly claim false, but the mode already says the gate is
// not under interlock control).
func interlockBypassedFor(m model.GateMode) *bool {
	switch m {
	case model.GateModeAuto, model.GateModeManual:
		return protoBool(false)
	case model.GateModeManualNonInterlocked:
		return protoBool(true)
	default:
		return nil
	}
}

func protoBool(v bool) *bool { return &v }

// dmsControlModeIdentity maps who is driving the sign. There is no "unknown"
// member upstream (local/external/central/central-override/simulation/other),
// and dms-control-other means "a vendor-specific mode not covered above" —
// a different claim from "we do not know" — so ControlUnknown is declined
// rather than folded into it.
func dmsControlModeIdentity(m model.DMSControlMode) (string, bool) {
	switch m {
	case model.ControlLocal:
		return dmsTypes + "dms-control-local", true
	case model.ControlExternal:
		return dmsTypes + "dms-control-external", true
	case model.ControlCentral:
		return dmsTypes + "dms-control-central", true
	case model.ControlCentralOverride:
		return dmsTypes + "dms-control-central-override", true
	case model.ControlSimulation:
		return dmsTypes + "dms-control-simulation", true
	case model.ControlOther:
		return dmsTypes + "dms-control-other", true
	default:
		return "", false
	}
}

// dmsDisplayStateIdentity maps what the sign is showing, onto the sign-mode
// identity set. Unlike controller mode and DMS control mode, sign-mode DOES
// define mode-unknown, so every domain value is expressible and none are
// declined.
func dmsDisplayStateIdentity(s model.DMSDisplayState) (string, bool) {
	switch s {
	case model.DisplayOff:
		return dmsTypes + "mode-off", true
	case model.DisplayBlank:
		return dmsTypes + "mode-blank", true
	case model.DisplayTest:
		return dmsTypes + "mode-test", true
	case model.DisplayNormal:
		return dmsTypes + "mode-normal", true
	case model.DisplayUnknown:
		return dmsTypes + "mode-unknown", true
	default:
		return "", false
	}
}

// occupancyPercent renders tenths-of-a-percent as the wire's decimal64 string.
// The domain carries tenths as an integer precisely so nothing is lost in
// transit; the wire wants "12.5". Always one decimal place, so zero renders
// "0.0" rather than "0" — a decimal64 with fraction-digits 1 is written with
// its fraction present.
func occupancyPercent(tenths uint16) string {
	return fmt.Sprintf("%d.%d", tenths/10, tenths%10)
}

// deciCelsius renders signed tenths-of-a-degree as the wire's decimal64
// string — occupancyPercent's contract with a sign, since housing
// temperatures are legitimately negative.
func deciCelsius(v int16) string {
	n, sign := int(v), ""
	if n < 0 {
		sign, n = "-", -n
	}
	return fmt.Sprintf("%s%d.%d", sign, n/10, n%10)
}

// activationTriggerIdentity maps WHY a message reached the sign face to its
// upstream identity. The identity set spans two modules: the generic causes
// live in openits-types, the DMS fallback-specific ones in openits-dms-types.
//
// ok=false (Unknown, Reset, Other) does NOT decline the event — the
// activation-trigger leaf is optional, so the caller leaves it unset. Reset
// has no upstream identity yet; folding it into power-recovery would assert
// a cause the sign did not report.
func activationTriggerIdentity(t model.DMSActivationTrigger) (string, bool) {
	switch t {
	case model.TriggerCommand:
		return openitsTypes + "trigger-operator", true
	case model.TriggerSchedule:
		return openitsTypes + "trigger-schedule", true
	case model.TriggerCommLoss:
		return openitsTypes + "trigger-comm-loss", true
	case model.TriggerPowerRecovery:
		return dmsTypes + "trigger-power-recovery", true
	case model.TriggerPowerLoss:
		return dmsTypes + "trigger-power-loss", true
	case model.TriggerEndOfDuration:
		return dmsTypes + "trigger-end-of-duration", true
	default:
		return "", false
	}
}

// cctvControlModeIdentity maps who is driving the camera. The upstream set is
// central / local / central-override / other with NO unknown member — the same
// shape as dms-control-mode — so an unknown mode is declined rather than
// folded into "other", which is a positive claim about the camera.
func cctvControlModeIdentity(m model.CCTVControlMode) (string, bool) {
	switch m {
	case model.CCTVControlCentral:
		return cctvTypes + "cctv-control-central", true
	case model.CCTVControlLocal:
		return cctvTypes + "cctv-control-local", true
	case model.CCTVControlCentralOverride:
		return cctvTypes + "cctv-control-central-override", true
	case model.CCTVControlOther:
		return cctvTypes + "cctv-control-other", true
	default:
		return "", false
	}
}

// tourRunStateFor maps a tour's run state to the wire enum.
//
// ok=false for TourUnknown: the wire's zero is STOPPED with no unspecified
// member, so encoding an unknown state would assert the tour is stopped — a
// claim the camera never made, and one an operator would act on.
func tourRunStateFor(s model.TourRunState) (cctvv1.TourRunState, bool) {
	switch s {
	case model.TourStopped:
		return cctvv1.TourRunState_TOUR_RUN_STATE_STOPPED, true
	case model.TourRunning:
		return cctvv1.TourRunState_TOUR_RUN_STATE_RUNNING, true
	case model.TourPaused:
		return cctvv1.TourRunState_TOUR_RUN_STATE_PAUSED, true
	default:
		return 0, false
	}
}

// incidentTypeIdentity and objectClassIdentity map the domain's closed enums
// onto the upstream identity sets. Both have an unknown member on BOTH sides,
// so nothing has to be guessed at.
func incidentTypeIdentity(t model.IncidentType) string {
	switch t {
	case model.IncidentStoppedVehicle:
		return perceptionTypes + "incident-stopped-vehicle"
	case model.IncidentWrongWayVehicle:
		return perceptionTypes + "incident-wrong-way-vehicle"
	case model.IncidentPedestrianInRoadway:
		return perceptionTypes + "incident-pedestrian-in-roadway"
	case model.IncidentDebrisInRoadway:
		return perceptionTypes + "incident-debris-in-roadway"
	case model.IncidentQueueSpillback:
		return perceptionTypes + "incident-queue-spillback"
	case model.IncidentNearMiss:
		return perceptionTypes + "incident-near-miss"
	case model.IncidentCongestion:
		return perceptionTypes + "incident-congestion"
	case model.IncidentSlowedTraffic:
		return perceptionTypes + "incident-slowed-traffic"
	default:
		// The upstream set has no "unknown incident type", so an unclassified
		// incident is left absent (the caller wraps this in optString) rather
		// than mapped to a specific condition. The incident is still reported;
		// what it is remains unstated.
		return ""
	}
}

func objectClassIdentity(c model.ObjectClass) string {
	switch c {
	case model.ObjectPassengerVehicle:
		return openitsTypes + "object-passenger-vehicle"
	case model.ObjectTruck:
		return openitsTypes + "object-truck"
	case model.ObjectBus:
		return openitsTypes + "object-bus"
	case model.ObjectMotorcycle:
		return openitsTypes + "object-motorcycle"
	case model.ObjectBicycle:
		return openitsTypes + "object-bicycle"
	case model.ObjectPedestrian:
		return openitsTypes + "object-pedestrian"
	case model.ObjectAnimal:
		return openitsTypes + "object-animal"
	case model.ObjectDebris:
		return openitsTypes + "object-debris"
	default:
		return openitsTypes + "object-unknown"
	}
}

// incidentSeverityFor maps the domain severity to the wire enum, or nil
// when the adapter did not report one.
//
// Before openits-models v0.6.0 the field had no presence and its zero was
// MINOR, so an unreported severity could only be sent as a claim that the
// incident was minor — understating a wrong-way vehicle. With explicit
// presence it is simply absent, which is what the adapter actually knows.
func incidentSeverityFor(s model.IncidentSeverity) *pcpv1.IncidentSeverity {
	var w pcpv1.IncidentSeverity
	switch s {
	case model.IncidentMinor:
		w = pcpv1.IncidentSeverity_INCIDENT_SEVERITY_MINOR
	case model.IncidentIntermediate:
		w = pcpv1.IncidentSeverity_INCIDENT_SEVERITY_INTERMEDIATE
	case model.IncidentMajor:
		w = pcpv1.IncidentSeverity_INCIDENT_SEVERITY_MAJOR
	default:
		return nil
	}
	return &w
}

// hundredths renders a hundredths-of-a-unit integer as the wire's decimal64
// string, always with both decimal places so 0 renders "0.00" rather than "0".
func hundredths(v uint32) string {
	return fmt.Sprintf("%d.%02d", v/100, v%100)
}

// dataQualityFor maps the sensor's own assessment to the wire enum, or nil
// when the sensor did not give one.
//
// Before openits-models v0.6.0 the field had no presence and its zero was
// VALID, so an unknown quality had to be downgraded to SUSPECT to avoid
// asserting data nobody vouched for. With explicit presence, unknown is
// absent: no claim either way.
func dataQualityFor(q model.DataQuality) *tsv1.DataQuality {
	var w tsv1.DataQuality
	switch q {
	case model.QualityValid:
		w = tsv1.DataQuality_DATA_QUALITY_VALID
	case model.QualitySuspect:
		w = tsv1.DataQuality_DATA_QUALITY_SUSPECT
	case model.QualityInvalid:
		w = tsv1.DataQuality_DATA_QUALITY_INVALID
	default:
		return nil
	}
	return &w
}

// memoryTypeFor maps the domain memory bank to the wire enum. Explicit switch,
// not a cast: MemoryUnknown is the domain zero but UNSPECIFIED is the wire
// zero, and those agreeing today is a coincidence worth not depending on.
func memoryTypeFor(m model.MessageMemoryType) dmsv1.MessageMemoryType {
	switch m {
	case model.MemoryPermanent:
		return dmsv1.MessageMemoryType_MESSAGE_MEMORY_TYPE_PERMANENT
	case model.MemoryChangeable:
		return dmsv1.MessageMemoryType_MESSAGE_MEMORY_TYPE_CHANGEABLE
	case model.MemoryVolatile:
		return dmsv1.MessageMemoryType_MESSAGE_MEMORY_TYPE_VOLATILE
	case model.MemorySchedule:
		return dmsv1.MessageMemoryType_MESSAGE_MEMORY_TYPE_SCHEDULE
	case model.MemoryBlank:
		return dmsv1.MessageMemoryType_MESSAGE_MEMORY_TYPE_BLANK
	default:
		return dmsv1.MessageMemoryType_MESSAGE_MEMORY_TYPE_UNSPECIFIED
	}
}

// optMemoryType is memoryTypeFor with presence: an unknown bank is absent,
// not an explicit UNSPECIFIED, which would claim more than the sign said.
func optMemoryType(m model.MessageMemoryType) *dmsv1.MessageMemoryType {
	if m == model.MemoryUnknown {
		return nil
	}
	return memoryTypeFor(m).Enum()
}

// errorTypeFor maps the domain MULTI error to its activation-error identity
// (openits-models v0.6.0 replaced the closed ErrorType enum with an identity
// hierarchy; the member-for-member mapping is the upstream migration table).
//
// SyntaxErrorNone maps to activation-error-other, not to syntax: the event
// only exists because activation failed, so "failed, cause unreported" is
// true where "syntax error" is not. Same shape of decision as the
// fault-category fallback.
func errorTypeFor(e model.MultiSyntaxError) string {
	switch e {
	case model.SyntaxErrorSyntax:
		return dmsTypes + "activation-error-syntax"
	case model.SyntaxErrorUnsupportedTag:
		return dmsTypes + "activation-error-unsupported-tag"
	case model.SyntaxErrorFontNotFound:
		return dmsTypes + "activation-error-font-not-defined"
	case model.SyntaxErrorGraphicNotFound:
		return dmsTypes + "activation-error-graphic-not-defined"
	case model.SyntaxErrorTooLong:
		return dmsTypes + "activation-error-text-too-big"
	case model.SyntaxErrorHardware:
		return dmsTypes + "activation-error-hardware"
	default:
		return dmsTypes + "activation-error-other"
	}
}

// commHealth prefixes identities defined by openits-common-comm-health-events
// (comm-lost, comm-restored), which every service's comm-health-event shares.
const commHealth = "openits-common-comm-health-events:"

// registryBase is the schema-registry root the profile's ce-dataschema URLs
// resolve against.
const registryBase = "https://schemas.open-its.org/"

// dataSchemaFor maps each ce-type to its ce-dataschema URL.
//
// The URL keys on the module that DEFINES the notification and that module's
// revision — never on a base or types module the payload happens to compose.
// That is why signal-control's mode-changed and fault-raised point at
// openits-common-*-events: those modules define the notifications, and
// signal-control merely reuses them. It reads like a mistake and is not.
//
// Revisions are per-module, so they do NOT move in lockstep. v0.9.0's
// registry change makes the newest snapshot the one ce-dataschema must name:
// common-comm-health, common-fault, common-mode, dms-events and rsu-events
// moved to 2026-11-16 to pin the device-log case on the shared wire-source
// grouping, and reversible-lane-events moved to 2026-11-14 to raise
// openits-version and record that same composed shape. signal-control-events
// stayed at 2026-11-09. Older snapshots remain in the registry and describe
// a wire shape this release no longer compiles.
//
// Hard-coded because openits-models ships no Go catalog API. That is the
// intended trade: a pin bump shows up as a reviewable diff of these constants
// rather than as a silent behaviour change, and the goldens lock them.
var dataSchemaFor = map[string]string{
	"openits.signal-control.comm-health-event.v1": registryBase + "openits-common-comm-health-events/2026-11-16/",

	"openits.signal-control.mode-changed.v1": registryBase + "openits-common-mode-events/2026-11-16/",
	"openits.dms.mode-changed.v1":            registryBase + "openits-common-mode-events/2026-11-16/",

	"openits.signal-control.fault-raised.v1":  registryBase + "openits-common-fault-events/2026-11-16/",
	"openits.signal-control.fault-cleared.v1": registryBase + "openits-common-fault-events/2026-11-16/",
	"openits.dms.fault-raised.v1":             registryBase + "openits-common-fault-events/2026-11-16/",
	"openits.dms.fault-cleared.v1":            registryBase + "openits-common-fault-events/2026-11-16/",

	// Same defining module for every service: fault-raised/cleared are
	// declared once in openits-common-fault-events and reused, which is why
	// six different services share one ce-dataschema.
	"openits.cctv.fault-raised.v1":            registryBase + "openits-common-fault-events/2026-11-16/",
	"openits.cctv.fault-cleared.v1":           registryBase + "openits-common-fault-events/2026-11-16/",
	"openits.traffic-sensor.fault-raised.v1":  registryBase + "openits-common-fault-events/2026-11-16/",
	"openits.traffic-sensor.fault-cleared.v1": registryBase + "openits-common-fault-events/2026-11-16/",
	"openits.perception.fault-raised.v1":      registryBase + "openits-common-fault-events/2026-11-16/",
	"openits.perception.fault-cleared.v1":     registryBase + "openits-common-fault-events/2026-11-16/",

	"openits.signal-control.cabinet-output-changed.v1":    registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.plan-applied.v1":              registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.operational-status-report.v1": registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.preemption-activated.v1":      registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.preemption-cleared.v1":        registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.detector-report.v1":           registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.phase-state-change.v1":        registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.pedestrian-event.v1":          registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.detector-transition.v1":       registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.overlap-change.v1":            registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.preemption-event.v1":          registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.unmapped-event.v1":            registryBase + "openits-signal-control-events/2026-11-09/",
	"openits.signal-control.coordination-change.v1":       registryBase + "openits-signal-control-events/2026-11-09/",

	// v0.4.0 moved openits-dms-events to 2026-08-27 (the phase leaf at
	// 2026-08-23, then the two new notifications); the other event modules
	// cut no revision between v0.3.0 and v0.4.0, so only these three moved.
	"openits.dms.message-activation-failed.v1": registryBase + "openits-dms-events/2026-11-16/",
	"openits.dms.message-changed.v1":           registryBase + "openits-dms-events/2026-11-16/",
	"openits.dms.sign-status-report.v1":        registryBase + "openits-dms-events/2026-11-16/",

	"openits.traffic-sensor.traffic-interval-report.v1": registryBase + "openits-traffic-sensor-events/2026-10-13/",

	"openits.perception.zone-incident-detected.v1": registryBase + "openits-perception-events/2026-10-13/",
	"openits.perception.zone-incident-updated.v1":  registryBase + "openits-perception-events/2026-10-13/",
	"openits.perception.zone-incident-cleared.v1":  registryBase + "openits-perception-events/2026-10-13/",
	"openits.perception.zone-interval-report.v1":   registryBase + "openits-perception-events/2026-10-13/",

	// A different defining module, not a perception revision: v0.3.0 split
	// the presence half of the interval into its own service, so this
	// ce-type validates against openits-zone-occupancy-events rather than
	// against the module its sibling event uses.
	"openits.zone-occupancy.zone-occupancy-interval-report.v1": registryBase + "openits-zone-occupancy-events/2026-10-16/",

	"openits.cctv.mode-changed.v1":       registryBase + "openits-common-mode-events/2026-11-16/",
	"openits.cctv.tour-state-changed.v1": registryBase + "openits-cctv-events/2026-10-13/",

	"openits.reversible-lane.fault-raised.v1":        registryBase + "openits-common-fault-events/2026-11-16/",
	"openits.reversible-lane.fault-cleared.v1":       registryBase + "openits-common-fault-events/2026-11-16/",
	"openits.reversible-lane.gate-status-changed.v1": registryBase + "openits-reversible-lane-events/2026-11-14/",
}
