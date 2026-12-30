// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import "google.golang.org/protobuf/encoding/protowire"

const (
	// Field numbers from system/dapp/pq/proto/pq.proto. They are decoded here
	// with protowire because the generated pq types package imports types and
	// cannot be imported back.
	pqActionEnrollField  protowire.Number = 1
	pqActionMigrateField protowire.Number = 2
	pqActionRotateField  protowire.Number = 3

	pqMigrateOldAddrField protowire.Number = 1
	pqMigrateToField      protowire.Number = 2
	pqRotateOldAddrField  protowire.Number = 1
)

// checkPQTxBlockedTarget inspects addresses carried inside PQ action payloads.
// tx.From() and tx.To for these transactions are the pq-v2 sender and the pq
// executor address, so an old legacy address in Migrate/Rotate would otherwise
// bypass the account blacklist.
func checkPQTxBlockedTarget(version *blacklistVersion, tx *Transaction, hit func(pos, addr string) error) error {
	if version == nil || len(version.set) == 0 {
		return nil
	}
	if string(GetRealExecName(tx.GetExecer())) != pqExecName {
		return nil
	}
	action, body, ok := lastPQAction(tx.GetPayload())
	if !ok {
		return nil
	}
	switch action {
	case pqActionMigrateField:
		oldAddr := protoStringField(body, pqMigrateOldAddrField)
		if oldAddr != "" && isBlockedAccount(version, oldAddr) {
			return hit("pqMigrateOldAddr", oldAddr)
		}
		to := protoStringField(body, pqMigrateToField)
		if to != "" && isBlockedAccount(version, to) {
			return hit("pqMigrateTo", to)
		}
	case pqActionRotateField:
		oldAddr := protoStringField(body, pqRotateOldAddrField)
		if oldAddr != "" && isBlockedAccount(version, oldAddr) {
			return hit("pqRotateOldAddr", oldAddr)
		}
	}
	return nil
}

// lastPQAction returns the last action in the PQAction oneof, matching proto
// unmarshalling's last-one-wins rule for oneof fields.
func lastPQAction(payload []byte) (protowire.Number, []byte, bool) {
	var action protowire.Number
	var body []byte
	for len(payload) > 0 {
		num, typ, n := protowire.ConsumeTag(payload)
		if n < 0 {
			return 0, nil, false
		}
		payload = payload[n:]
		if num == pqActionEnrollField || num == pqActionMigrateField || num == pqActionRotateField {
			if typ != protowire.BytesType {
				return 0, nil, false
			}
			value, m := protowire.ConsumeBytes(payload)
			if m < 0 {
				return 0, nil, false
			}
			action, body = num, value
			payload = payload[m:]
			continue
		}
		m := protowire.ConsumeFieldValue(num, typ, payload)
		if m < 0 {
			return 0, nil, false
		}
		payload = payload[m:]
	}
	if action == 0 {
		return 0, nil, false
	}
	return action, body, true
}

// protoStringField returns the last string value of want in msg.
func protoStringField(msg []byte, want protowire.Number) string {
	var out string
	for len(msg) > 0 {
		num, typ, n := protowire.ConsumeTag(msg)
		if n < 0 {
			return ""
		}
		msg = msg[n:]
		if num == want && typ == protowire.BytesType {
			value, m := protowire.ConsumeBytes(msg)
			if m < 0 {
				return ""
			}
			out = string(value)
			msg = msg[m:]
			continue
		}
		m := protowire.ConsumeFieldValue(num, typ, msg)
		if m < 0 {
			return ""
		}
		msg = msg[m:]
	}
	return out
}
