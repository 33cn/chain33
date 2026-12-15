// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package init registers the mempool drivers.
package init

import (
	_ "github.com/33cn/chain33/system/mempool/timeline" //最简单的排队模式，按照时间
)
