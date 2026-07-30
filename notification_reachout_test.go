// Copyright (c) 2026 WhatsScale
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package whatsmeow

import (
	"encoding/json"
	"testing"
)

// The field names, types and VALUES below are taken from a captured production payload in
// devlikeapro/waha#2166 (a stock WAHA/GOWS install, engine tier CORE):
//
//	"request.payload.event":                      "events.NotifyAccountReachoutTimelock"
//	"request.payload.data.enforcement_type":      "RESTRICT_ALL_COMPANIONS"
//	"request.payload.data.is_active":             true
//	"request.payload.data.time_enforcement_ends": "1784477333"
//
// The {"data":{...}} wrapper nesting is by analogy with the three newsletter events that already flow
// through handleMexNotification via newsLetterEventWrapper — same handler, same envelope.
const capturedReachoutTimelockUpdate = `{"data":{"xwa2_notify_account_reachout_timelock":{` +
	`"enforcement_type":"RESTRICT_ALL_COMPANIONS",` +
	`"is_active":true,` +
	`"time_enforcement_ends":"1784477333"}}}`

func TestReachoutTimelockUnmarshalsFromCapturedPayload(t *testing.T) {
	var wrapper newsLetterEventWrapper
	if err := json.Unmarshal([]byte(capturedReachoutTimelockUpdate), &wrapper); err != nil {
		t.Fatalf("unmarshal captured payload: %v", err)
	}

	tl := wrapper.Data.ReachoutTimelock
	if tl == nil {
		t.Fatal("ReachoutTimelock is nil — the xwa2_notify_account_reachout_timelock tag did not bind")
	}
	if tl.EnforcementType != "RESTRICT_ALL_COMPANIONS" {
		t.Errorf("EnforcementType = %q, want %q", tl.EnforcementType, "RESTRICT_ALL_COMPANIONS")
	}
	if !tl.IsActive {
		t.Error("IsActive = false, want true")
	}

	// THE LOAD-BEARING ASSERTION. The wire carries unix seconds as a QUOTED STRING, which is precisely
	// why the field is jsontime.UnixString and not time.Time or int64 — a plain numeric type fails to
	// unmarshal this payload at all.
	if got := tl.TimeEnforcementEnds.Unix(); got != 1784477333 {
		t.Errorf("TimeEnforcementEnds.Unix() = %d, want 1784477333", got)
	}
}

// The LIFT signal. Meta pushes IsActive=false when the restriction ends, and that is the only way to
// learn a lock has lifted without attempting a send. A consumer that filters to active states would
// drop it, so assert the false state round-trips as a present-but-inactive event rather than a nil one.
func TestReachoutTimelockLiftSignalIsNotDropped(t *testing.T) {
	const lifted = `{"data":{"xwa2_notify_account_reachout_timelock":{` +
		`"enforcement_type":"RESTRICT_ALL_COMPANIONS","is_active":false,"time_enforcement_ends":"0"}}}`

	var wrapper newsLetterEventWrapper
	if err := json.Unmarshal([]byte(lifted), &wrapper); err != nil {
		t.Fatalf("unmarshal lift payload: %v", err)
	}
	if wrapper.Data.ReachoutTimelock == nil {
		t.Fatal("ReachoutTimelock is nil for a lift payload — an inactive push must still dispatch")
	}
	if wrapper.Data.ReachoutTimelock.IsActive {
		t.Error("IsActive = true, want false for the lift signal")
	}
}

// Control: prove the binding is tag-specific and can fail. A different xwa2_* key must leave
// ReachoutTimelock nil — otherwise the tests above would pass against almost any payload.
func TestReachoutTimelockIgnoresOtherMexKeys(t *testing.T) {
	const otherKey = `{"data":{"xwa2_notify_newsletter_on_leave":{"id":"1234@newsletter","role":"subscriber"}}}`

	var wrapper newsLetterEventWrapper
	if err := json.Unmarshal([]byte(otherKey), &wrapper); err != nil {
		t.Fatalf("unmarshal unrelated payload: %v", err)
	}
	if wrapper.Data.ReachoutTimelock != nil {
		t.Error("ReachoutTimelock populated from an unrelated xwa2 key — the json tag is not selective")
	}
	if wrapper.Data.Leave == nil {
		t.Error("Leave is nil — the control payload itself did not bind, so this test proves nothing")
	}
}
