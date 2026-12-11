// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Exec_/ExecLocal_/ExecDelLocal_/Query_ methods are dispatched by reflection
// (types.ListMethod / InitFuncList), so the underscore is the framework convention.
//revive:disable:var-naming

package executor

import (
	nty "github.com/33cn/chain33/system/dapp/none/types"
	"github.com/33cn/chain33/types"
)

// ExecLocal_CommitDelayTx exec local commit delay tx
func (n *None) ExecLocal_CommitDelayTx(_ *nty.CommitDelayTx, _ *types.Transaction, _ *types.ReceiptData, _ int) (*types.LocalDBSet, error) {
	return nil, nil
}
