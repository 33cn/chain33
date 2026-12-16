// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	"github.com/33cn/chain33/system/crypto/secp256k1eth"
)

const (

	// CryptoIDMask crypto type id mask
	CryptoIDMask = 0x3fff8fff
	// AddressIDMask address id mask
	AddressIDMask = 0x00007000
	// AddressIDOffset offset len
	AddressIDOffset = 12
	// EthAddressID eth address type
	EthAddressID = 2
)

// IsEthSignID check chain33 tx sigtype
func IsEthSignID(txSignID int32) bool {
	return txSignID == EncodeSignID(secp256k1eth.ID, EthAddressID)
}

// IsEthCryptoID reports whether signID selects the secp256k1eth driver. The crypto driver
// is chosen by crypto id, so the address-format id in the same value is not part of the
// driver identity and must not decide whether the eth rules apply.
func IsEthCryptoID(txSignID int32) bool {
	return ExtractCryptoID(txSignID) == secp256k1eth.ID
}

// EncodeSignID encode sign id
func EncodeSignID(cryptoID, addressID int32) int32 {
	if !address.IsValidAddressID(addressID) {
		addressID = address.GetDefaultAddressID()
	}
	return (addressID << AddressIDOffset) | cryptoID
}

// ExtractAddressID extract address id from signature type id
func ExtractAddressID(signID int32) int32 {
	return int32(AddressIDMask) & signID >> AddressIDOffset
}

// ExtractCryptoID extract crypto id from signature type id
func ExtractCryptoID(signID int32) int32 {
	return signID & CryptoIDMask
}

// GetSignName  获取签名类型
func GetSignName(execer string, signID int) string {
	//优先加载执行器的签名类型
	if execer != "" {
		exec := LoadExecutorType(execer)
		if exec != nil {
			name, err := exec.GetCryptoDriver(signID)
			if err == nil {
				return name
			}
		}
	}
	//加载系统执行器的签名类型
	return crypto.GetName(int(ExtractCryptoID(int32(signID))))
}

// GetSignType  获取签名类型
func GetSignType(execer string, name string) int {
	//优先加载执行器的签名类型
	if execer != "" {
		exec := LoadExecutorType(execer)
		if exec != nil {
			ty, err := exec.GetCryptoType(name)
			if err == nil {
				return ty
			}
		}
	}

	return crypto.GetType(name)
}

// signTxMessage lets the crypto driver for ty build the transaction signing message
// from the unsigned transaction bytes and context. Drivers that do not implement
// crypto.TxSignMessageBuilder sign msg unchanged. A negative blockHeight skips the
// driver enable-height check, which the signing side does not know.
func signTxMessage(execer string, ty, chainID int32, msg []byte, blockHeight int64) []byte {
	c, err := crypto.Load(GetSignName(execer, int(ty)), blockHeight)
	if err != nil {
		return msg
	}
	if builder, ok := c.(crypto.TxSignMessageBuilder); ok {
		return builder.TxSignMessage(crypto.TxSignContext{Ty: ty, ChainID: chainID}, msg)
	}
	return msg
}

// CheckSignAddress validates the sender address encoded in the signature type. The
// signature does not cover Signature.Ty, so a third party can rewrite the address id
// after signing. Reject the types that the crypto driver does not accept or that
// cannot derive an account address before the sender is used, while leaving the
// legacy inputs that never panicked unchanged.
func CheckSignAddress(sign *Signature) error {
	if sign == nil {
		// CheckSign rejects an unsigned transaction (except for the none driver); From
		// keeps deriving address id 0 for it, as it always has.
		return nil
	}
	// Prefer the driver of this sign type, falling back to the global crypto ID. If the
	// driver is not loaded here, consensus CheckSign still performs the authoritative
	// address-type check.
	if c, err := crypto.Load(GetSignName("", int(sign.Ty)), -1); err == nil {
		if binder, ok := c.(crypto.SignTyBinder); ok && !binder.ValidSignTy(sign.Ty) {
			return ErrSign
		}
	}
	id := ExtractAddressID(sign.Ty)
	if !address.CanPubKeyToAddr(id) {
		return ErrSign
	}
	if len(sign.Pubkey) == 0 && id == EthAddressID {
		return ErrSign
	}
	return nil
}
