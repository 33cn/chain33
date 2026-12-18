// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package executor

import (
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/33cn/chain33/common/crypto"
	erpctypes "github.com/33cn/chain33/rpc/ethrpc/types"
	"github.com/33cn/chain33/system/crypto/secp256k1eth"
	drivers "github.com/33cn/chain33/system/dapp"
	ecommon "github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	"github.com/stretchr/testify/require"

	"strings"

	"github.com/33cn/chain33/client"
	"github.com/33cn/chain33/queue"
	"github.com/33cn/chain33/store"
	_ "github.com/33cn/chain33/system"
	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/util"
	"github.com/stretchr/testify/assert"
)

func TestLoadDriverFork(t *testing.T) {

	str := types.GetDefaultCfgstring()
	cfgStr := strings.Replace(str, "Title=\"local\"", "Title=\"chain33\"", 1)
	exec, _ := initEnv(types.MergeCfg(types.ReadFile("../cmd/chain33/chain33.fork.toml"), cfgStr))
	cfg := exec.client.GetConfig()
	execInit(cfg)
	drivers.Register(cfg, "notAllow", newAllowApp, 0)
	var txs []*types.Transaction
	addr, _ := util.Genaddress()
	genkey := util.TestPrivkeyList[0]
	tx := util.CreateCoinsTx(cfg, genkey, addr, types.DefaultCoinPrecision)
	txs = append(txs, tx)
	tx.Execer = []byte("notAllow")
	tx1 := types.CloneTx(tx)
	tx1.Execer = []byte("user.p.para.notAllow")
	tx2 := types.CloneTx(tx)
	tx2.Execer = []byte("user.p.test.notAllow")
	// local fork值 为0, 测试不出fork前的情况
	//types.SetTitleOnlyForTest("chain33")
	t.Log("get fork value", cfg.GetFork("ForkCacheDriver"), cfg.GetTitle())
	cases := []struct {
		height     int64
		driverName string
		tx         *types.Transaction
		index      int
	}{
		{cfg.GetFork("ForkCacheDriver") - 1, "notAllow", tx, 0},
		//相当于平行链交易 使用none执行器
		{cfg.GetFork("ForkCacheDriver") - 1, "none", tx1, 0},
		// index > 0的allow, 但由于是fork之前，所以不会检查allow, 直接采用上一个缓存的，即none执行器
		{cfg.GetFork("ForkCacheDriver") - 1, "none", tx1, 1},
		// 不能通过allow判定 加载none执行器
		{cfg.GetFork("ForkCacheDriver"), "none", tx2, 0},
		// fork之后需要重新判定, index>0 通过allow判定
		{cfg.GetFork("ForkCacheDriver"), "notAllow", tx2, 1},
	}
	ctx := &executorCtx{
		stateHash:  nil,
		blocktime:  time.Now().Unix(),
		difficulty: 1,
		mainHash:   nil,
		parentHash: nil,
	}
	execute := newExecutor(ctx, exec, nil, txs, nil)
	for idx, c := range cases {
		if execute.height != c.height {
			execute.driverCache = make(map[string]drivers.Driver)
			execute.height = c.height
		}
		driver := execute.loadDriver(c.tx, c.index)
		assert.Equal(t, c.driverName, driver.GetDriverName(), "case index=%d", idx)
	}
}

type notAllowApp struct {
	*drivers.DriverBase
}

func newAllowApp() drivers.Driver {
	app := &notAllowApp{DriverBase: &drivers.DriverBase{}}
	app.SetChild(app)
	return app
}

func (app *notAllowApp) GetDriverName() string {
	return "notAllow"
}

func (app *notAllowApp) Allow(tx *types.Transaction, index int) error {

	if app.GetHeight() == 0 {
		return types.ErrActionNotSupport
	}
	// 这里简单模拟 同比交易不同action 的allow限定，大于0 只是配合上述测试用例
	if index > 0 || string(tx.Execer) == "notAllow" {
		return nil
	}
	return types.ErrActionNotSupport
}

func TestProxyExec(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	ctx := &executorCtx{
		stateHash:  nil,
		height:     0,
		blocktime:  time.Now().Unix(),
		difficulty: 1,
		mainHash:   nil,
		parentHash: nil,
	}

	execute := newExecutor(ctx, exec, nil, nil, nil)
	//测试解析代理地址
	proxyAddr := ecommon.HexToAddress("0x0000000000000000000000000000000000200005")
	var hexKey = "7939624566468cfa3cb2c9f39d5ad83bdc7cf4356bfd1a7b8094abda6b0699d1"
	sk, err := ethcrypto.ToECDSA(ecommon.FromHex(hexKey))
	assert.Nil(t, err)

	signer := ethtypes.NewEIP155Signer(big.NewInt(3999))
	//构建eth交易
	to, _ := util.Genaddress()
	//coins 转账，没有签名的裸交易
	coinsTx := util.CreateCoinsTx(cfg, nil, to, 1000)
	etx := ethtypes.NewTransaction(uint64(0), proxyAddr, big.NewInt(0), 3000000, big.NewInt(10e9), types.Encode(coinsTx))
	signtx, err := ethtypes.SignTx(etx, signer, sk)
	assert.Nil(t, err)
	v, r, s := signtx.RawSignatureValues()
	cv, err := erpctypes.CaculateRealV(v, signtx.ChainId().Uint64(), signtx.Type())
	assert.Nil(t, err)
	sig := make([]byte, 65)
	copy(sig[32-len(r.Bytes()):32], r.Bytes())
	copy(sig[64-len(s.Bytes()):64], s.Bytes())
	sig[64] = cv
	txSha3 := signer.Hash(signtx)
	pubkey, err := ethcrypto.Ecrecover(txSha3.Bytes(), sig)
	assert.Nil(t, err)
	assembleTx := erpctypes.AssembleChain33Tx(signtx, sig, pubkey, cfg)
	//checkSign
	err = execute.checkTx(assembleTx, 0)
	assert.Errorf(t, err, "ErrExecNameNotAllow")
	types.AllowUserExec = append(types.AllowUserExec, []byte("evm"))
	err = execute.checkTx(assembleTx, 0)
	assert.Nil(t, err)

	crypto.Init(cfg.GetModuleConfig().Crypto, map[string][]byte{
		secp256k1eth.Name: cfg.GetSubConfig().Crypto[secp256k1eth.Name],
	})
	assert.True(t, assembleTx.CheckSign(0))
	//解析交易
	realTx, err := execute.proxyExecTx(assembleTx)
	assert.Nil(t, err)
	assert.Equal(t, "0xa42431da868c58877a627cc71dc95f01bf40c196", realTx.From())
	testTx := realTx.Clone()
	testTx.Signature = nil

	//与原始交易对比
	assert.Equal(t, coinsTx.Hash(), testTx.Hash())
}

// TestProxyExecRejectsRewrittenEnvelope: proxy execution replaces the block transaction
// with the one packed in Para before checkTx runs, so the envelope rule never sees the
// carrier. It has to be applied to the transaction as it appears in the block, otherwise a
// block producer can rewrite the envelope of a proxy carrier without the rule ever running.
func TestProxyExecRejectsRewrittenEnvelope(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	proxyAddrHex := cfg.GetModuleConfig().Exec.ProxyExecAddress
	require.NotEmpty(t, proxyAddrHex)
	cfg.SetFork("ForkProxyExec", 0)
	cfg.SetFork(types.ForkEthSignEnvelope, 0)

	proxyAddr := ecommon.HexToAddress(proxyAddrHex)
	sk, err := ethcrypto.ToECDSA(ecommon.FromHex("7939624566468cfa3cb2c9f39d5ad83bdc7cf4356bfd1a7b8094abda6b0699d1"))
	require.NoError(t, err)
	to, _ := util.Genaddress()
	coinsTx := util.CreateCoinsTx(cfg, nil, to, 1000)
	etx := ethtypes.NewTransaction(uint64(0), proxyAddr, big.NewInt(0), 3000000, big.NewInt(10e9), types.Encode(coinsTx))
	signer := ethtypes.NewEIP155Signer(big.NewInt(3999))
	signtx, err := ethtypes.SignTx(etx, signer, sk)
	require.NoError(t, err)
	v, r, s := signtx.RawSignatureValues()
	cv, err := erpctypes.CaculateRealV(v, signtx.ChainId().Uint64(), signtx.Type())
	require.NoError(t, err)
	sig := make([]byte, 65)
	copy(sig[32-len(r.Bytes()):32], r.Bytes())
	copy(sig[64-len(s.Bytes()):64], s.Bytes())
	sig[64] = cv
	txSha3 := signer.Hash(signtx)
	pubkey, err := ethcrypto.Ecrecover(txSha3.Bytes(), sig)
	require.NoError(t, err)
	crypto.Init(cfg.GetModuleConfig().Crypto, map[string][]byte{
		secp256k1eth.Name: cfg.GetSubConfig().Crypto[secp256k1eth.Name],
	})
	assembleTx := erpctypes.AssembleChain33Tx(signtx, sig, pubkey, cfg)
	types.AllowUserExec = append(types.AllowUserExec, []byte("evm"))

	ctx := &executorCtx{
		stateHash:  nil,
		height:     1,
		blocktime:  time.Now().Unix(),
		difficulty: 1,
		mainHash:   nil,
		parentHash: nil,
	}
	execute := newExecutor(ctx, exec, nil, nil, nil)
	require.NoError(t, assembleTx.CheckEthSignEnvelopeAtBlockTime(cfg, ctx.height, ctx.blocktime))

	rewritten := assembleTx.Clone()
	rewritten.Fee++
	// the rule is fork-gated: scheduled for a later height, the same rewrite is not
	// rejected here, which is what keeps already-mined blocks replaying unchanged
	cfg.SetFork(types.ForkEthSignEnvelope, ctx.height+100)
	require.NoError(t, rewritten.CheckEthSignEnvelopeAtBlockTime(cfg, ctx.height, ctx.blocktime))
	cfg.SetFork(types.ForkEthSignEnvelope, 0)

	_, err = execute.execTx(nil, rewritten, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "fee")
}

// TestProxyExecVersionRule: the block transaction of a proxy carrier is replaced by the
// inner transaction before checkTx runs, so the carrier's own version has to be validated
// before the swap. The envelope rule is not sufficient: it is fork-gated and only applies
// when the carrier has a decodable Note.
func TestProxyExecVersionRule(t *testing.T) {
	exec, _ := initEnv(types.GetDefaultCfgstring())
	cfg := exec.client.GetConfig()
	proxyAddrHex := cfg.GetModuleConfig().Exec.ProxyExecAddress
	require.NotEmpty(t, proxyAddrHex)
	cfg.SetFork("ForkProxyExec", 0)
	cfg.SetTxFeeConfig(0, 1e7, 1e9)
	prevAllow := types.AllowUserExec
	types.AllowUserExec = append(types.AllowUserExec, []byte("evm"))
	t.Cleanup(func() { types.AllowUserExec = prevAllow })

	proxyAddr := ecommon.HexToAddress(proxyAddrHex)
	to, _ := util.Genaddress()
	inner := util.CreateCoinsTx(cfg, nil, to, 1000)
	carrier := newEthSignedCarrier(t, cfg, proxyAddr, 0, types.Encode(inner))
	ldb := newNonceLocalDB(t, carrier.From(), 0)

	clearNote := func(tx *types.Transaction) {
		var action types.EVMContractAction4Chain33
		require.NoError(t, types.Decode(tx.Payload, &action))
		action.Note = ""
		tx.Payload = types.Encode(&action)
	}
	for _, tc := range []struct {
		name       string
		forkActive bool
		emptyNote  bool
		version    int32
	}{
		{"fork off, note set, version 1", false, false, 1},
		{"fork off, note set, version -1", false, false, -1},
		{"fork off, note empty, version 1", false, true, 1},
		{"fork off, note empty, version -1", false, true, -1},
		{"fork on, note set, version 1", true, false, 1},
		{"fork on, note set, version -1", true, false, -1},
		{"fork on, note empty, version 1", true, true, 1},
		{"fork on, note empty, version -1", true, true, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.forkActive {
				cfg.SetFork(types.ForkEthSignEnvelope, 0)
			} else {
				cfg.SetFork(types.ForkEthSignEnvelope, testEthExecCtx().height+100)
			}
			tx := carrier.Clone()
			tx.Version = tc.version
			if tc.emptyNote {
				clearNote(tx)
			}
			execute := newExecutor(testEthExecCtx(), exec, ldb, nil, nil)
			_, err := execute.execTx(nil, tx, 0)
			require.ErrorIs(t, err, types.ErrVersion)
		})
	}

	for _, version := range []int32{1, -1} {
		t.Run(fmt.Sprintf("inner version %d", version), func(t *testing.T) {
			cfg.SetFork(types.ForkEthSignEnvelope, 0)
			innerTx := util.CreateCoinsTx(cfg, nil, to, 1000)
			innerTx.Version = version
			tx := newEthSignedCarrier(t, cfg, proxyAddr, 0, types.Encode(innerTx))
			execute := newExecutor(testEthExecCtx(), exec, newNonceLocalDB(t, tx.From(), 0), nil, nil)
			_, err := execute.execTx(nil, tx, 0)
			require.ErrorIs(t, err, types.ErrVersion)
		})
	}
}

// feeTestApp 用于execFee测试
type feeTestApp struct {
	*drivers.DriverBase
	driverName string
}

func newFeeTestApp() drivers.Driver {
	app := &feeTestApp{DriverBase: &drivers.DriverBase{}, driverName: "feetest"}
	app.SetChild(app)
	return app
}

func (app *feeTestApp) GetDriverName() string {
	return app.driverName
}

func newFeeTestFreeApp() drivers.Driver {
	app := &feeTestApp{DriverBase: &drivers.DriverBase{}, driverName: "feetestfree"}
	app.SetChild(app)
	app.SetIsFree(true)
	return app
}

func TestExecFee(t *testing.T) {
	// 注册测试驱动
	defaultCfg := types.NewChain33Config(types.GetDefaultCfgstring())
	drivers.Register(defaultCfg, "feetest", newFeeTestApp, 0)
	drivers.Register(defaultCfg, "feetestfree", newFeeTestFreeApp, 0)

	cases := []struct {
		title        string
		paraTitle    string // 空表示非平行链
		height       int64
		forkHeight   int64
		minTxFeeRate int64
		execer       string
		expectFee    bool // 是否期望调用 processFee
	}{
		{
			title:        "平行链, 高度在ForkParaFee之前, 不收费",
			paraTitle:    "user.p.tname.",
			height:       5,
			forkHeight:   10,
			minTxFeeRate: 100,
			execer:       "feetest",
			expectFee:    false,
		},
		{
			title:        "平行链, 高度在ForkParaFee之后, feeRate>0, !IsFree, 收费",
			paraTitle:    "user.p.tname.",
			height:       15,
			forkHeight:   10,
			minTxFeeRate: 100,
			execer:       "feetest",
			expectFee:    true,
		},
		{
			title:        "平行链, 高度在ForkParaFee之后, feeRate==0, 不收费",
			paraTitle:    "user.p.tname.",
			height:       15,
			forkHeight:   10,
			minTxFeeRate: 0,
			execer:       "feetest",
			expectFee:    false,
		},
		{
			title:        "平行链, 高度在ForkParaFee之后, feeRate>0, IsFree, 不收费",
			paraTitle:    "user.p.tname.",
			height:       15,
			forkHeight:   10,
			minTxFeeRate: 100,
			execer:       "feetestfree",
			expectFee:    false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			cfgstring := types.GetDefaultCfgstring()
			// 将默认local标题替换为目标标题, 确保needSetForkZero()正确初始化para fork
			cfgstring = strings.Replace(cfgstring, `Title="local"`, `Title="`+tc.paraTitle+`"`, 1)
			cfg := types.NewChain33Config(cfgstring)
			// needSetForkZero() 已将 ForkParaFee 置0, 覆盖为目标值
			forks, _ := cfg.GetForks()
			forks["ForkParaFee"] = tc.forkHeight
			cfg.SetMinFee(tc.minTxFeeRate)

			q := queue.New("channel")
			q.SetConfig(cfg)
			st := store.New(cfg)
			st.SetQueueClient(q.Client())
			defer st.Close()

			exec := New(cfg)
			exec.client = q.Client()
			exec.qclient, _ = client.New(exec.client, nil)

			priv := util.TestPrivkeyList[0]
			tx := util.CreateTxWithExecer(cfg, priv, tc.execer)
			// 不手动设置Fee, FormatTxExt会根据minTxFeeRate计算

			ctx := &executorCtx{
				height:     tc.height,
				blocktime:  time.Now().Unix(),
				difficulty: 1,
			}
			execute := newExecutor(ctx, exec, nil, []*types.Transaction{tx}, nil)

			receipt, err := execute.execFee(tx, 0)
			if tc.expectFee {
				// processFee被调用, 因账户余额为0而返回ErrNoBalance
				assert.Equal(t, types.ErrNoBalance, err)
				assert.Nil(t, receipt)
			} else {
				assert.Nil(t, err)
				if receipt == nil {
					t.Fatal("receipt must not be nil when no error")
				}
				assert.Equal(t, int32(types.ExecPack), receipt.Ty)
				assert.Equal(t, 0, len(receipt.KV))
			}
		})
	}
}
