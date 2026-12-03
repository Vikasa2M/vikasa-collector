package cameleon

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Vikasa2M/vikasa-collector/internal/vendors/cameleon/gesrtp"
	"github.com/Vikasa2M/vikasa-collector/sdk/adapter"
	"github.com/Vikasa2M/vikasa-collector/sdk/model"
)

var acsDescriptor = adapter.Descriptor{
	Vendor: "cameleon", DeviceKind: "acs", Caps: adapter.CapState,
}

// wordClient is the read surface the ACS adapter needs from SRTP.
// Production dials lazily; tests inject a static block.
type wordClient interface {
	ReadWords(ctx context.Context, memType byte, address1Based, count int) ([]uint16, error)
	Close() error
}

type gateCfg struct {
	id   string
	kind model.GateKind
	dsw  int
}

type cabinetCfg struct {
	lfFault, spFault, door, gateEstop int // 0 = not configured
}

// plcCfg is the optional comparison against %R90–%R94. A zero watchdogStall
// disables plc/not-scanning. The config parser sets the 15s default; NewACS
// leaves it disabled so a scripted block does not grow a stall fault.
// faultBit opts in to plc/fault from %R90 bit 10; it is off by default.
type plcCfg struct {
	faultBit      bool
	hasCabinetID  bool
	cabinetID     int
	hasProgramCRC bool
	programCRC    uint32
	hasConfigCRC  bool
	configCRC     uint32
	watchdogStall time.Duration
}

type acs struct {
	deviceID string

	// dialAddr/timeout used when client is nil (lazy connect). Tests that
	// inject a client leave dialAddr empty.
	dialAddr string
	timeout  time.Duration

	mu               sync.Mutex
	client           wordClient
	dswStart, dswLen int
	gates            []gateCfg
	cabinet          cabinetCfg
	plc              plcCfg
	now              func() time.Time
	// Watchdog observation. wdHave is false until a poll in this process has
	// seen the counter. wdStalled is true once plc/not-scanning is standing
	// for the current window; a failed read must not erase that window.
	// wdRestored is a stall this process inherited from durable state. It is
	// not a new observation, and it stays until the counter changes or the
	// operator disables the inference. wdMoved is true once this process has
	// seen the counter change, which is the evidence a prior stall ended.
	// The times here are monotonic readings from a.now. They are not stored.
	// wdAt is the previous sample and wdRepeats counts consecutive
	// unchanged samples taken less than watchdogWrap apart.
	wdHave     bool
	wdLast     uint16
	wdSince    time.Time
	wdAt       time.Time
	wdRepeats  int
	wdStalled  bool
	wdRestored bool
	wdMoved    bool
}

// The %R90 watchdog counter is bits 11–15 of PLC Device Status Word 0
// (Cameleon-PLC Interface Programming Guide v1.4, Table 4). The guide's PLC
// Functionality item 2 has the PLC increment it every ½ second, not every
// scan, so a scanning PLC wraps the five-bit field every 16 s. The same
// item says bits 10–15; read from bit 11, that counter wraps every 32 s.
// Two equal samples less than watchdogWrap apart therefore mean the counter
// did not move under either reading. A longer gap is not evidence.
const watchdogWrap = 16 * time.Second

// watchdogRepeats is how many consecutive unchanged samples, each less than
// watchdogWrap after the one before, plc/not-scanning needs. One repeat
// could be a PLC that does not follow the ½-second rule aliasing by chance.
const watchdogRepeats = 2

// NewACS wraps an already-open word reader (fixtures / live tests).
func NewACS(deviceID string, client wordClient, dswStart, dswLen int, gates []gateCfg, cab cabinetCfg) adapter.StateReader {
	return &acs{
		deviceID: deviceID, client: client,
		dswStart: dswStart, dswLen: dswLen,
		gates: gates, cabinet: cab, now: time.Now,
	}
}

// newACSLazy builds an adapter that dials on first Read and re-dials after
// a failed poll. Unreachable cabinets do not fail collector boot — the
// runner turns hard Read errors into device-unreachable health events.
func newACSLazy(deviceID, addr string, timeout time.Duration, dswStart, dswLen int, gates []gateCfg, cab cabinetCfg, plc plcCfg) adapter.StateReader {
	return &acs{
		deviceID: deviceID, dialAddr: addr, timeout: timeout,
		dswStart: dswStart, dswLen: dswLen,
		gates: gates, cabinet: cab, plc: plc, now: time.Now,
	}
}

func (a *acs) Descriptor() adapter.Descriptor { return acsDescriptor }

func (a *acs) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client == nil {
		return nil
	}
	err := a.client.Close()
	a.client = nil
	a.wdHave = false
	a.wdStalled = false
	return err
}

func (a *acs) ensureClient(ctx context.Context) (wordClient, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != nil {
		return a.client, nil
	}
	if a.dialAddr == "" {
		return nil, fmt.Errorf("no SRTP client and no dial address")
	}
	c, err := gesrtp.Dial(ctx, a.dialAddr, a.timeout)
	if err != nil {
		return nil, err
	}
	a.client = c
	return a.client, nil
}

func (a *acs) dropClient() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != nil {
		// Error path: tear down immediately. A courtesy Close can wait up to
		// closeBudget on a silent peer and would stretch the failed poll.
		if c, ok := a.client.(interface{ CloseNow() error }); ok {
			_ = c.CloseNow()
		} else {
			_ = a.client.Close()
		}
		a.client = nil
	}
	a.clearWatchdogUnlessStalled()
}

func (a *acs) Read(ctx context.Context) (*model.Snapshot, error) {
	client, err := a.ensureClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("cameleon-acs %s: %w", a.deviceID, err)
	}
	words, err := client.ReadWords(ctx, gesrtp.MemR, a.dswStart, a.dswLen)
	if err != nil {
		a.dropClient()
		return nil, fmt.Errorf("cameleon-acs %s: %w", a.deviceID, err)
	}
	if len(words) != a.dswLen {
		a.dropClient()
		return nil, fmt.Errorf("cameleon-acs %s: short DSW read: got %d want %d", a.deviceID, len(words), a.dswLen)
	}

	// taken keeps the monotonic reading from time.Now. SampledAt is the UTC
	// wall time published on events. Stall duration uses taken, because
	// Time.UTC strips the monotonic reading and Before then follows the
	// wall clock.
	taken := a.now()
	snap := &model.Snapshot{DeviceID: a.deviceID, SampledAt: taken.UTC()}

	// A facet that cannot be fully decoded is left out of Facets and named
	// in Errors (ADR 0013): absence of evidence is never a state change.
	// One bad word must not discard the facets that did decode.
	gates := make([]model.GateReading, 0, len(a.gates))
	var faults []model.Fault
	var faultErr error
	gatesOK := true
	for _, g := range a.gates {
		w, err := wordAt(words, a.dswStart, g.dsw)
		if err != nil {
			snap.Errors = append(snap.Errors, model.FacetError{
				Kind: model.KindGateBank, Err: err.Error(),
			})
			gatesOK = false
			faultErr = err
			break
		}
		gr := DecodeGateWord(g.id, g.kind, w)
		gates = append(gates, gr)
		faults = append(faults, gateFaults(gr)...)
	}
	if gatesOK {
		sortGates(gates)
		snap.Facets = append(snap.Facets, model.GateBank{Gates: gates})
	}

	if faultErr == nil && (a.cabinet.lfFault != 0 || a.cabinet.spFault != 0 ||
		a.cabinet.door != 0 || a.cabinet.gateEstop != 0) {
		lf, sp, door, estop := uint16(0), uint16(0), uint16(0), uint16(0)
		var cerr error
		if a.cabinet.lfFault != 0 {
			lf, cerr = wordAt(words, a.dswStart, a.cabinet.lfFault)
		}
		if cerr == nil && a.cabinet.spFault != 0 {
			sp, cerr = wordAt(words, a.dswStart, a.cabinet.spFault)
		}
		if cerr == nil && a.cabinet.door != 0 {
			door, cerr = wordAt(words, a.dswStart, a.cabinet.door)
		}
		if cerr == nil && a.cabinet.gateEstop != 0 {
			estop, cerr = wordAt(words, a.dswStart, a.cabinet.gateEstop)
		}
		if cerr != nil {
			faultErr = cerr
		} else {
			faults = append(faults, cabinetFaults(lf, sp, door, estop)...)
		}
	}

	if faultErr == nil && a.seesPLCStatus() {
		pf, perr := a.plcFaults(words, taken)
		if perr != nil {
			faultErr = perr
		} else {
			faults = append(faults, pf...)
		}
	}

	// The fault set is one facet built from gate alarm bits, cabinet words,
	// and the PLC status words together. If any of that is unreadable the
	// set is incomplete, and publishing the partial list would look like the
	// missing faults cleared. A failed observation drops a watchdog window
	// that has not yet raised plc/not-scanning (a blind gap must not create
	// a stall), but keeps an already-raised stall so the next good poll can
	// clear it only when the counter advances.
	if faultErr != nil {
		a.resetWatchdog()
		snap.Errors = append(snap.Errors, model.FacetError{
			Kind: model.KindFaultSet, Err: faultErr.Error(),
		})
		return snap, nil
	}

	sortFaults(faults)
	snap.Facets = append(snap.Facets, model.FaultSet{Faults: faults})
	return snap, nil
}

func (a *acs) seesPLCStatus() bool {
	return a.dswStart <= 90 && 94 < a.dswStart+a.dswLen
}

// plcFaults decodes PLC Device Status Word 0 (%R90) as laid out in Table 4
// of the Cameleon-PLC Interface Programming Guide v1.4:
//
//	bit 0      redundancy status (0 standby, 1 active)      not read
//	bits 1–6   cabinet ID [1..63]                           plc/cabinet-id-mismatch
//	bit 7      cabinet ID changed                           plc/cabinet-id-changed
//	bit 8      user logged in to the local HMI              not read
//	bit 9      MCU Auto/Manual (0 manual, 1 auto)           not read
//	bit 10     PLC fault                                    plc/fault, opt-in
//	bits 11–15 PLC watchdog (scan) counter [0..31]          plc/not-scanning
//
// The guide's PLC Functionality item 2 places the watchdog counter in bits
// 10–15 instead, which would make bit 10 part of the counter. Every %R90
// sample recorded in the lab so far has bit 10 set, so plc/fault is raised
// only when connection.plc.fault_bit is true. %R91/%R92 and %R93/%R94 are
// the program and configuration CRCs.
func (a *acs) plcFaults(words []uint16, now time.Time) ([]model.Fault, error) {
	dsw0, err := wordAt(words, a.dswStart, 90)
	if err != nil {
		return nil, err
	}
	progLo, err := wordAt(words, a.dswStart, 91)
	if err != nil {
		return nil, err
	}
	progHi, err := wordAt(words, a.dswStart, 92)
	if err != nil {
		return nil, err
	}
	cfgLo, err := wordAt(words, a.dswStart, 93)
	if err != nil {
		return nil, err
	}
	cfgHi, err := wordAt(words, a.dswStart, 94)
	if err != nil {
		return nil, err
	}
	var out []model.Fault
	add := func(id string, ft model.FaultType, desc string, sev model.FaultSeverity) {
		out = append(out, model.Fault{
			ID: id, Severity: sev, Category: model.CategoryCabinet, Description: desc, Type: ft,
		})
	}
	if a.plc.faultBit && dsw0&(1<<10) != 0 {
		add("plc/fault", model.FaultTypePLCFault, "PLC fault bit active", model.SeverityMajor)
	}
	if dsw0&(1<<7) != 0 {
		add("plc/cabinet-id-changed", model.FaultTypePLCCabinetIDChanged, "PLC cabinet ID changed", model.SeverityMajor)
	}
	if a.plc.hasCabinetID {
		got := int((dsw0 >> 1) & 0x3f)
		if got != a.plc.cabinetID {
			add("plc/cabinet-id-mismatch", model.FaultTypePLCCabinetIDMismatch,
				"PLC cabinet ID does not match configuration", model.SeverityMajor)
		}
	}
	if a.plc.hasProgramCRC {
		prog := uint32(progLo) | uint32(progHi)<<16
		if prog != a.plc.programCRC {
			add("plc/program-crc-mismatch", model.FaultTypePLCProgramCRCMismatch,
				"PLC program CRC does not match configuration", model.SeverityMajor)
		}
	}
	if a.plc.hasConfigCRC {
		cfg := uint32(cfgLo) | uint32(cfgHi)<<16
		if cfg != a.plc.configCRC {
			add("plc/config-crc-mismatch", model.FaultTypePLCConfigCRCMismatch,
				"PLC config CRC does not match configuration", model.SeverityMajor)
		}
	}
	// keepRestoredStall runs after stalled so a restore that lands during
	// this read is still reported. One new sample is not recovery.
	if a.stalled(dsw0>>11, now) || a.keepRestoredStall(dsw0>>11) {
		add("plc/not-scanning", model.FaultTypePLCNotScanning, "PLC watchdog has not advanced", model.SeverityCritical)
	}
	return out, nil
}

// RestoreFaults tells a new process which faults were already standing.
// Only plc/not-scanning is remembered: the adapter's stall window does not
// survive a restart, and publishing "not stalled" on the first sample would
// clear a fault the engine just restored. Other faults are unaffected.
// A record that predates fault types still matches on the fault id.
// watchdog_stall: 0s does not drop a restored stall: the setting stops new
// inferences, and only a counter change is evidence the PLC is scanning.
func (a *acs) RestoreFaults(faults []model.Fault) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.wdMoved {
		return
	}
	for _, f := range faults {
		if f.ID == "plc/not-scanning" {
			a.wdRestored = true
			a.wdStalled = true
			return
		}
	}
}

func (a *acs) stalled(counter uint16, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	// watchdog_stall of 0 disables the inference of a new stall. That is
	// configuration, not an observation that the controller resumed
	// scanning, so the counter is still tracked and a restored stall is
	// kept until it moves.
	if !a.wdHave || counter != a.wdLast {
		moved := a.wdHave && counter != a.wdLast
		a.wdHave = true
		a.wdLast = counter
		a.wdSince = now
		a.wdAt = now
		a.wdRepeats = 0
		if moved {
			a.wdMoved = true
			a.wdRestored = false
			a.wdStalled = false
			return false
		}
		// The first sample in this process only starts a window.
		if a.wdRestored {
			a.wdStalled = true
			return true
		}
		a.wdStalled = false
		return false
	}
	gap := now.Sub(a.wdAt)
	a.wdAt = now
	if a.wdRestored || a.wdStalled {
		a.wdStalled = true
		return true
	}
	if a.plc.watchdogStall <= 0 {
		return false
	}
	if gap >= watchdogWrap {
		// The counter may have wrapped back to the same value. Start a
		// new window from this sample.
		a.wdSince = now
		a.wdRepeats = 0
		return false
	}
	a.wdRepeats++
	if a.wdRepeats < watchdogRepeats || now.Before(a.wdSince.Add(a.plc.watchdogStall)) {
		return false
	}
	a.wdStalled = true
	return true
}

// keepRestoredStall reports a stall inherited from the previous process
// when this read has not seen the counter move. stalled may have run
// before RestoreFaults; this second look closes that gap.
func (a *acs) keepRestoredStall(counter uint16) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.wdMoved || !a.wdRestored {
		return false
	}
	if a.wdHave && a.wdLast != counter {
		return false
	}
	a.wdStalled = true
	return true
}

// resetWatchdog drops a watchdog window that has not yet raised
// plc/not-scanning. An already-raised stall is kept so a failed read cannot
// false-clear it.
func (a *acs) resetWatchdog() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.clearWatchdogUnlessStalled()
}

// clearWatchdogUnlessStalled must be called with a.mu held.
func (a *acs) clearWatchdogUnlessStalled() {
	if a.wdStalled {
		return
	}
	a.wdHave = false
	a.wdLast = 0
	a.wdSince = time.Time{}
	a.wdAt = time.Time{}
	a.wdRepeats = 0
}
