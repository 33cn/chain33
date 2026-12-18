// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package wallet

const (
	keyWalletPassKey = "WalletPassKey"
	// keyPQSignCountPrefix prefixes the persisted leanSPHINCS signature
	// counter of one pq-v2 address.
	keyPQSignCountPrefix = "PQSignCount-"
)

// CalcWalletPassKey 获取钱包密码的数据库字段Key值
func CalcWalletPassKey() []byte {
	return []byte(keyWalletPassKey)
}

// CalcPQSignCountKey is the wallet DB key holding a pq-v2 address's persisted
// leanSPHINCS signature count.
func CalcPQSignCountKey(addr string) []byte {
	return []byte(keyPQSignCountPrefix + addr)
}
