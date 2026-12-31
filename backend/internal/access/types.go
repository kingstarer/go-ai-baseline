// Package access defines the boundary between the IoT service and device protocols.
package access

import (
	"context"
	"errors"
	"time"
)

const (
	ManualCode     = "manual"
	SimACode       = "sim-a"
	SimBCode       = "sim-b"
	Properties     = "properties"
	Telemetry      = "telemetry"
	Services       = "services"
	Events         = "events"
	StatusAccepted = "accepted"
	StatusSuccess  = "success"
	StatusFailed   = "failed"
)

var (
	ErrUnsupported       = errors.New("unsupported adapter operation")
	ErrInvalidInput      = errors.New("invalid adapter input")
	ErrResultUnavailable = errors.New("adapter result unavailable")
)

type Info struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Simulation bool   `json:"simulation,omitempty"`
}

// Capability identifies a model definition. Points use expanded module instances.
type Capability struct {
	ModuleID   string
	Category   string
	Identifier string
	Read       bool
	Write      bool
	Execute    bool
	Report     bool
	Feedback   bool
}

type Point struct {
	ModuleInstance string
	Category       string
	Identifier     string
}

// Target is selected by the IoT service from the authenticated scope and current
// product snapshot. Points contains the intersection of model and adapter.
type Target struct {
	TenantID int64
	DID      int64
	RootDID  int64
	Points   []Point
}

const (
	SourcePush int16 = iota + 1
	SourceQuery
	SourceManual
	SourceCommandReadback
)

const (
	ReporterDevice int16 = iota + 1
	ReporterPlatform
	ReporterOperator
)

// Sample carries a standard device observation. AppliedVersion is present only
// when the device reports applying a version of a desired property.
type Sample struct {
	Point
	Value          any
	Source         int16
	Reporter       int16
	ObservedAt     time.Time
	ReceivedAt     time.Time
	AppliedVersion *int
	OnlineReason   int64
}

type Event struct {
	Point
	Key        string
	Params     map[string]any
	Source     int16
	Reporter   int16
	ObservedAt time.Time
	ReceivedAt time.Time
}

type Issue struct {
	ModuleInstance string `json:"moduleInstance,omitempty"`
	Category       string `json:"category,omitempty"`
	Identifier     string `json:"identifier,omitempty"`
	ReasonCode     string `json:"reasonCode"`
}

const (
	ObservationComplete = "complete"
	ObservationPartial  = "partial"
	ObservationUnknown  = "unknown"
	ObservationRemoved  = "removed"
)

type Report struct {
	Target  Target
	Samples []Sample
	Events  []Event
	Issues  []Issue
	Outcome string
}

type ServiceRequest struct {
	Target    Target
	Point     Point
	RequestNo string
	Input     map[string]any
}

type CallRef struct {
	Target        Target
	RequestNo     string
	CorrelationID string
}

type Receipt struct {
	CallRef
	Status     string
	Result     map[string]any
	ReasonCode string
}

// ServiceResult keeps execution evidence separate from device observations.
type ServiceResult struct {
	Receipt    Receipt
	Report     Report
	Diagnostic Diagnostic
}

type DesiredValue struct {
	Point
	Value   any
	Version int
}

// Diagnostic contains synthetic protocol values safe to show in the demo.
type Diagnostic struct {
	RequestNo        string         `json:"requestNo,omitempty"`
	CorrelationID    string         `json:"correlationId,omitempty"`
	RawRequest       map[string]any `json:"rawRequest,omitempty"`
	RawObservation   map[string]any `json:"rawObservation,omitempty"`
	RawResponse      map[string]any `json:"rawResponse,omitempty"`
	SendCount        int            `json:"sendCount"`
	ExecutionCount   int            `json:"executionCount"`
	ConfigApplyCount int            `json:"configApplyCount"`
	ReadbackAt       *time.Time     `json:"readbackAt,omitempty"`
}

type Scenario string

const (
	ScenarioNormal      Scenario = "normal"
	ScenarioReject      Scenario = "reject"
	ScenarioAcceptOnly  Scenario = "accept_only"
	ScenarioDelay       Scenario = "delay"
	ScenarioReplay      Scenario = "replay"
	ScenarioOldSample   Scenario = "old_sample"
	ScenarioQueryFailed Scenario = "query_failed"
	ScenarioUnknownUnit Scenario = "unknown_unit"
	ScenarioOffline     Scenario = "offline"
	ScenarioTruncated   Scenario = "truncated"
	ScenarioRemoved     Scenario = "removed"
	ScenarioFault       Scenario = "fault"
	ScenarioOldConfig   Scenario = "old_config"
)

// Adapter methods are safe for concurrent requests. Acknowledge releases a
// final receipt only after the service has persisted it. An empty correlation
// ID during refresh asks the adapter to recover the reference by request number.
type Adapter interface {
	Info() Info
	Capabilities() []Capability
	Execute(context.Context, ServiceRequest) (ServiceResult, error)
	RefreshCall(context.Context, CallRef) (ServiceResult, error)
	Acknowledge(CallRef)
	Observe(context.Context, Target) (Report, error)
	SyncDesired(context.Context, Target, []DesiredValue) (Report, error)
	Simulate(context.Context, Target, Scenario) (Report, error)
	Diagnostic(Target) Diagnostic
	Forget(Target)
}
