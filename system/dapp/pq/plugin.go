// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package pq registers the CIP-002 pq system executor.
package pq

import (
	"github.com/33cn/chain33/pluginmgr"
	"github.com/33cn/chain33/system/dapp/pq/commands"
	"github.com/33cn/chain33/system/dapp/pq/executor"
	pqty "github.com/33cn/chain33/system/dapp/pq/types"
)

func init() {
	pluginmgr.Register(&pluginmgr.PluginBase{
		Name:     pqty.PQX,
		ExecName: executor.GetName(),
		Exec:     executor.Init,
		Cmd:      commands.PQCmd,
		RPC:      nil,
	})
}
