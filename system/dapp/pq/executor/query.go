// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package executor

import (
	"github.com/33cn/chain33/types"
)

// Query_GetEnrollment returns the enrollment record of an old address.
func (c *PQ) Query_GetEnrollment(in *types.ReqString) (types.Message, error) {
	if in == nil || in.GetData() == "" {
		return nil, types.ErrInvalidParam
	}
	state, err := loadEnrollment(c.GetStateDB(), in.GetData())
	if err != nil {
		return nil, err
	}
	return state, nil
}
