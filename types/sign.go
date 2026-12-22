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
// crypto.TxSignMessageBuilder sign msg unchanged. A driver that cannot be loaded is
// an error: falling back to the raw bytes would skip the domain separation of a
// driver that needs it. A negative blockHeight skips the driver enable-height check,
// which the signing side does not know.
func signTxMessage(execer string, ty, chainID int32, msg []byte, blockHeight int64) ([]byte, error) {
	c, err := crypto.Load(GetSignName(execer, int(ty)), blockHeight)
	if err != nil {
		return nil, err
	}
	if builder, ok := c.(crypto.TxSignMessageBuilder); ok {
		return builder.TxSignMessage(crypto.TxSignContext{Ty: ty, ChainID: chainID}, msg), nil
	}
	return msg, nil
}

// SignSizeHint returns the signature and public key byte lengths the crypto driver
// selected by signID produces, so a fee can be computed before the transaction is signed.
// ok is false when the driver cannot report them; callers then keep the fixed allowance
// GetRealFee uses for an unsigned transaction. GetRealFee calls it with the Ty carried
// by a signature type hint.
func SignSizeHint(execer string, signID int32) (sigLen, pubLen int, ok bool) {
	c, err := crypto.Load(GetSignName(execer, int(signID)), -1)
	if err != nil {
		return 0, 0, false
	}
	reporter, isReporter := c.(crypto.SignSizeReporter)
	if !isReporter {
		return 0, 0, false
	}
	sigLen, pubLen = reporter.SignatureSize(), reporter.PubkeySize()
	if sigLen <= 0 || pubLen < 0 {
		return 0, 0, false
	}
	return sigLen, pubLen, true
}

// CheckSignAddress validates the sender address encoded in the signature type without
// a block height context. It keeps the original one-argument API; callers that know
// the block height should use CheckSignAddressAtHeight.
func CheckSignAddress(sign *Signature) error {
	return CheckSignAddressAtHeight(sign, -1)
}

// CheckSignAddressAtHeight validates the sender address encoded in the signature type. The
// signature does not cover Signature.Ty, so a third party can rewrite the address id
// after signing. Reject the types that the crypto driver does not accept or that
// cannot derive an account address before the sender is used, while leaving the
// legacy inputs that never panicked unchanged. blockHeight selects the driver at
// that height so a future fork can change the accepted signature types.
func CheckSignAddressAtHeight(sign *Signature, blockHeight int64) error {
	if sign == nil {
		// CheckSign rejects an unsigned transaction (except for the none driver); From
		// keeps deriving address id 0 for it, as it always has.
		return nil
	}
	// Prefer the driver of this sign type, falling back to the global crypto ID. If the
	// driver is not loaded here, consensus CheckSign still performs the authoritative
	// address-type check.
	if c, err := crypto.Load(GetSignName("", int(sign.Ty)), blockHeight); err == nil {
		if binder, ok := c.(crypto.SignTyBinder); ok && !binder.ValidSignTy(sign.Ty) {
			return ErrSign
		}
	}
	id := ExtractAddressID(sign.Ty)
	if !address.CanPubKeyToAddr(id) {
		return ErrSign
	}
	// The address format's own enable height is part of verification. A node that
	// enables the crypto driver but not its address driver must not accept a signature
	// whose sender address format is still disabled.
	if _, err := address.LoadDriver(id, blockHeight); err != nil {
		return ErrSign
	}
	// An address format can be bound to one crypto driver (the pq-v2 address of
	// CIP-002 is bound to leanSPHINCS). A legacy driver over that address format
	// would derive a valid account address from its own public key, so the binding
	// has to be enforced from both directions.
	if cryptoID := address.GetCryptoID(id); cryptoID > 0 && cryptoID != ExtractCryptoID(sign.Ty) {
		return ErrSign
	}
	if len(sign.Pubkey) == 0 && id == EthAddressID {
		return ErrSign
	}
	return nil
}

// isQuantumSafeSign reports whether the crypto driver selected by sign at
// blockHeight declares itself quantum-safe. The driver's SignTyBinder is still
// consulted so a quantum-safe crypto id relabelled with another address id does
// not pass. A driver that is not enabled at the height does not count either.
func isQuantumSafeSign(execer string, sign *Signature, blockHeight int64) bool {
	if sign == nil {
		return false
	}
	c, err := crypto.Load(GetSignName(execer, int(sign.Ty)), blockHeight)
	if err != nil {
		return false
	}
	if binder, ok := c.(crypto.SignTyBinder); ok && !binder.ValidSignTy(sign.Ty) {
		return false
	}
	q, ok := c.(crypto.QuantumSafeSigner)
	return ok && q.IsQuantumSafe()
}
