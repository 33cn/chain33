package executor

import (
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/33cn/chain33/client/mocks"
	"github.com/33cn/chain33/common/crypto"
	erpctypes "github.com/33cn/chain33/rpc/ethrpc/types"
	"github.com/33cn/chain33/system/crypto/secp256k1eth"
	drivers "github.com/33cn/chain33/system/dapp"
	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/util"
	ecommon "github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
)

// These tests exercise the pre-fee nonce gate in execTx against a seeded LocalDB nonce
// record, so no EVM executor is needed: the gate returns before execFee.
// The key and value formats are the ones the EVM executor writes and reads, and the
// seed goes straight into the LocalDB cache because a cache hit keeps the tests free of
// a running blockchain module (LocalDB would otherwise forward reads over the queue).

const (
	testEthSignKeyHex = "7939624566468cfa3cb2c9f39d5ad83bdc7cf4356bfd1a7b8094abda6b0699d1"
	testEthChainID    = 3999
)

// newEthSignedCarrier assembles an eth-signed chain33 carrier exactly like the JSON-RPC
// path does, so the envelope and signature checks see a canonical transaction.
func newEthSignedCarrier(t *testing.T, cfg *types.Chain33Config, to ecommon.Address, nonce uint64, data []byte) *types.Transaction {
	t.Helper()

	sk, err := ethcrypto.ToECDSA(ecommon.FromHex(testEthSignKeyHex))
	require.NoError(t, err)
	etx := ethtypes.NewTransaction(nonce, to, big.NewInt(0), 3000000, big.NewInt(10e9), data)
	signer := ethtypes.NewEIP155Signer(big.NewInt(testEthChainID))
	signed, err := ethtypes.SignTx(etx, signer, sk)
	require.NoError(t, err)

	v, r, s := signed.RawSignatureValues()
	cv, err := erpctypes.CaculateRealV(v, signed.ChainId().Uint64(), signed.Type())
	require.NoError(t, err)
	sig := make([]byte, 65)
	copy(sig[32-len(r.Bytes()):32], r.Bytes())
	copy(sig[64-len(s.Bytes()):64], s.Bytes())
	sig[64] = cv

	crypto.Init(cfg.GetModuleConfig().Crypto, map[string][]byte{
		secp256k1eth.Name: cfg.GetSubConfig().Crypto[secp256k1eth.Name],
	})
	pubkey, err := ethcrypto.Ecrecover(signer.Hash(signed).Bytes(), sig)
	require.NoError(t, err)

	carrier := erpctypes.AssembleChain33Tx(signed, sig, pubkey, cfg)
	require.NotNil(t, carrier)
	return carrier
}

// newNonceLocalDB returns a LocalDB holding the EVM nonce record for addr. The constructor
// is the production one; only the queue side is mocked, and the record is seeded into the
// cache so reads never leave the process.
func newNonceLocalDB(t *testing.T, addr string, nonce int64) *LocalDB {
	t.Helper()

	api := mocks.NewQueueProtocolAPI(t)
	api.On("LocalNew", false).Return(&types.Int64{Data: 1}, nil)
	ldb := NewLocalDB(nil, api, false).(*LocalDB)
	ldb.cache.Set(
		secp256k1eth.CaculCoinsEvmAccountKey(addr),
		types.Encode(&types.EvmAccountNonce{Addr: addr, Nonce: nonce}),
	)
	return ldb
}

func testEthExecCtx() *executorCtx {
	return &executorCtx{
		height:     1,
		blocktime:  time.Now().Unix(),
		difficulty: 1,
	}
}

// TestExecTxEthNonceGateRejectsStaleCarrier checks the execTx call site: a carrier whose
// embedded eth nonce does not match the LocalDB record is rejected before execFee, so the
// signer is not charged. The receipt is nil, which is the pre-fee path.
func TestExecTxEthNonceGateRejectsStaleCarrier(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(1, 1e7, 1e9)
	cfg.SetDappFork("evm", "ForkEvmExecNonceV2", 0)
	prevAllow := types.AllowUserExec
	types.AllowUserExec = append(types.AllowUserExec, []byte("evm"))
	t.Cleanup(func() { types.AllowUserExec = prevAllow })

	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress("0x1111111111111111111111111111111111111111"), 0, nil)
	ldb := newNonceLocalDB(t, carrier.From(), 5)

	execute := newExecutor(testEthExecCtx(), exec, ldb, nil, nil)
	// The fee step is replaced so that its position relative to the gate is observable:
	// moving the gate after it sets charged and the test fails.
	charged := false
	execute.feeCharger = func(*types.Transaction, int) (*types.Receipt, error) {
		charged = true
		return nil, errors.New("fee charged")
	}
	receipt, err := execute.execTx(nil, carrier, 0)

	require.Error(t, err)
	require.False(t, charged, "the gate must run before the fee is charged")
	require.Nil(t, receipt, "the gate must run before execFee, so no receipt exists")
	require.Contains(t, strings.ToLower(err.Error()), "nonce")
}

// TestExecTxEthNonceGateSkipsNonEnvelope checks the predicate: an eth-signed chain33
// transaction that does not carry an Ethereum transaction - a native coins transfer signed
// with the secp256k1eth key is the case here - uses Transaction.Nonce for its own purpose
// and must not be judged against the EVM account record.
func TestExecTxEthNonceGateSkipsNonEnvelope(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(0, 1e7, 1e9)
	cfg.SetDappFork("evm", "ForkEvmExecNonceV2", 0)
	crypto.Init(cfg.GetModuleConfig().Crypto, map[string][]byte{
		secp256k1eth.Name: cfg.GetSubConfig().Crypto[secp256k1eth.Name],
	})

	_, priv := util.Genaddress()
	to, _ := util.Genaddress()
	tx := util.CreateCoinsTx(cfg, priv, to, 1000)
	ethCrypto, err := crypto.Load(secp256k1eth.Name, -1)
	require.NoError(t, err)
	ethPriv, err := ethCrypto.GenKey()
	require.NoError(t, err)
	tx.Sign(types.EncodeSignID(secp256k1eth.ID, types.EthAddressID), ethPriv)
	require.True(t, types.IsEthSignID(tx.GetSignature().GetTy()))
	etx, ok := types.EthSignedTxEnvelope(tx)
	require.False(t, ok)
	require.Nil(t, etx)

	// The record is deliberately behind: if the gate judged this transaction, it would
	// reject it. The gate is called directly so the test needs no execution stage.
	ldb := newNonceLocalDB(t, tx.From(), 5)
	execute := newExecutor(testEthExecCtx(), exec, ldb, nil, nil)
	require.NoError(t, execute.checkEthNonceBeforeFee(tx))

	// Sanity check on the same executor: the gate does fire for a real envelope.
	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress("0x4444444444444444444444444444444444444444"), 0, nil)
	ldb.cache.Set(
		secp256k1eth.CaculCoinsEvmAccountKey(carrier.From()),
		types.Encode(&types.EvmAccountNonce{Addr: carrier.From(), Nonce: 5}),
	)
	require.Error(t, execute.checkEthNonceBeforeFee(carrier))
}

// TestExecTxEthNonceGateFollowsForks checks that the gate stays idle until both of its
// forks are active. V2 alone is not enough: without ForkEthSignEnvelope the envelope is not
// verified and Transaction.Nonce is not bound to the embedded Ethereum transaction.
func TestExecTxEthNonceGateFollowsForks(t *testing.T) {
	for _, tc := range []struct {
		name    string
		disable func(cfg *types.Chain33Config, height int64)
	}{
		{
			name: "V2 not active",
			disable: func(cfg *types.Chain33Config, height int64) {
				cfg.SetFork(types.ForkEthSignEnvelopeV2, height+100)
			},
		},
		{
			name: "V1 not active",
			disable: func(cfg *types.Chain33Config, height int64) {
				cfg.SetFork(types.ForkEthSignEnvelope, height+100)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, _ := initEnv(types.GetDefaultCfgstring())
			cfg := exec.client.GetConfig()
			cfg.SetTxFeeConfig(0, 1e7, 1e9)
			cfg.SetDappFork("evm", "ForkEvmExecNonceV2", 0)
			tc.disable(cfg, testEthExecCtx().height)

			carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress("0x3333333333333333333333333333333333333333"), 0, nil)
			ldb := newNonceLocalDB(t, carrier.From(), 5)
			execute := newExecutor(testEthExecCtx(), exec, ldb, nil, nil)
			// The record is behind the transaction: an active gate would reject it.
			require.NoError(t, execute.checkEthNonceBeforeFee(carrier))
		})
	}
}

// TestExecTxEthNonceGateSkipsProxyExec checks that the gate stays out of the proxy branch.
// There the transaction handed to the fee step is the inner chain33 transaction, whose
// Nonce is payload metadata and not the EVM nonce; the carrier's own nonce was already
// checked. A gate applied to the inner transaction would fail with "nonce too high"
// because its nonce (7) is ahead of the recorded one (0).
func TestExecTxEthNonceGateSkipsProxyExec(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	// With a zero rate execFee returns without touching accounts, and an execution error
	// is recorded in the receipt instead of being returned. That lets this test run with
	// no store module while still exercising the proxy branch.
	cfg.SetTxFeeConfig(0, 1e7, 1e9)
	cfg.SetDappFork("evm", "ForkEvmExecNonceV2", 0)

	proxyAddrHex := cfg.GetModuleConfig().Exec.ProxyExecAddress
	require.NotEmpty(t, proxyAddrHex)
	to, _ := util.Genaddress()
	inner := util.CreateCoinsTx(cfg, nil, to, 1000)
	// The inner nonce is deliberately unrelated to the recorded EVM nonce.
	inner.Nonce = 7
	// A payload the coins driver cannot decode makes the later execution stage fail
	// without touching state, after the gate has had its chance to run.
	inner.Payload = []byte("not a valid coins action")

	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress(proxyAddrHex), 0, types.Encode(inner))
	ldb := newNonceLocalDB(t, carrier.From(), 0)

	execute := newExecutor(testEthExecCtx(), exec, ldb, nil, nil)
	_, err := execute.execTx(nil, carrier, 0)

	// The invalid payload fails in the execution stage, whose error is folded into the
	// receipt instead of being returned. If the gate had run on the inner transaction,
	// execTx would instead return here with "nonce too high" for its nonce 7.
	require.NoError(t, err)
}

// nonceBumpDriver stands in for the EVM executor's local side. It reports ExecLocalSameTime so
// the proxy bookkeeping reaches it, and its ExecLocal performs the bookkeeping the EVM executor
// performs for a proxy carrier: advance the sender's stored EVM nonce.
type nonceBumpDriver struct {
	*drivers.DriverBase
	addr string
}

func newNonceBumpDriver(addr string) *nonceBumpDriver {
	d := &nonceBumpDriver{DriverBase: &drivers.DriverBase{}, addr: addr}
	d.SetChild(d)
	return d
}

func (d *nonceBumpDriver) GetDriverName() string { return "evm" }

func (d *nonceBumpDriver) ExecutorOrder() int64 { return drivers.ExecLocalSameTime }

func (d *nonceBumpDriver) ExecLocal(tx *types.Transaction, receipt *types.ReceiptData, index int) (*types.LocalDBSet, error) {
	key := secp256k1eth.CaculCoinsEvmAccountKey(d.addr)
	nonce := int64(0)
	if raw, err := d.GetLocalDB().Get(key); err == nil {
		rec := &types.EvmAccountNonce{}
		if types.Decode(raw, rec) == nil {
			nonce = rec.GetNonce()
		}
	}
	return &types.LocalDBSet{KV: []*types.KeyValue{{
		Key:   key,
		Value: types.Encode(&types.EvmAccountNonce{Addr: d.addr, Nonce: nonce + 1}),
	}}}, nil
}

// proxyInnerDriver is the inner transaction's executor for the success-path test. It accepts the
// transaction and reports a successful execution without touching any state.
type proxyInnerDriver struct {
	*drivers.DriverBase
}

func newProxyInnerDriver() *proxyInnerDriver {
	d := &proxyInnerDriver{DriverBase: &drivers.DriverBase{}}
	d.SetChild(d)
	return d
}

func (d *proxyInnerDriver) GetDriverName() string { return "proxyinner" }

func (d *proxyInnerDriver) CheckTx(tx *types.Transaction, index int) error { return nil }

func (d *proxyInnerDriver) Exec(tx *types.Transaction, index int) (*types.Receipt, error) {
	return &types.Receipt{Ty: types.ExecOk}, nil
}

// seedDriver puts a driver into the executor's cache. loadDriver runs Allow on cached drivers
// once ForkCacheDriver is active (it always is in the local test config), so the driver needs
// the API that a registered driver would have received from LoadDriverWithClient.
func seedDriver(execute *executor, name string, driver drivers.Driver) {
	driver.SetAPI(execute.api)
	execute.driverCache[name] = driver
}

func readEvmNonce(t *testing.T, ldb *LocalDB, addr string) int64 {
	t.Helper()
	raw, err := ldb.Get(secp256k1eth.CaculCoinsEvmAccountKey(addr))
	require.NoError(t, err)
	rec := &types.EvmAccountNonce{}
	require.NoError(t, types.Decode(raw, rec))
	return rec.GetNonce()
}

// TestProxyExecFailedCarrierKeepsNonce pins the fix: a carrier whose inner transaction cannot be
// decoded executed nothing, so it must not advance the EVM nonce. If it did, the next carrier
// from the same address would pass the session nonce gate and be kept in the block, and peers
// replaying the block (where the failed carrier is dropped) would reject it.
func TestProxyExecFailedCarrierKeepsNonce(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	// A zero rate execFee returns without touching accounts, and execution errors are folded
	// into the receipt instead of being returned.
	cfg.SetTxFeeConfig(0, 1e7, 1e9)

	proxyAddrHex := cfg.GetModuleConfig().Exec.ProxyExecAddress
	require.NotEmpty(t, proxyAddrHex)
	// Junk Para does not decode into a chain33 transaction, so proxyExecTx fails before
	// anything executes.
	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress(proxyAddrHex), 0, []byte("junk"))
	ldb := newNonceLocalDB(t, carrier.From(), 0)
	execute := newExecutor(testEthExecCtx(), exec, ldb, nil, nil)
	seedDriver(execute, "evm", newNonceBumpDriver(carrier.From()))

	_, err := execute.execTx(nil, carrier, 0)
	require.Error(t, err)
	require.Equal(t, int64(0), readEvmNonce(t, ldb, carrier.From()),
		"a carrier that never executed must not advance the EVM nonce")

	// The next carrier has to be rejected by the session nonce gate. With the phantom nonce it
	// would pass the gate and fail later in the branch (decoding its junk inner transaction).
	next := newEthSignedCarrier(t, cfg, ecommon.HexToAddress(proxyAddrHex), 1, []byte("junk"))
	_, err = execute.execTx(nil, next, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "nonce missmatch")
}

// TestProxyExecNonceMismatchKeepsNonce pins the early-return path: a carrier whose nonce does
// not match the session record is rejected before anything runs, so the record must stay put.
func TestProxyExecNonceMismatchKeepsNonce(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(0, 1e7, 1e9)

	proxyAddrHex := cfg.GetModuleConfig().Exec.ProxyExecAddress
	require.NotEmpty(t, proxyAddrHex)
	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress(proxyAddrHex), 0, []byte("junk"))
	// The record is ahead of the carrier, so the branch rejects it on the nonce check.
	ldb := newNonceLocalDB(t, carrier.From(), 5)
	execute := newExecutor(testEthExecCtx(), exec, ldb, nil, nil)
	seedDriver(execute, "evm", newNonceBumpDriver(carrier.From()))

	_, err := execute.execTx(nil, carrier, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "nonce missmatch")
	require.Equal(t, int64(5), readEvmNonce(t, ldb, carrier.From()),
		"a carrier rejected on the nonce check must not move the record")
}

// TestProxyExecKeptCarrierWithFailedExecutionBumpsNonce pins the other kept path: the inner
// transaction decodes and runs, fails, and the failure is folded into the receipt. The carrier
// itself stays in the block, so the bookkeeping must run exactly as the old defer did - a
// historical block with this shape has to replay identically.
func TestProxyExecKeptCarrierWithFailedExecutionBumpsNonce(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(0, 1e7, 1e9)

	proxyAddrHex := cfg.GetModuleConfig().Exec.ProxyExecAddress
	require.NotEmpty(t, proxyAddrHex)
	to, _ := util.Genaddress()
	inner := util.CreateCoinsTx(cfg, nil, to, 1000)
	// The payload no longer decodes as a coins action, so execution fails after the inner
	// transaction itself was unpacked successfully.
	inner.Payload = []byte("not a valid coins action")
	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress(proxyAddrHex), 0, types.Encode(inner))
	ldb := newNonceLocalDB(t, carrier.From(), 0)
	execute := newExecutor(testEthExecCtx(), exec, ldb, nil, nil)
	seedDriver(execute, "evm", newNonceBumpDriver(carrier.From()))

	_, err := execute.execTx(nil, carrier, 0)
	require.NoError(t, err, "the failure is folded into the receipt, the carrier is kept")
	require.Equal(t, int64(1), readEvmNonce(t, ldb, carrier.From()),
		"a kept carrier must advance the EVM nonce even when its inner execution failed")
}

// TestProxyExecSuccessfulCarrierBumpsNonce pins that a well-formed carrier still performs the
// local bookkeeping after its inner transaction executes successfully.
func TestProxyExecSuccessfulCarrierBumpsNonce(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(0, 1e7, 1e9)
	prevAllow := types.AllowUserExec
	types.AllowUserExec = append(types.AllowUserExec, []byte("proxyinner"))
	t.Cleanup(func() { types.AllowUserExec = prevAllow })

	to, _ := util.Genaddress()
	inner := &types.Transaction{Execer: []byte("proxyinner"), To: to, Payload: []byte("ok")}
	var err error
	inner, err = types.FormatTx(cfg, "proxyinner", inner)
	require.NoError(t, err)

	proxyAddrHex := cfg.GetModuleConfig().Exec.ProxyExecAddress
	require.NotEmpty(t, proxyAddrHex)
	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress(proxyAddrHex), 0, types.Encode(inner))
	ldb := newNonceLocalDB(t, carrier.From(), 0)
	execute := newExecutor(testEthExecCtx(), exec, ldb, nil, nil)
	seedDriver(execute, "evm", newNonceBumpDriver(carrier.From()))
	seedDriver(execute, "proxyinner", newProxyInnerDriver())

	_, err = execute.execTx(nil, carrier, 0)
	require.NoError(t, err)
	require.Equal(t, int64(1), readEvmNonce(t, ldb, carrier.From()),
		"a successful carrier must still advance the EVM nonce")
}

// ctxAtEnvelopeBuildTime returns an executor context whose block time is the second the
// carrier was assembled in. The envelope rule rebuilds Expire from the block time, so the
// context has to use the build second for the carrier to verify; AssembleChain33Tx sets
// Expire to build time plus the fixed envelope lifetime.
func ctxAtEnvelopeBuildTime(carrier *types.Transaction) *executorCtx {
	return &executorCtx{
		height:     1,
		blocktime:  carrier.Expire - int64(3*time.Hour/time.Second),
		difficulty: 1,
	}
}

// failedExecDriver stands in for the EVM executor on the failure path: it accepts the
// transaction and reports an execution error, which execTx folds into the receipt while
// keeping the transaction in the block. It performs no local bookkeeping.
type failedExecDriver struct {
	*drivers.DriverBase
}

func newFailedExecDriver() *failedExecDriver {
	d := &failedExecDriver{DriverBase: &drivers.DriverBase{}}
	d.SetChild(d)
	return d
}

func (d *failedExecDriver) GetDriverName() string { return "evm" }

func (d *failedExecDriver) CheckTx(tx *types.Transaction, index int) error { return nil }

func (d *failedExecDriver) Exec(tx *types.Transaction, index int) (*types.Receipt, error) {
	return nil, errors.New("execution failed")
}

// successNoBumpDriver reports a successful execution but performs no local bookkeeping. It
// isolates the chain33-side bump: a successful transaction must leave the advance to the
// executor, so this driver must see the stored nonce unchanged.
type successNoBumpDriver struct {
	*drivers.DriverBase
}

func newSuccessNoBumpDriver() *successNoBumpDriver {
	d := &successNoBumpDriver{DriverBase: &drivers.DriverBase{}}
	d.SetChild(d)
	return d
}

func (d *successNoBumpDriver) GetDriverName() string { return "evm" }

func (d *successNoBumpDriver) CheckTx(tx *types.Transaction, index int) error { return nil }

func (d *successNoBumpDriver) Exec(tx *types.Transaction, index int) (*types.Receipt, error) {
	return &types.Receipt{Ty: types.ExecOk}, nil
}

// plainEthDriver accepts the transaction but performs no local bookkeeping: its ExecLocal
// returns an empty set, the shape of an EVM executor that leaves the nonce alone for a
// failed receipt.
type plainEthDriver struct {
	*drivers.DriverBase
}

func newPlainEthDriver() *plainEthDriver {
	d := &plainEthDriver{DriverBase: &drivers.DriverBase{}}
	d.SetChild(d)
	return d
}

func (d *plainEthDriver) GetDriverName() string { return "evm" }

// successEthDriver reports a successful execution and performs the EVM local bookkeeping:
// advance the sender's stored EVM nonce. Its ExecutorOrder makes execTxOne run it inline.
type successEthDriver struct {
	*drivers.DriverBase
	addr string
}

func newSuccessEthDriver(addr string) *successEthDriver {
	d := &successEthDriver{DriverBase: &drivers.DriverBase{}, addr: addr}
	d.SetChild(d)
	return d
}

func (d *successEthDriver) GetDriverName() string { return "evm" }

func (d *successEthDriver) ExecutorOrder() int64 { return drivers.ExecLocalSameTime }

func (d *successEthDriver) CheckTx(tx *types.Transaction, index int) error { return nil }

func (d *successEthDriver) Exec(tx *types.Transaction, index int) (*types.Receipt, error) {
	return &types.Receipt{Ty: types.ExecOk}, nil
}

func (d *successEthDriver) ExecLocal(tx *types.Transaction, receipt *types.ReceiptData, index int) (*types.LocalDBSet, error) {
	key := secp256k1eth.CaculCoinsEvmAccountKey(d.addr)
	nonce := int64(0)
	if raw, err := d.GetLocalDB().Get(key); err == nil {
		rec := &types.EvmAccountNonce{}
		if types.Decode(raw, rec) == nil {
			nonce = rec.GetNonce()
		}
	}
	return &types.LocalDBSet{KV: []*types.KeyValue{{
		Key:   key,
		Value: types.Encode(&types.EvmAccountNonce{Addr: d.addr, Nonce: nonce + 1}),
	}}}, nil
}

// nonceKV returns the entry for addr from a LocalDBSet, or nil when it is absent.
func nonceKV(set *types.LocalDBSet, addr string) *types.KeyValue {
	key := secp256k1eth.CaculCoinsEvmAccountKey(addr)
	for _, kv := range set.GetKV() {
		if string(kv.GetKey()) == string(key) {
			return kv
		}
	}
	return nil
}

// nonceKVCount counts the entries for addr in a LocalDBSet.
func nonceKVCount(set *types.LocalDBSet, addr string) int {
	key := secp256k1eth.CaculCoinsEvmAccountKey(addr)
	count := 0
	for _, kv := range set.GetKV() {
		if string(kv.GetKey()) == string(key) {
			count++
		}
	}
	return count
}

// TestExecTxFailedEnvelopeBumpsNonceAndGatesNextVariant pins the defect fix: the first failing
// variant of an eth-signed transaction is kept (and pays its fee), advances the stored EVM
// nonce, and the next Expire variant of the same embedded Ethereum transaction is rejected by
// the pre-fee gate without paying a second fee.
func TestExecTxFailedEnvelopeBumpsNonceAndGatesNextVariant(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(1, 1e7, 1e9)
	cfg.SetDappFork("evm", "ForkEvmExecNonceV2", 0)
	allowEthExecer(t)

	to := ecommon.HexToAddress("0x2222222222222222222222222222222222222222")
	first := newEthSignedCarrier(t, cfg, to, 0, nil)
	second := newEthSignedCarrier(t, cfg, to, 0, nil)

	ldb := newNonceLocalDB(t, first.From(), 0)
	execute := newExecutor(ctxAtEnvelopeBuildTime(first), exec, ldb, nil, nil)
	seedDriver(execute, "evm", newFailedExecDriver())

	fees := 0
	execute.feeCharger = func(*types.Transaction, int) (*types.Receipt, error) {
		fees++
		return &types.Receipt{Ty: types.ExecPack}, nil
	}

	receipt, err := execute.execTx(nil, first, 0)
	require.NoError(t, err, "the failing transaction is kept in the block")
	require.NotNil(t, receipt, "a kept transaction still has a receipt")
	require.Equal(t, 1, fees)
	require.Equal(t, int64(1), readEvmNonce(t, ldb, first.From()),
		"a kept but failed envelope transaction must advance the stored EVM nonce")

	_, err = execute.execTx(nil, second, 0)
	require.ErrorIs(t, err, types.ErrLowNonce,
		"the next variant carries the nonce the first one just consumed")
	require.Equal(t, 1, fees, "the rejected variant must not pay a fee")
}

// TestExecTxEnvelopeFeeFailureKeepsNonce pins the other side: a transaction that fails before
// it is kept in the block - here at the fee step - must not advance the nonce, otherwise the
// signer loses a nonce to a transaction the block never contained.
func TestExecTxEnvelopeFeeFailureKeepsNonce(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(1, 1e7, 1e9)
	cfg.SetDappFork("evm", "ForkEvmExecNonceV2", 0)
	allowEthExecer(t)

	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress("0x3333333333333333333333333333333333333333"), 0, nil)
	ldb := newNonceLocalDB(t, carrier.From(), 0)
	execute := newExecutor(ctxAtEnvelopeBuildTime(carrier), exec, ldb, nil, nil)
	seedDriver(execute, "evm", newPlainEthDriver())
	execute.feeCharger = func(*types.Transaction, int) (*types.Receipt, error) {
		return nil, errors.New("fee failed")
	}

	_, err := execute.execTx(nil, carrier, 0)
	require.Error(t, err)
	require.Equal(t, int64(0), readEvmNonce(t, ldb, carrier.From()),
		"a transaction that never entered the block must not move the nonce")
}

// TestExecLocalTxFailedEnvelopePersistsNonce pins the persistence path: the block-level
// ExecLocal loop has to write the advance for a kept but failed envelope transaction into the
// returned LocalDBSet, which is what the block commits. The driver here emits no nonce entry,
// so the advance comes from the chain33 side.
func TestExecLocalTxFailedEnvelopePersistsNonce(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(1, 1e7, 1e9)
	cfg.SetDappFork("evm", "ForkEvmExecNonceV2", 0)

	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress("0x5555555555555555555555555555555555555555"), 0, nil)
	ldb := newNonceLocalDB(t, carrier.From(), 0)
	execute := newExecutor(ctxAtEnvelopeBuildTime(carrier), exec, ldb, nil, nil)
	seedDriver(execute, "evm", newPlainEthDriver())

	kv, err := execute.execLocalTx(carrier, &types.ReceiptData{Ty: types.ExecPack}, 0)
	require.NoError(t, err)
	require.NotNil(t, nonceKV(kv, carrier.From()),
		"the block-level ExecLocal result must carry the nonce advance")
	require.Equal(t, int64(1), readEvmNonce(t, ldb, carrier.From()),
		"the advance must reach the LocalDB that the block commits")
}

// TestExecLocalTxSuccessfulEnvelopeDoesNotDoubleBump pins the success path: when the executor
// already emits the nonce entry (as the EVM executor does for a successful transaction), the
// chain33 side must not append a second one.
func TestExecLocalTxSuccessfulEnvelopeDoesNotDoubleBump(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(1, 1e7, 1e9)
	cfg.SetDappFork("evm", "ForkEvmExecNonceV2", 0)

	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress("0x6666666666666666666666666666666666666666"), 0, nil)
	ldb := newNonceLocalDB(t, carrier.From(), 0)
	execute := newExecutor(ctxAtEnvelopeBuildTime(carrier), exec, ldb, nil, nil)
	seedDriver(execute, "evm", newSuccessEthDriver(carrier.From()))

	kv, err := execute.execLocalTx(carrier, &types.ReceiptData{Ty: types.ExecOk}, 0)
	require.NoError(t, err)
	require.Equal(t, 1, nonceKVCount(kv, carrier.From()),
		"the chain33 side must not append a second entry next to the executor's")
	require.Equal(t, int64(1), readEvmNonce(t, ldb, carrier.From()),
		"a successful transaction advances the nonce exactly once")
}

// TestExecTxSuccessfulEnvelopeBumpsOnceInline pins the inline success path too: a successful
// transaction advances the nonce through its own ExecLocal, and the new failed-path bump must
// stay out of the way. ForkExecRollback is disabled so the test does not need a store module.
func TestExecTxSuccessfulEnvelopeBumpsOnceInline(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(1, 1e7, 1e9)
	cfg.SetDappFork("evm", "ForkEvmExecNonceV2", 0)
	allowEthExecer(t)

	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress("0x7777777777777777777777777777777777777777"), 0, nil)
	ctx := ctxAtEnvelopeBuildTime(carrier)
	cfg.SetFork("ForkExecRollback", ctx.height+100)

	ldb := newNonceLocalDB(t, carrier.From(), 0)
	execute := newExecutor(ctx, exec, ldb, nil, nil)
	seedDriver(execute, "evm", newSuccessEthDriver(carrier.From()))
	execute.feeCharger = func(*types.Transaction, int) (*types.Receipt, error) {
		return &types.Receipt{Ty: types.ExecPack}, nil
	}

	_, err := execute.execTx(nil, carrier, 0)
	require.NoError(t, err)
	require.Equal(t, int64(1), readEvmNonce(t, ldb, carrier.From()),
		"a successful transaction must advance the nonce exactly once, not twice")
}

// TestExecTxSuccessfulEnvelopeSkipsChain33Bump isolates the guard: the failed-path bump must
// only fire for a transaction whose execution failed. A successful transaction that does no
// local bookkeeping itself must leave the stored nonce unchanged, otherwise the chain33 side
// would add a bump the executor never made.
func TestExecTxSuccessfulEnvelopeSkipsChain33Bump(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(1, 1e7, 1e9)
	cfg.SetDappFork("evm", "ForkEvmExecNonceV2", 0)
	allowEthExecer(t)

	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress("0x9999999999999999999999999999999999999999"), 0, nil)
	ctx := ctxAtEnvelopeBuildTime(carrier)
	cfg.SetFork("ForkExecRollback", ctx.height+100)

	ldb := newNonceLocalDB(t, carrier.From(), 0)
	execute := newExecutor(ctx, exec, ldb, nil, nil)
	seedDriver(execute, "evm", newSuccessNoBumpDriver())
	execute.feeCharger = func(*types.Transaction, int) (*types.Receipt, error) {
		return &types.Receipt{Ty: types.ExecPack}, nil
	}

	_, err := execute.execTx(nil, carrier, 0)
	require.NoError(t, err)
	require.Equal(t, int64(0), readEvmNonce(t, ldb, carrier.From()),
		"the chain33-side bump must not fire for a successful transaction")
}

// TestExecLocalTxFailedEnvelopePinnedBeforeV3 pins the replay guarantee: with
// ForkEthSignEnvelopeV3 off, a kept but failed envelope transaction must not move the nonce,
// so a historical block replays exactly as it was executed.
func TestExecLocalTxFailedEnvelopePinnedBeforeV3(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	cfg.SetTxFeeConfig(1, 1e7, 1e9)
	cfg.SetDappFork("evm", "ForkEvmExecNonceV2", 0)

	carrier := newEthSignedCarrier(t, cfg, ecommon.HexToAddress("0x8888888888888888888888888888888888888888"), 0, nil)
	ctx := ctxAtEnvelopeBuildTime(carrier)
	cfg.SetFork(types.ForkEthSignEnvelopeV3, ctx.height+100)

	ldb := newNonceLocalDB(t, carrier.From(), 0)
	execute := newExecutor(ctx, exec, ldb, nil, nil)
	seedDriver(execute, "evm", newPlainEthDriver())

	kv, err := execute.execLocalTx(carrier, &types.ReceiptData{Ty: types.ExecPack}, 0)
	require.NoError(t, err)
	require.Nil(t, nonceKV(kv, carrier.From()), "V3 off must not add a nonce entry")
	require.Equal(t, int64(0), readEvmNonce(t, ldb, carrier.From()),
		"V3 off must leave the stored EVM nonce unchanged")
}

// allowEthExecer lets checkTx accept the evm execer in these unit tests. Without the plugin
// the execer is not in the default AllowUserExec list, and checkTx rejects it before the
// code under test runs.
func allowEthExecer(t *testing.T) {
	t.Helper()
	prev := types.AllowUserExec
	types.AllowUserExec = append(types.AllowUserExec, []byte("evm"))
	t.Cleanup(func() { types.AllowUserExec = prev })
}
