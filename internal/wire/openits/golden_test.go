package openits

import (
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"

	cctvv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/cctv/v1"
	commonv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/common/v1"
	dmsv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/dms/v1"
	pcpv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/perception/v1"
	rlv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/reversible_lane/v1"
	scv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/signal_control/v1"
	tsv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/traffic_sensor/v1"
	zocv1 "github.com/Vikasa2M/openits-models/pkg/proto/openits/zone_occupancy/v1"

	"github.com/Vikasa2M/vikasa-collector/sdk/model"
)

// goldenAt is the fixed instant every golden is encoded at. Goldens must not
// depend on wall-clock time.
var goldenAt = time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC)

// gFirst and gContact are the fixtures' first-observed and last-contact
// times, both mandatory in openits-models v0.8.0 (ADR 0024).
var (
	gFirst   = time.Date(2026, 7, 22, 9, 0, 0, 0, time.UTC)
	gContact = time.Date(2026, 7, 22, 11, 58, 0, 0, time.UTC)
)

func gbase(deviceID, deviceKind string) model.Base {
	return model.Base{DeviceID: deviceID, DeviceKind: deviceKind, OccurredAt: goldenAt}
}

// goldenCases is one fixture per mapped ce-type. Each is encoded by a FRESH
// emitter, so sequence is always 1 and the bytes are reproducible.
var goldenCases = []struct {
	name       string
	ev         model.Event
	ceType     string
	dataSchema string
	dataHex    string
	identHex   string
}{
	{
		name:       "signal-control mode-changed",
		ev:         model.ModeChanged{Base: gbase("asc-1", "asc"), From: model.ModeFree, To: model.ModeCoordinated},
		ceType:     "openits.signal-control.mode-changed.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-mode-events/2026-11-16/",
		dataHex:    "0a056173632d312a0608c0e182d3063210636162696e65742d706f6c6c65722d3140015a1b30315445535445504f43483030303030303030303030303030303062266f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a6d6f64652d667265656a2d6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a6d6f64652d636f6f7264696e617465649a062f6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6d6f64652d6576656e742d6b696e64",
		identHex:   "0a056173632d312a0608c0e182d30662266f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a6d6f64652d667265656a2d6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a6d6f64652d636f6f7264696e617465649a062f6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6d6f64652d6576656e742d6b696e64",
	},
	{
		name:       "signal-control cabinet-output-changed",
		ev:         model.CabinetOutputChanged{Base: gbase("asc-1", "asc"), From: model.OutputNormal, To: model.OutputFlash, Cause: model.FlashMonitor},
		ceType:     "openits.signal-control.cabinet-output-changed.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "080110021a2a6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a666c6173682d6d6f6e69746f722210636162696e65742d706f6c6c65722d312a0608c0e182d3063801421b30315445535445504f4348303030303030303030303030303030304a056173632d319a06366f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d636162696e65742d6f75747075742d6368616e676564",
		identHex:   "080110021a2a6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a666c6173682d6d6f6e69746f722a0608c0e182d3064a056173632d319a06366f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d636162696e65742d6f75747075742d6368616e676564",
	},
	{
		name:       "signal-control comm-health-event (comm-lost)",
		ev:         model.DeviceStatusChanged{Base: gbase("asc-1", "asc"), Reachable: false, Reason: "read timeout", ConsecutiveFailures: 1, LastContact: gContact},
		ceType:     "openits.signal-control.comm-health-event.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-comm-health-events/2026-11-16/",
		dataHex:    "0a056173632d31120608c0e182d3064a10636162696e65742d706f6c6c65722d3158016a1b30315445535445504f434830303030303030303030303030303030720608c8e082d3069a062b6f70656e6974732d636f6d6d6f6e2d636f6d6d2d6865616c74682d6576656e74733a636f6d6d2d6c6f7374",
		identHex:   "0a056173632d31120608c0e182d306720608c8e082d3069a062b6f70656e6974732d636f6d6d6f6e2d636f6d6d2d6865616c74682d6576656e74733a636f6d6d2d6c6f7374",
	},
	{
		name: "signal-control fault-raised",
		ev: model.FaultRaised{Base: gbase("asc-1", "asc"), FaultID: "mmu-fault", FirstObserved: gFirst,
			Severity: model.SeverityCritical, Category: model.CategoryConflict, Description: "conflict"},
		ceType:     "openits.signal-control.fault-raised.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a056173632d3112096d6d752d6661756c7418042208636f6e666c6963742a0608c0e182d3063210636162696e65742d706f6c6c65722d314001521b30315445535445504f434830303030303030303030303030303030620608908d82d3069a062e6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6661756c742d636f6e666c696374",
		identHex:   "0a056173632d3112096d6d752d6661756c7418042208636f6e666c6963742a0608c0e182d306620608908d82d3069a062e6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6661756c742d636f6e666c696374",
	},
	{
		name:       "signal-control fault-cleared",
		ev:         model.FaultCleared{Base: gbase("asc-1", "asc"), FaultID: "mmu-fault", Category: model.CategoryConflict, FirstObserved: gFirst},
		ceType:     "openits.signal-control.fault-cleared.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a056173632d3112096d6d752d6661756c741a0608c0e182d3062210636162696e65742d706f6c6c65722d3130013a1b30315445535445504f434830303030303030303030303030303030420608908d82d3069a062e6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6661756c742d636f6e666c696374",
		identHex:   "0a056173632d3112096d6d752d6661756c741a0608c0e182d306420608908d82d3069a062e6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6661756c742d636f6e666c696374",
	},
	{
		name:       "signal-control plan-applied",
		ev:         model.PlanChanged{Base: gbase("asc-1", "asc"), FromPlanID: 2, ToPlanID: 5},
		ceType:     "openits.signal-control.plan-applied.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d3110053a0608c0e182d3064210636162696e65742d706f6c6c65722d315001621b30315445535445504f4348303030303030303030303030303030309a062c6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d706c616e2d6170706c696564",
		identHex:   "0a056173632d3110053a0608c0e182d3069a062c6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d706c616e2d6170706c696564",
	},
	{
		name: "signal-control operational-status-report",
		ev: model.OperationalStatusReport{Base: gbase("asc-1", "asc"), Mode: model.ModeCoordinated,
			CabinetOutput: model.OutputFlash, FlashCause: model.FlashMonitor, ActivePlanID: 3},
		ceType:     "openits.signal-control.operational-status-report.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d31122d6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a6d6f64652d636f6f7264696e617465641a1b30315445535445504f434830303030303030303030303030303030320608c0e182d3063a10636162696e65742d706f6c6c65722d3148015a2a6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a666c6173682d6d6f6e69746f72600268009a06396f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6f7065726174696f6e616c2d7374617475732d7265706f7274",
		identHex:   "0a056173632d31122d6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a6d6f64652d636f6f7264696e61746564320608c0e182d3065a2a6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a666c6173682d6d6f6e69746f72600268009a06396f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6f7065726174696f6e616c2d7374617475732d7265706f7274",
	},
	{
		name:       "signal-control preemption-activated",
		ev:         model.PreemptionActivated{Base: gbase("asc-1", "asc"), Source: "rail-1"},
		ceType:     "openits.signal-control.preemption-activated.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d311a067261696c2d31220608c0e182d3062a10636162696e65742d706f6c6c65722d3138014a1b30315445535445504f4348303030303030303030303030303030309a06356f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d707265656d7074696f6e2d6576656e742d6b696e64",
		identHex:   "0a056173632d311a067261696c2d31220608c0e182d3069a06356f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d707265656d7074696f6e2d6576656e742d6b696e64",
	},
	{
		name:       "signal-control preemption-cleared",
		ev:         model.PreemptionCleared{Base: gbase("asc-1", "asc")},
		ceType:     "openits.signal-control.preemption-cleared.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d31220608c0e182d3062a10636162696e65742d706f6c6c65722d3138014a1b30315445535445504f4348303030303030303030303030303030309a06356f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d707265656d7074696f6e2d6576656e742d6b696e64",
		identHex:   "0a056173632d31220608c0e182d3069a06356f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d707265656d7074696f6e2d6576656e742d6b696e64",
	},
	{
		name: "signal-control detector-report",
		ev: model.DetectorReport{Base: gbase("asc-1", "asc"),
			IntervalStart: goldenAt.Add(-30 * time.Second), IntervalDuration: 30500 * time.Millisecond,
			Readings: []model.DetectorReading{{Channel: 1, VolumeDelta: 42, OccupancyTenths: 125}}},
		ceType:     "openits.signal-control.detector-report.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d31120608a2e182d306181f220a0801182a2a0431322e352a0608c0e182d3063210636162696e65742d706f6c6c65722d3140014a1b30315445535445504f4348303030303030303030303030303030309a062f6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6465746563746f722d7265706f7274",
		identHex:   "0a056173632d31120608a2e182d306181f220a0801182a2a0431322e352a0608c0e182d3069a062f6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6465746563746f722d7265706f7274",
	},
	{
		name:       "signal-control phase-state-change (hr 1 phase-begin-green)",
		ev:         model.HighResEvent{Base: gbase("asc-1", "asc"), Code: 1, Param: 2},
		ceType:     "openits.signal-control.phase-state-change.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d3110021a1b30315445535445504f4348303030303030303030303030303030303a0608c0e182d3064210636162696e65742d706f6c6c65722d3150019a062e6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a70686173652d626567696e2d677265656ea2060f0a07696e6469616e61120408011002",
		identHex:   "0a056173632d3110023a0608c0e182d3069a062e6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a70686173652d626567696e2d677265656ea2060f0a07696e6469616e61120408011002",
	},
	{
		name:       "signal-control pedestrian-event (hr 21 ped-begin-walk)",
		ev:         model.HighResEvent{Base: gbase("asc-1", "asc"), Code: 21, Param: 4},
		ceType:     "openits.signal-control.pedestrian-event.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d311004221b30315445535445504f4348303030303030303030303030303030302a0608c0e182d3063210636162696e65742d706f6c6c65722d3140019a062b6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a7065642d626567696e2d77616c6ba2060f0a07696e6469616e61120408151004",
		identHex:   "0a056173632d3110042a0608c0e182d3069a062b6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a7065642d626567696e2d77616c6ba2060f0a07696e6469616e61120408151004",
	},
	{
		name:       "signal-control detector-transition (hr 82 vehicle-detector-on)",
		ev:         model.HighResEvent{Base: gbase("asc-1", "asc"), Code: 82, Param: 7},
		ceType:     "openits.signal-control.detector-transition.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d311a1b30315445535445504f4348303030303030303030303030303030303a0608c0e182d3064210636162696e65742d706f6c6c65722d31500158079a06306f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a76656869636c652d6465746563746f722d6f6ea2060f0a07696e6469616e61120408521007",
		identHex:   "0a056173632d313a0608c0e182d30658079a06306f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a76656869636c652d6465746563746f722d6f6ea2060f0a07696e6469616e61120408521007",
	},
	{
		// The call phase the adapter joined; channel 9 calls none, so its
		// phase-served is absent rather than 0.
		name: "signal-control detector-report with phase-served",
		ev: model.DetectorReport{Base: gbase("asc-1", "asc"),
			IntervalStart: goldenAt.Add(-900 * time.Second), IntervalDuration: 900 * time.Second,
			Readings: []model.DetectorReading{{Channel: 3, VolumeDelta: 17, OccupancyTenths: 40, PhaseServed: 2}, {Channel: 9, VolumeDelta: 0}}},
		ceType:     "openits.signal-control.detector-report.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d31120608bcda82d306188407220b0803100218112a03342e302209080918002a03302e302a0608c0e182d3063210636162696e65742d706f6c6c65722d3140014a1b30315445535445504f4348303030303030303030303030303030309a062f6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6465746563746f722d7265706f7274",
		identHex:   "0a056173632d31120608bcda82d306188407220b0803100218112a03342e302209080918002a03302e302a0608c0e182d3069a062f6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d6465746563746f722d7265706f7274",
	},
	{
		name:       "signal-control detector-transition with phase-served (hr 82)",
		ev:         model.HighResEvent{Base: gbase("asc-1", "asc"), Code: 82, Param: 31, PhaseServed: 8},
		ceType:     "openits.signal-control.detector-transition.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d311a1b30315445535445504f43483030303030303030303030303030303030083a0608c0e182d3064210636162696e65742d706f6c6c65722d315001581f9a06306f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a76656869636c652d6465746563746f722d6f6ea2060f0a07696e6469616e6112040852101f",
		identHex:   "0a056173632d3130083a0608c0e182d306581f9a06306f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a76656869636c652d6465746563746f722d6f6ea2060f0a07696e6469616e6112040852101f",
	},
	{
		name:       "signal-control overlap-change (hr 61 overlap-begin-green)",
		ev:         model.HighResEvent{Base: gbase("asc-1", "asc"), Code: 61, Param: 1},
		ceType:     "openits.signal-control.overlap-change.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d3110011a1b30315445535445504f434830303030303030303030303030303030220608c0e182d3062a10636162696e65742d706f6c6c65722d3138019a06306f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a6f7665726c61702d626567696e2d677265656ea2060f0a07696e6469616e611204083d1001",
		identHex:   "0a056173632d311001220608c0e182d3069a06306f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a6f7665726c61702d626567696e2d677265656ea2060f0a07696e6469616e611204083d1001",
	},
	{
		name:       "signal-control preemption-event (hr 102 preempt-call-on)",
		ev:         model.HighResEvent{Base: gbase("asc-1", "asc"), Code: 102, Param: 1},
		ceType:     "openits.signal-control.preemption-event.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d3110011a1b30315445535445504f4348303030303030303030303030303030302a0608c0e182d3063210636162696e65742d706f6c6c65722d3140019a062c6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a707265656d70742d63616c6c2d6f6ea2060f0a07696e6469616e61120408661001",
		identHex:   "0a056173632d3110012a0608c0e182d3069a062c6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a707265656d70742d63616c6c2d6f6ea2060f0a07696e6469616e61120408661001",
	},
	{
		name:       "signal-control unmapped-event (hr 200)",
		ev:         model.HighResEvent{Base: gbase("asc-1", "asc"), Code: 200, Param: 3},
		ceType:     "openits.signal-control.unmapped-event.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a0608c0e182d306121b30315445535445504f4348303030303030303030303030303030301a10636162696e65742d706f6c6c65722d31280132056173632d319a062e6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d756e6d61707065642d6576656e74a206100a07696e6469616e61120508c8011003",
		identHex:   "0a0608c0e182d30632056173632d319a062e6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a73632d756e6d61707065642d6576656e74a206100a07696e6469616e61120508c8011003",
	},
	{
		name:       "signal-control coordination-change (hr 150 cycle-local-zero)",
		ev:         model.HighResEvent{Base: gbase("asc-1", "asc"), Code: 150, Param: 5},
		ceType:     "openits.signal-control.coordination-change.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d31320608c0e182d3063a10636162696e65742d706f6c6c65722d31480192012d6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a6379636c652d6c6f63616c2d7a65726fa2011b30315445535445504f4348303030303030303030303030303030309a06356f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a636f6f72642d6379636c652d73746174652d6368616e6765a206100a07696e6469616e6112050896011005",
		identHex:   "0a056173632d31320608c0e182d30692012d6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a6379636c652d6c6f63616c2d7a65726f9a06356f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a636f6f72642d6379636c652d73746174652d6368616e6765a206100a07696e6469616e6112050896011005",
	},
	{
		name:       "signal-control coordination-change (hr 139 split 6)",
		ev:         model.HighResEvent{Base: gbase("asc-1", "asc"), Code: 139, Param: 22},
		ceType:     "openits.signal-control.coordination-change.v1",
		dataSchema: "https://schemas.open-its.org/openits-signal-control-events/2026-11-09/",
		dataHex:    "0a056173632d311006320608c0e182d3063a10636162696e65742d706f6c6c65722d314801800116a2011b30315445535445504f4348303030303030303030303030303030309a063a6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a636f6f72642d70726f6772616d6d65642d73706c69742d6368616e6765a206100a07696e6469616e611205088b011016",
		identHex:   "0a056173632d311006320608c0e182d3068001169a063a6f70656e6974732d7369676e616c2d636f6e74726f6c2d74797065733a636f6f72642d70726f6772616d6d65642d73706c69742d6368616e6765a206100a07696e6469616e611205088b011016",
	},
	{
		name:       "dms mode-changed (display axis)",
		ev:         model.DMSDisplayStateChanged{Base: gbase("dms-1", "dms"), From: model.DisplayNormal, To: model.DisplayBlank},
		ceType:     "openits.dms.mode-changed.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-mode-events/2026-11-16/",
		dataHex:    "0a05646d732d312a0608c0e182d3063210636162696e65742d706f6c6c65722d3140015a1b30315445535445504f434830303030303030303030303030303030621d6f70656e6974732d646d732d74797065733a6d6f64652d6e6f726d616c6a1c6f70656e6974732d646d732d74797065733a6d6f64652d626c616e6b9a06256f70656e6974732d646d732d74797065733a646d732d6d6f64652d6576656e742d6b696e64",
		identHex:   "0a05646d732d312a0608c0e182d306621d6f70656e6974732d646d732d74797065733a6d6f64652d6e6f726d616c6a1c6f70656e6974732d646d732d74797065733a6d6f64652d626c616e6b9a06256f70656e6974732d646d732d74797065733a646d732d6d6f64652d6576656e742d6b696e64",
	},
	{
		name: "dms fault-raised",
		ev: model.FaultRaised{Base: gbase("dms-1", "dms"), FaultID: "pixel-row-3", FirstObserved: gFirst,
			Severity: model.SeverityMinor, Category: model.CategoryPixel},
		ceType:     "openits.dms.fault-raised.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a05646d732d31120b706978656c2d726f772d3318022a0608c0e182d3063210636162696e65742d706f6c6c65722d314001521b30315445535445504f434830303030303030303030303030303030620608908d82d3069a06216f70656e6974732d646d732d74797065733a646d732d6661756c742d706978656c",
		identHex:   "0a05646d732d31120b706978656c2d726f772d3318022a0608c0e182d306620608908d82d3069a06216f70656e6974732d646d732d74797065733a646d732d6661756c742d706978656c",
	},
	{
		name:       "dms fault-cleared",
		ev:         model.FaultCleared{Base: gbase("dms-1", "dms"), FaultID: "pixel-row-3", Category: model.CategoryPixel, FirstObserved: gFirst},
		ceType:     "openits.dms.fault-cleared.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a05646d732d31120b706978656c2d726f772d331a0608c0e182d3062210636162696e65742d706f6c6c65722d3130013a1b30315445535445504f434830303030303030303030303030303030420608908d82d3069a06216f70656e6974732d646d732d74797065733a646d732d6661756c742d706978656c",
		identHex:   "0a05646d732d31120b706978656c2d726f772d331a0608c0e182d306420608908d82d3069a06216f70656e6974732d646d732d74797065733a646d732d6661756c742d706978656c",
	},
	{
		name: "cctv fault-raised",
		ev: model.FaultRaised{Base: gbase("cam-03", "cctv"), FaultID: "video-loss", FirstObserved: gFirst,
			Severity: model.SeverityMajor, Category: model.CategoryCommunication},
		ceType:     "openits.cctv.fault-raised.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a0663616d2d3033120a766964656f2d6c6f737318032a0608c0e182d3063210636162696e65742d706f6c6c65722d314001521b30315445535445504f434830303030303030303030303030303030620608908d82d3069a06236f70656e6974732d636374762d74797065733a636374762d6661756c742d636f6d6d73",
		identHex:   "0a0663616d2d3033120a766964656f2d6c6f737318032a0608c0e182d306620608908d82d3069a06236f70656e6974732d636374762d74797065733a636374762d6661756c742d636f6d6d73",
	},
	{
		name:       "cctv fault-cleared",
		ev:         model.FaultCleared{Base: gbase("cam-03", "cctv"), FaultID: "video-loss", Category: model.CategoryCommunication, FirstObserved: gFirst},
		ceType:     "openits.cctv.fault-cleared.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a0663616d2d3033120a766964656f2d6c6f73731a0608c0e182d3062210636162696e65742d706f6c6c65722d3130013a1b30315445535445504f434830303030303030303030303030303030420608908d82d3069a06236f70656e6974732d636374762d74797065733a636374762d6661756c742d636f6d6d73",
		identHex:   "0a0663616d2d3033120a766964656f2d6c6f73731a0608c0e182d306420608908d82d3069a06236f70656e6974732d636374762d74797065733a636374762d6661756c742d636f6d6d73",
	},
	{
		name: "traffic-sensor fault-raised",
		ev: model.FaultRaised{Base: gbase("ts-01", "traffic-sensor"), FaultID: "rf-degraded", FirstObserved: gFirst,
			Severity: model.SeverityMinor, Category: model.CategoryPower},
		ceType:     "openits.traffic-sensor.fault-raised.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a0574732d3031120b72662d646567726164656418022a0608c0e182d3063210636162696e65742d706f6c6c65722d314001521b30315445535445504f434830303030303030303030303030303030620608908d82d3069a06376f70656e6974732d747261666669632d73656e736f722d74797065733a747261666669632d73656e736f722d6661756c742d706f776572",
		identHex:   "0a0574732d3031120b72662d646567726164656418022a0608c0e182d306620608908d82d3069a06376f70656e6974732d747261666669632d73656e736f722d74797065733a747261666669632d73656e736f722d6661756c742d706f776572",
	},
	{
		name:       "traffic-sensor fault-cleared",
		ev:         model.FaultCleared{Base: gbase("ts-01", "traffic-sensor"), FaultID: "rf-degraded", Category: model.CategoryPower, FirstObserved: gFirst},
		ceType:     "openits.traffic-sensor.fault-cleared.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a0574732d3031120b72662d64656772616465641a0608c0e182d3062210636162696e65742d706f6c6c65722d3130013a1b30315445535445504f434830303030303030303030303030303030420608908d82d3069a06376f70656e6974732d747261666669632d73656e736f722d74797065733a747261666669632d73656e736f722d6661756c742d706f776572",
		identHex:   "0a0574732d3031120b72662d64656772616465641a0608c0e182d306420608908d82d3069a06376f70656e6974732d747261666669632d73656e736f722d74797065733a747261666669632d73656e736f722d6661756c742d706f776572",
	},
	{
		name: "perception fault-raised",
		// Blockage is the archetypal lidar fault and the domain has no category
		// for it, so this golden pins the FALLBACK path rather than dressing up
		// a mapping that does not exist. Mapping it to CategoryEnvironment would
		// have produced perception-fault-temperature — a confident, wrong claim
		// about a sensor that is dirty, not hot.
		ev: model.FaultRaised{Base: gbase("lidar-01", "perception"), FaultID: "blockage", FirstObserved: gFirst,
			Severity: model.SeverityMajor, Category: model.CategoryUnknown},
		ceType:     "openits.perception.fault-raised.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a086c696461722d30311208626c6f636b61676518032a0608c0e182d3063210636162696e65742d706f6c6c65722d314001521b30315445535445504f434830303030303030303030303030303030620608908d82d3069a06346f70656e6974732d70657263657074696f6e2d74797065733a70657263657074696f6e2d6661756c742d6576656e742d6b696e64",
		identHex:   "0a086c696461722d30311208626c6f636b61676518032a0608c0e182d306620608908d82d3069a06346f70656e6974732d70657263657074696f6e2d74797065733a70657263657074696f6e2d6661756c742d6576656e742d6b696e64",
	},
	{
		name:       "perception fault-cleared",
		ev:         model.FaultCleared{Base: gbase("lidar-01", "perception"), FaultID: "blockage", Category: model.CategoryUnknown, FirstObserved: gFirst},
		ceType:     "openits.perception.fault-cleared.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a086c696461722d30311208626c6f636b6167651a0608c0e182d3062210636162696e65742d706f6c6c65722d3130013a1b30315445535445504f434830303030303030303030303030303030420608908d82d3069a06346f70656e6974732d70657263657074696f6e2d74797065733a70657263657074696f6e2d6661756c742d6576656e742d6b696e64",
		identHex:   "0a086c696461722d30311208626c6f636b6167651a0608c0e182d306420608908d82d3069a06346f70656e6974732d70657263657074696f6e2d74797065733a70657263657074696f6e2d6661756c742d6576656e742d6b696e64",
	},
	{
		name: "cctv mode-changed",
		ev: model.CCTVControlModeChanged{
			Base: gbase("cam-03", "cctv"),
			From: model.CCTVControlCentral, To: model.CCTVControlLocal,
		},
		ceType:     "openits.cctv.mode-changed.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-mode-events/2026-11-16/",
		dataHex:    "0a0663616d2d30332a0608c0e182d3063210636162696e65742d706f6c6c65722d3140015a1b30315445535445504f43483030303030303030303030303030303062276f70656e6974732d636374762d74797065733a636374762d636f6e74726f6c2d63656e7472616c6a256f70656e6974732d636374762d74797065733a636374762d636f6e74726f6c2d6c6f63616c9a06276f70656e6974732d636374762d74797065733a636374762d6d6f64652d6576656e742d6b696e64",
		identHex:   "0a0663616d2d30332a0608c0e182d30662276f70656e6974732d636374762d74797065733a636374762d636f6e74726f6c2d63656e7472616c6a256f70656e6974732d636374762d74797065733a636374762d636f6e74726f6c2d6c6f63616c9a06276f70656e6974732d636374762d74797065733a636374762d6d6f64652d6576656e742d6b696e64",
	},
	{
		name: "cctv tour-state-changed",
		ev: model.CCTVTourStateChanged{
			Base: gbase("cam-03", "cctv"), TourID: 4,
			From: model.TourRunning, To: model.TourPaused,
		},
		ceType:     "openits.cctv.tour-state-changed.v1",
		dataSchema: "https://schemas.open-its.org/openits-cctv-events/2026-10-13/",
		dataHex:    "0804100118022210636162696e65742d706f6c6c65722d312a0608c0e182d3063801420663616d2d30334a1b30315445535445504f4348303030303030303030303030303030309a062a6f70656e6974732d636374762d74797065733a636374762d746f75722d73746174652d6368616e676564",
		identHex:   "0804100118022a0608c0e182d306420663616d2d30339a062a6f70656e6974732d636374762d74797065733a636374762d746f75722d73746174652d6368616e676564",
	},
	{
		name: "perception zone-incident-detected",
		ev: model.ZoneIncidentDetected{
			Base: gbase("lidar-01", "perception"),
			ZoneIncident: model.ZoneIncident{
				IncidentID: "i-1", ZoneID: "zone-a",
				Type: model.IncidentWrongWayVehicle, Severity: model.IncidentMajor,
				ObjectClass: model.ObjectTruck, ConfidencePercent: 92,
				SpeedHundredthsKPH: 4250, SpeedReported: true,
				TrackID: 7, TrackEpoch: 2,
			},
		},
		ceType:     "openits.perception.zone-incident-detected.v1",
		dataSchema: "https://schemas.open-its.org/openits-perception-events/2026-10-13/",
		dataHex:    "0a03692d3112067a6f6e652d611a336f70656e6974732d70657263657074696f6e2d74797065733a696e636964656e742d77726f6e672d7761792d76656869636c6520022807321a6f70656e6974732d74797065733a6f626a6563742d747275636b4a0534322e3530505c5a10636162696e65742d706f6c6c65722d31620608c0e182d30670017a086c696461722d303180010292011b30315445535445504f4348303030303030303030303030303030309a06336f70656e6974732d70657263657074696f6e2d74797065733a7063702d7a6f6e652d696e636964656e742d6465746563746564",
		identHex:   "0a03692d3112067a6f6e652d611a336f70656e6974732d70657263657074696f6e2d74797065733a696e636964656e742d77726f6e672d7761792d76656869636c6520022807321a6f70656e6974732d74797065733a6f626a6563742d747275636b4a0534322e3530505c620608c0e182d3067a086c696461722d30318001029a06336f70656e6974732d70657263657074696f6e2d74797065733a7063702d7a6f6e652d696e636964656e742d6465746563746564",
	},
	{
		name: "perception zone-incident-updated",
		ev: model.ZoneIncidentUpdated{
			Base: gbase("lidar-01", "perception"), IncidentID: "i-1", ZoneID: "zone-a",
			Severity: model.IncidentIntermediate, ConfidencePercent: 71,
		},
		ceType:     "openits.perception.zone-incident-updated.v1",
		dataSchema: "https://schemas.open-its.org/openits-perception-events/2026-10-13/",
		dataHex:    "0a03692d3112067a6f6e652d61180128473210636162696e65742d706f6c6c65722d313a0608c0e182d306480152086c696461722d30316a1b30315445535445504f4348303030303030303030303030303030309a06326f70656e6974732d70657263657074696f6e2d74797065733a7063702d7a6f6e652d696e636964656e742d75706461746564",
		identHex:   "0a03692d3112067a6f6e652d61180128473a0608c0e182d30652086c696461722d30319a06326f70656e6974732d70657263657074696f6e2d74797065733a7063702d7a6f6e652d696e636964656e742d75706461746564",
	},
	{
		name: "perception zone-incident-cleared",
		ev: model.ZoneIncidentCleared{
			Base: gbase("lidar-01", "perception"), IncidentID: "i-1", ZoneID: "zone-a",
		},
		ceType:     "openits.perception.zone-incident-cleared.v1",
		dataSchema: "https://schemas.open-its.org/openits-perception-events/2026-10-13/",
		dataHex:    "0a03692d3112067a6f6e652d612210636162696e65742d706f6c6c65722d312a0608c0e182d306380142086c696461722d30314a1b30315445535445504f4348303030303030303030303030303030309a06326f70656e6974732d70657263657074696f6e2d74797065733a7063702d7a6f6e652d696e636964656e742d636c6561726564",
		identHex:   "0a03692d3112067a6f6e652d612a0608c0e182d30642086c696461722d30319a06326f70656e6974732d70657263657074696f6e2d74797065733a7063702d7a6f6e652d696e636964656e742d636c6561726564",
	},
	{
		name: "perception zone-interval-report",
		ev: model.ZoneIntervalReport{
			Base:             gbase("lidar-01", "perception"),
			IntervalStart:    goldenAt.Add(-time.Minute),
			IntervalDuration: 60 * time.Second,
			Zones: []model.ZoneMeasurement{{
				ZoneID: "zone-a", CrossedVolume: 40, ObservedCount: 42,
				OccupancyTenths: 310, SpeedAvgHundredthsKPH: 5125, SpeedReported: true,
				CrossedClassCounts:  []model.ZoneClassCount{{Class: model.ObjectPassengerVehicle, Count: 36}, {Class: model.ObjectTruck, Count: 4}},
				ObservedClassCounts: []model.ZoneClassCount{{Class: model.ObjectPassengerVehicle, Count: 38}, {Class: model.ObjectTruck, Count: 4}},
			}},
		},
		ceType:     "openits.perception.zone-interval-report.v1",
		dataSchema: "https://schemas.open-its.org/openits-perception-events/2026-10-13/",
		dataHex:    "0a670a067a6f6e652d6112060884e182d306183c220535312e32352a2a0a266f70656e6974732d74797065733a6f626a6563742d70617373656e6765722d76656869636c6510242a1e0a1a6f70656e6974732d74797065733a6f626a6563742d747275636b100430281210636162696e65742d706f6c6c65722d311a0608c0e182d306280132086c696461722d30313a1b30315445535445504f4348303030303030303030303030303030309a06316f70656e6974732d70657263657074696f6e2d74797065733a7063702d7a6f6e652d696e74657276616c2d7265706f7274",
		identHex:   "0a670a067a6f6e652d6112060884e182d306183c220535312e32352a2a0a266f70656e6974732d74797065733a6f626a6563742d70617373656e6765722d76656869636c6510242a1e0a1a6f70656e6974732d74797065733a6f626a6563742d747275636b100430281a0608c0e182d30632086c696461722d30319a06316f70656e6974732d70657263657074696f6e2d74797065733a7063702d7a6f6e652d696e74657276616c2d7265706f7274",
	},
	{
		// Same facet, same interval, different service: v0.3.0 moved
		// observed-count and occupancy-percent here. The perception golden
		// above no longer carries either leaf, so the pair of goldens is what
		// proves the split landed rather than lost data.
		name: "zone-occupancy interval report",
		ev: model.ZoneOccupancyIntervalReport{
			Base:             gbase("lidar-01", "perception"),
			IntervalStart:    goldenAt.Add(-time.Minute),
			IntervalDuration: 60 * time.Second,
			Zones: []model.ZoneMeasurement{{
				ZoneID: "zone-a", CrossedVolume: 40, ObservedCount: 42,
				OccupancyTenths: 310, SpeedAvgHundredthsKPH: 5125, SpeedReported: true,
				CrossedClassCounts:  []model.ZoneClassCount{{Class: model.ObjectPassengerVehicle, Count: 36}, {Class: model.ObjectTruck, Count: 4}},
				ObservedClassCounts: []model.ZoneClassCount{{Class: model.ObjectPassengerVehicle, Count: 38}, {Class: model.ObjectTruck, Count: 4}},
			}},
		},
		ceType:     "openits.zone-occupancy.zone-occupancy-interval-report.v1",
		dataSchema: "https://schemas.open-its.org/openits-zone-occupancy-events/2026-10-16/",
		dataHex:    "0a660a067a6f6e652d6112060884e182d306183c202a2a0433312e303a2a0a266f70656e6974732d74797065733a6f626a6563742d70617373656e6765722d76656869636c6510263a1e0a1a6f70656e6974732d74797065733a6f626a6563742d747275636b10041210636162696e65742d706f6c6c65722d311a0608c0e182d306280132086c696461722d30313a1b30315445535445504f4348303030303030303030303030303030309a063f6f70656e6974732d7a6f6e652d6f63637570616e63792d74797065733a7a6f632d7a6f6e652d6f63637570616e63792d696e74657276616c2d7265706f7274",
		identHex:   "0a660a067a6f6e652d6112060884e182d306183c202a2a0433312e303a2a0a266f70656e6974732d74797065733a6f626a6563742d70617373656e6765722d76656869636c6510263a1e0a1a6f70656e6974732d74797065733a6f626a6563742d747275636b10041a0608c0e182d30632086c696461722d30319a063f6f70656e6974732d7a6f6e652d6f63637570616e63792d74797065733a7a6f632d7a6f6e652d6f63637570616e63792d696e74657276616c2d7265706f7274",
	},
	{
		name: "traffic-sensor interval report",
		ev: model.TrafficIntervalReport{
			Base:             gbase("ts-01", "traffic-sensor"),
			IntervalStart:    goldenAt.Add(-time.Minute),
			IntervalDuration: 60 * time.Second,
			Lanes: []model.LaneMeasurement{{
				LaneID: 1, Volume: 42, OccupancyTenths: 125,
				SpeedAvgHundredthsKPH: 8850, SpeedReported: true,
				ClassVolumes: []model.LaneClassVolume{{ClassID: 2, Volume: 30}},
				Quality:      model.QualityValid,
			}, {
				// Second lane exercises the unreported-speed path, which must
				// stay absent rather than render as stopped traffic.
				LaneID: 2, Volume: 7, OccupancyTenths: 20, Quality: model.QualityUnknown,
			}},
		},
		ceType:     "openits.traffic-sensor.traffic-interval-report.v1",
		dataSchema: "https://schemas.open-its.org/openits-traffic-sensor-events/2026-10-13/",
		dataHex:    "0a23080122040802101e483c52060884e182d3065a0431322e356a0538382e3530702a78000a130802483c52060884e182d3065a03322e3070071210636162696e65742d706f6c6c65722d311a0608c0e182d3062801320574732d30313a1b30315445535445504f4348303030303030303030303030303030309a06376f70656e6974732d747261666669632d73656e736f722d74797065733a74732d747261666669632d696e74657276616c2d7265706f7274",
		identHex:   "0a23080122040802101e483c52060884e182d3065a0431322e356a0538382e3530702a78000a130802483c52060884e182d3065a03322e3070071a0608c0e182d306320574732d30319a06376f70656e6974732d747261666669632d73656e736f722d74797065733a74732d747261666669632d696e74657276616c2d7265706f7274",
	},
	{
		name: "dms message-activation-failed",
		ev: model.DMSMessageActivationFailed{Base: gbase("dms-1", "dms"),
			MemoryType: model.MemoryChangeable, Slot: 7,
			Error: model.SyntaxErrorFontNotFound, ErrorPosition: 12},
		ceType: "openits.dms.message-activation-failed.v1",
		// The v0.4.0 revision bump moves only ce-dataschema; the payload
		// bytes are untouched because the phase leaf added at 2026-08-23 is
		// additive with `activate` at proto default 0 — this event always
		// described activation, and absent-on-the-wire still does.
		dataSchema: "https://schemas.open-its.org/openits-dms-events/2026-11-16/",
		dataHex:    "080210072210636162696e65742d706f6c6c65722d312a0608c0e182d30638014205646d732d314a336f70656e6974732d646d732d74797065733a61637469766174696f6e2d6572726f722d666f6e742d6e6f742d646566696e6564500c621b30315445535445504f4348303030303030303030303030303030309a062f6f70656e6974732d646d732d74797065733a646d732d6d6573736167652d61637469766174696f6e2d6661696c6564",
		identHex:   "080210072a0608c0e182d3064205646d732d314a336f70656e6974732d646d732d74797065733a61637469766174696f6e2d6572726f722d666f6e742d6e6f742d646566696e6564500c9a062f6f70656e6974732d646d732d74797065733a646d732d6d6573736167652d61637469766174696f6e2d6661696c6564",
	},
	{
		name: "dms message-changed",
		ev: model.DMSMessageChanged{Base: gbase("dms-1", "dms"),
			FromMemoryType: model.MemoryChangeable, FromSlot: 4,
			FromText: "[jl3]ROAD WORK", FromCRC: 0xBEEF,
			ToMemoryType: model.MemoryChangeable, ToSlot: 7,
			ToText: "[jl3]CRASH AHEAD", ToCRC: 0x1234,
			Trigger: model.TriggerCommand},
		ceType:     "openits.dms.message-changed.v1",
		dataSchema: "https://schemas.open-its.org/openits-dms-events/2026-11-16/",
		// FromCRC (0xBEEF) appears nowhere below — the wire has no prior-crc
		// leaf, and the golden proves the drop stays a drop.
		dataHex:  "080210071a105b6a6c335d435241534820414845414420b4242a1e6f70656e6974732d74797065733a747269676765722d6f70657261746f7230023804420e5b6a6c335d524f414420574f524b4a10636162696e65742d706f6c6c65722d31520608c0e182d30660016a05646d732d31721b30315445535445504f4348303030303030303030303030303030309a06256f70656e6974732d646d732d74797065733a646d732d6d6573736167652d6368616e676564",
		identHex: "080210071a105b6a6c335d435241534820414845414420b4242a1e6f70656e6974732d74797065733a747269676765722d6f70657261746f7230023804420e5b6a6c335d524f414420574f524b520608c0e182d3066a05646d732d319a06256f70656e6974732d646d732d74797065733a646d732d6d6573736167652d6368616e676564",
	},
	{
		name: "dms sign-status-report",
		ev: model.DMSSignStatusReport{Base: gbase("dms-1", "dms"),
			DMSEnvironment: model.DMSEnvironment{
				BrightnessPercent: 62, BrightnessReported: true,
				AmbientLightPercent: 71, AmbientLightReported: true,
				CabinetTempDeciC: 415, CabinetTempReported: true,
				FaceTempDeciC: -75, FaceTempReported: true,
				// Reported-but-false exercises the documented wire limit: a
				// false boolean is proto3-absent, so the bytes below carry no
				// door leaf even though the sensor answered.
				DoorOpen: false, DoorReported: true,
			}},
		ceType:     "openits.dms.sign-status-report.v1",
		dataSchema: "https://schemas.open-its.org/openits-dms-events/2026-11-16/",
		dataHex:    "103e18472a0434312e3532042d372e3540005a10636162696e65742d706f6c6c65722d31620608c0e182d30670017a05646d732d3182011b30315445535445504f4348303030303030303030303030303030309a06286f70656e6974732d646d732d74797065733a646d732d7369676e2d7374617475732d7265706f7274",
		identHex:   "103e18472a0434312e3532042d372e354000620608c0e182d3067a05646d732d319a06286f70656e6974732d646d732d74797065733a646d732d7369676e2d7374617475732d7265706f7274",
	},
	{
		name: "reversible-lane gate-status-changed",
		ev: model.GateStatusChanged{Base: gbase("acs-1", "acs"),
			GateID: "WG-1", Position: model.GatePositionOpening, PreviousPosition: model.GatePositionClosed,
			Mode: model.GateModeManual, PreviousMode: model.GateModeAuto},
		ceType:     "openits.reversible-lane.gate-status-changed.v1",
		dataSchema: "https://schemas.open-its.org/openits-reversible-lane-events/2026-11-14/",
		// Decoded field-by-field: gate_id WG-1, position OPENING, previous CLOSED,
		// previous_operating_mode automatic, interlock_bypassed false (new),
		// operating_mode manual, sequence 1, source acs-1.
		dataHex:  "0a0457472d3110021a416f70656e6974732d72657665727369626c652d6c616e652d74797065733a72657665727369626c652d6c616e652d676174652d6d6f64652d6175746f6d6174696330003a10636162696e65742d706f6c6c65722d31420608c0e182d306523e6f70656e6974732d72657665727369626c652d6c616e652d74797065733a72657665727369626c652d6c616e652d676174652d6d6f64652d6d616e75616c60036801721b30315445535445504f4348303030303030303030303030303030307a056163732d319a06346f70656e6974732d72657665727369626c652d6c616e652d74797065733a726c2d676174652d7374617475732d6368616e676564",
		identHex: "0a0457472d3110021a416f70656e6974732d72657665727369626c652d6c616e652d74797065733a72657665727369626c652d6c616e652d676174652d6d6f64652d6175746f6d617469633000420608c0e182d306523e6f70656e6974732d72657665727369626c652d6c616e652d74797065733a72657665727369626c652d6c616e652d676174652d6d6f64652d6d616e75616c60037a056163732d319a06346f70656e6974732d72657665727369626c652d6c616e652d74797065733a726c2d676174652d7374617475732d6368616e676564",
	},
	{
		name: "reversible-lane fault-raised",
		ev: model.FaultRaised{Base: gbase("acs-1", "acs"), FaultID: "gate/WG-1/failed-to-close",
			Severity: model.SeverityMajor, Category: model.CategoryCabinet, Description: "gate failed to close", FirstObserved: gFirst,
			Type: model.FaultTypeGateFailedToClose, GateID: "WG-1"},
		ceType:     "openits.reversible-lane.fault-raised.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a056163732d311219676174652f57472d312f6661696c65642d746f2d636c6f73651803221467617465206661696c656420746f20636c6f73652a0608c0e182d3063210636162696e65742d706f6c6c65722d314001521b30315445535445504f4348303030303030303030303030303030305a370a2f6f70656e6974732d72657665727369626c652d6c616e652d74797065733a726c2d636f6d706f6e656e742d67617465120457472d31620608908d82d3069a06486f70656e6974732d72657665727369626c652d6c616e652d74797065733a72657665727369626c652d6c616e652d6661756c742d676174652d6661696c65642d746f2d636c6f7365",
		identHex:   "0a056163732d311219676174652f57472d312f6661696c65642d746f2d636c6f73651803221467617465206661696c656420746f20636c6f73652a0608c0e182d3065a370a2f6f70656e6974732d72657665727369626c652d6c616e652d74797065733a726c2d636f6d706f6e656e742d67617465120457472d31620608908d82d3069a06486f70656e6974732d72657665727369626c652d6c616e652d74797065733a72657665727369626c652d6c616e652d6661756c742d676174652d6661696c65642d746f2d636c6f7365",
	},
	{
		name: "reversible-lane fault-cleared",
		ev: model.FaultCleared{Base: gbase("acs-1", "acs"), FaultID: "gate/WG-1/failed-to-close", Category: model.CategoryCabinet, FirstObserved: gFirst,
			Type: model.FaultTypeGateFailedToClose, GateID: "WG-1"},
		ceType:     "openits.reversible-lane.fault-cleared.v1",
		dataSchema: "https://schemas.open-its.org/openits-common-fault-events/2026-11-16/",
		dataHex:    "0a056163732d311219676174652f57472d312f6661696c65642d746f2d636c6f73651a0608c0e182d3062210636162696e65742d706f6c6c65722d3130013a1b30315445535445504f434830303030303030303030303030303030420608908d82d3064a370a2f6f70656e6974732d72657665727369626c652d6c616e652d74797065733a726c2d636f6d706f6e656e742d67617465120457472d319a06486f70656e6974732d72657665727369626c652d6c616e652d74797065733a72657665727369626c652d6c616e652d6661756c742d676174652d6661696c65642d746f2d636c6f7365",
		identHex:   "0a056163732d311219676174652f57472d312f6661696c65642d746f2d636c6f73651a0608c0e182d306420608908d82d3064a370a2f6f70656e6974732d72657665727369626c652d6c616e652d74797065733a726c2d636f6d706f6e656e742d67617465120457472d319a06486f70656e6974732d72657665727369626c652d6c616e652d74797065733a72657665727369626c652d6c616e652d6661756c742d676174652d6661696c65642d746f2d636c6f7365",
	},
}

// TestGoldens pins the exact bytes every mapped event encodes to.
//
// Byte-exact rather than field-by-field on purpose: these bytes ARE the wire
// contract, and a field-level assertion would pass through a proto field
// renumbering that silently changes what consumers receive. A diff here means
// either the mapping changed or the models module moved under us, and both
// deserve a human decision (ADR 0008; the wire-emitter skill's pin-bump rule).
//
// The hex was generated by TestPrintGoldens, but every case was verified by
// decoding it and reading the result against its fixture before being pasted.
// Regenerating without that step turns a golden into a record of whatever the
// code happened to do, which is worse than no golden at all — it looks like
// coverage.
//
// Each case uses a FRESH emitter, so sequence is always 1 and the bytes are
// reproducible.
func TestGoldens(t *testing.T) {
	for _, c := range goldenCases {
		t.Run(c.name, func(t *testing.T) {
			enc, ok, err := New("cabinet-poller-1", testEpoch).Encode(c.ev)
			if err != nil || !ok {
				t.Fatalf("Encode: ok=%v err=%v", ok, err)
			}
			if enc.CEType != c.ceType {
				t.Errorf("ce-type = %q, want %q", enc.CEType, c.ceType)
			}
			if enc.ContentType != "application/protobuf" {
				t.Errorf("content-type = %q", enc.ContentType)
			}
			if enc.DataSchema != c.dataSchema {
				t.Errorf("ce-dataschema = %q, want %q", enc.DataSchema, c.dataSchema)
			}
			if got := hex.EncodeToString(enc.Data); got != c.dataHex {
				t.Errorf("payload bytes changed:\n got %s\nwant %s", got, c.dataHex)
			}
			// The identity projection is pinned separately. It feeds ce-id, so
			// a change here silently changes the id of every event of this
			// type — invisible in the payload goldens, which would still pass.
			if got := hex.EncodeToString(enc.Identity); got != c.identHex {
				t.Errorf("identity bytes changed:\n got %s\nwant %s", got, c.identHex)
			}
			// And the bytes must still be a valid message of the expected type.
			if _, err := unmarshalFor(c.ceType, enc.Data); err != nil {
				t.Errorf("payload does not decode: %v", err)
			}
		})
	}
}

func TestGoldensCoverEveryCEType(t *testing.T) {
	// A mapped ce-type with no golden is an unpinned wire contract. Catching
	// that here is what stops the golden set silently lagging the mapping.
	covered := make(map[string]bool)
	for _, c := range goldenCases {
		covered[c.ceType] = true
	}
	for _, ceType := range New("x", testEpoch).CETypes() {
		if !covered[ceType] {
			t.Errorf("ce-type %q has no golden fixture", ceType)
		}
	}
}

// TestPrintGoldens regenerates the hex above. Run it with
// PRINT_GOLDENS=1 go test ./internal/wire/openits -run TestPrintGoldens -v,
// and READ the decoded form it prints against each fixture before pasting.
// It is a tool, not a test.
func TestPrintGoldens(t *testing.T) {
	if os.Getenv("PRINT_GOLDENS") == "" {
		t.Skip("generator; set PRINT_GOLDENS=1 to run it")
	}
	for _, c := range goldenCases {
		enc, ok, err := New("cabinet-poller-1", testEpoch).Encode(c.ev)
		if err != nil || !ok {
			t.Fatalf("%s: ok=%v err=%v", c.name, ok, err)
		}
		msg, err := unmarshalFor(c.ceType, enc.Data)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		t.Logf("\n=== %s\n  ceType:     %s\n  dataSchema: %s\n  dataHex:    %s\n  identHex:   %s\n  decoded: %s",
			c.name, enc.CEType, enc.DataSchema,
			hex.EncodeToString(enc.Data), hex.EncodeToString(enc.Identity),
			prototext.Format(msg))
	}
}

func unmarshalFor(ceType string, b []byte) (proto.Message, error) {
	m := emptyMessageFor(ceType)
	if err := proto.Unmarshal(b, m); err != nil {
		return nil, err
	}
	return m, nil
}

func emptyMessageFor(ceType string) proto.Message {
	// The shared families match by suffix rather than by exhaustive ce-type.
	// fault-raised/cleared and mode-changed are declared once upstream and
	// reused across every service, so an exhaustive list here would need a new
	// case per service for a message shape that never changes — and forgetting
	// one panics the generator rather than failing a mapping.
	switch {
	case strings.HasSuffix(ceType, ".mode-changed.v1"):
		return &commonv1.ModeChanged{}
	case strings.HasSuffix(ceType, ".fault-raised.v1"):
		return &commonv1.FaultRaised{}
	case strings.HasSuffix(ceType, ".fault-cleared.v1"):
		return &commonv1.FaultCleared{}
	case strings.HasSuffix(ceType, ".comm-health-event.v1"):
		return &commonv1.CommHealthEvent{}
	}
	switch ceType {
	case "openits.dms.message-changed.v1":
		return &dmsv1.MessageChanged{}
	case "openits.dms.sign-status-report.v1":
		return &dmsv1.SignStatusReport{}
	case "openits.traffic-sensor.traffic-interval-report.v1":
		return &tsv1.TrafficIntervalReport{}
	case "openits.perception.zone-incident-detected.v1":
		return &pcpv1.ZoneIncidentDetected{}
	case "openits.perception.zone-incident-updated.v1":
		return &pcpv1.ZoneIncidentUpdated{}
	case "openits.perception.zone-incident-cleared.v1":
		return &pcpv1.ZoneIncidentCleared{}
	case "openits.perception.zone-interval-report.v1":
		return &pcpv1.ZoneIntervalReport{}
	case "openits.zone-occupancy.zone-occupancy-interval-report.v1":
		return &zocv1.ZoneOccupancyIntervalReport{}
	case "openits.cctv.tour-state-changed.v1":
		return &cctvv1.TourStateChanged{}
	case "openits.signal-control.cabinet-output-changed.v1":
		return &scv1.CabinetOutputChanged{}
	case "openits.signal-control.plan-applied.v1":
		return &scv1.PlanApplied{}
	case "openits.signal-control.phase-state-change.v1":
		return &scv1.PhaseStateChange{}
	case "openits.signal-control.pedestrian-event.v1":
		return &scv1.PedestrianEvent{}
	case "openits.signal-control.detector-transition.v1":
		return &scv1.DetectorTransition{}
	case "openits.signal-control.overlap-change.v1":
		return &scv1.OverlapChange{}
	case "openits.signal-control.preemption-event.v1":
		return &scv1.PreemptionEvent{}
	case "openits.signal-control.unmapped-event.v1":
		return &scv1.UnmappedEvent{}
	case "openits.signal-control.coordination-change.v1":
		return &scv1.CoordinationChange{}
	case "openits.signal-control.operational-status-report.v1":
		return &scv1.OperationalStatusReport{}
	case "openits.signal-control.preemption-activated.v1":
		return &scv1.PreemptionActivated{}
	case "openits.signal-control.preemption-cleared.v1":
		return &scv1.PreemptionCleared{}
	case "openits.signal-control.detector-report.v1":
		return &scv1.DetectorReport{}
	case "openits.dms.message-activation-failed.v1":
		return &dmsv1.MessageActivationFailed{}
	case "openits.reversible-lane.gate-status-changed.v1":
		return &rlv1.GateStatusChanged{}
	default:
		panic("no message type for ce-type " + ceType)
	}
}
