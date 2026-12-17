// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Exec_/ExecLocal_/ExecDelLocal_/Query_ methods are dispatched by reflection
// (types.ListMethod / InitFuncList), so the underscore is the framework convention.
//revive:disable:var-naming

package executor

import (
	"github.com/33cn/chain33/common"
	nty "github.com/33cn/chain33/system/dapp/none/types"
	"github.com/33cn/chain33/types"
)

// Exec_CommitDelayTx exec commit dealy transaction
func (n *None) Exec_CommitDelayTx(commit *nty.CommitDelayTx, tx *types.Transaction, _ int) (*types.Receipt, error) {

	receipt := &types.Receipt{Ty: types.ExecOk}
	delayInfo := &nty.CommitDelayTxLog{}
	delayTx := &types.Transaction{}
	txByte, err := common.FromHex(commit.GetDelayTx())
	if err != nil || types.Decode(txByte, delayTx) != nil {
		return nil, errDecodeDelayTx
	}
	delayTxHash := delayTx.Hash()
	cfg := n.GetAPI().GetConfig()
	if cfg.IsDappFork(n.GetHeight(), nty.NoneX, nty.ForkUseTimeDelay) {
		delayInfo.DelayBeginTimestamp = n.GetBlockTime()
	} else {
		delayInfo.DelayBeginHeight = n.GetHeight()
	}

	delayInfo.Submitter = tx.From()
	receipt.KV = append(receipt.KV,
		&types.KeyValue{Key: formatDelayTxKey(delayTxHash), Value: types.Encode(delayInfo)})

	// 交易哈希只做回执展示信息，不需要保存到链上
	delayInfo.DelayTxHash = common.ToHex(delayTxHash)
	receipt.Logs = append(receipt.Logs,
		&types.ReceiptLog{Ty: nty.TyCommitDelayTxLog, Log: types.Encode(delayInfo)})

	return receipt, nil
}
