// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"bytes"
	"encoding/json"
	"io/ioutil"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fmt"

	"github.com/33cn/chain33/common/address"
	stypes "github.com/33cn/chain33/system/crypto/secp256k1eth/types"
	"github.com/33cn/chain33/types/chaincfg"
	tml "github.com/BurntSushi/toml"
)

// Create ...
type Create func(cfg *Chain33Config)

// 区块链共识相关的参数，重要参数不要随便修改
var (
	AllowUserExec = [][]byte{ExecerNone}
	EmptyValue    = []byte("FFFFFFFFemptyBVBiCj5jvE15pEiwro8TQRGnJSNsJF") //这字符串表示数据库中的空值
	cliSysParam   = make(map[string]*Chain33Config)                       // map key is title
	regModuleInit = make(map[string]Create)
	regExecInit   = make(map[string]Create)
	runonce       = sync.Once{}
)

// coin conversation
const (
	ShowPrecisionNum int64 = 4      //cli命令显示保留4位
	MaxCoin          int64 = 1e9    // 1e17/1e8
	MaxFloatCharNum  int   = 15     //float64最大可精确表示15个字符的浮点数，小数点占一位，小数点位置不确定，不好确定最大值
	MaxTxSize              = 100000 //100K
	MaxTxGroupSize   int32 = 20
	MaxBlockSize           = 20000000 //20M
	MaxTxsPerBlock         = 100000
	MaxTokenBalance  int64 = 900 * 1e8 * DefaultCoinPrecision //缺省900亿，小数位精度为1e8, 900*1e16 大约为int64最大可表示范围
	DefaultMinFee    int64 = 1e5
)

// Chain33Config ...
type Chain33Config struct {
	mcfg       *Config
	scfg       *ConfigSubModule
	minerExecs []string
	title      string

	mu               sync.Mutex
	chainConfig      map[string]interface{}
	mver             *mversion
	blacklist        atomic.Pointer[accountBlacklist]
	coinExec         string
	coinSymbol       string
	coinPrecision    int64
	tokenPrecision   int64
	forks            *Forks
	disableCheckFork bool
	chainID          int32
}

// ChainParam 结构体
type ChainParam struct {
	MaxTxNumber  int64
	PowLimitBits uint32
}

// RegFork Reg 注册每个模块的自动初始化函数
func RegFork(name string, create Create) {
	if create == nil {
		panic("config: Register Module Init is nil")
	}
	if _, dup := regModuleInit[name]; dup {
		panic("config: Register Init called twice for driver " + name)
	}
	regModuleInit[name] = create
}

// RegForkInit ...
func RegForkInit(cfg *Chain33Config) {
	for _, item := range regModuleInit {
		item(cfg)
	}
}

// RegExec ...
func RegExec(name string, create Create) {
	if create == nil {
		panic("config: Register Exec Init is nil")
	}
	if _, dup := regExecInit[name]; dup {
		panic("config: Register Exec called twice for driver " + name)
	}
	regExecInit[name] = create
}

// RegExecInit ...
func RegExecInit(cfg *Chain33Config) {
	runonce.Do(func() {
		for _, item := range regExecInit {
			item(cfg)
		}
	})
}

// NewChain33Config ...
func NewChain33Config(cfgstring string) *Chain33Config {
	chain33Cfg := NewChain33ConfigNoInit(cfgstring)
	chain33Cfg.chain33CfgInit(chain33Cfg.mcfg)
	return chain33Cfg
}

// NewChain33ConfigNoInit ...
func NewChain33ConfigNoInit(cfgstring string) *Chain33Config {
	cfg, sub := InitCfgString(cfgstring)
	chain33Cfg := &Chain33Config{
		mcfg:             cfg,
		scfg:             sub,
		minerExecs:       []string{"ticket"}, //挖矿的合约名单，适配旧配置，默认ticket
		title:            cfg.Title,
		chainConfig:      make(map[string]interface{}),
		coinExec:         DefaultCoinsExec,
		coinSymbol:       DefaultCoinsSymbol,
		coinPrecision:    DefaultCoinPrecision,
		tokenPrecision:   DefaultCoinPrecision, //缺省和coinPrecision一致
		forks:            &Forks{make(map[string]int64)},
		chainID:          cfg.ChainID,
		disableCheckFork: cfg.DisableForkCheck,
	}
	// 先将每个模块的fork初始化到Chain33Config中，然后如果需要再将toml中的替换
	chain33Cfg.setDefaultConfig()
	chain33Cfg.setFlatConfig(cfgstring)
	chain33Cfg.setMver(cfgstring)
	// TODO 需要测试是否与NewChain33Config分开
	RegForkInit(chain33Cfg)
	RegExecInit(chain33Cfg)

	//设置生成账户地址的版本号
	address.SetNormalAddrVer(cfg.AddrVer)

	return chain33Cfg
}

// GetModuleConfig ...
func (c *Chain33Config) GetModuleConfig() *Config {
	return c.mcfg
}

// GetSubConfig ...
func (c *Chain33Config) GetSubConfig() *ConfigSubModule {
	return c.scfg
}

// EthAssembleParams returns the parameters the eth transaction assembler reads from this
// config. The assembler and the signature verifier both use this mapping, so the rebuilt
// envelope and the produced envelope cannot drift.
func (c *Chain33Config) EthAssembleParams(now time.Time) stypes.AssembleParams {
	return stypes.AssembleParams{
		ChainID:       c.GetChainID(),
		EVMExecer:     c.ExecName("evm"),
		MinTxFeeRate:  c.GetMinTxFeeRate(),
		CoinPrecision: c.GetCoinPrecision(),
		IsPara:        c.IsPara(),
		Now:           now,
	}
}

// DisableCheckFork ...
func (c *Chain33Config) DisableCheckFork(d bool) {
	c.disableCheckFork = d
}

// GetForks ...
func (c *Chain33Config) GetForks() (map[string]int64, error) {
	if c.forks == nil {
		return nil, ErrNotFound
	}
	return c.forks.forks, nil
}

func (c *Chain33Config) setDefaultConfig() {
	c.S("TestNet", false)
	c.SetMinFee(DefaultMinFee)
	for key, cfg := range chaincfg.LoadAll() {
		c.S("cfg."+key, cfg)
	}
	//防止报error 错误，不影响功能
	if !c.HasConf("cfg.chain33") {
		c.S("cfg.chain33", "")
	}
	if !c.HasConf("cfg.local") {
		c.S("cfg.local", "")
	}
}

func (c *Chain33Config) setFlatConfig(cfgstring string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cfg := make(map[string]interface{})
	if _, err := tml.Decode(cfgstring, &cfg); err != nil {
		panic(err)
	}
	flat := FlatConfig(cfg)
	for k, v := range flat {
		c.setChainConfig("config."+k, v)
	}
}

func (c *Chain33Config) setChainConfig(key string, value interface{}) {
	c.chainConfig[key] = value
}

func (c *Chain33Config) getChainConfig(key string) (value interface{}, err error) {
	if data, ok := c.chainConfig[key]; ok {
		return data, nil
	}
	//报错警告
	tlog.Error("chain config " + key + " not found")
	return nil, ErrNotFound
}

// Init 初始化
func (c *Chain33Config) chain33CfgInit(cfg *Config) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.forks == nil {
		c.forks = &Forks{}
	}
	c.forks.RegisterSystemFork()

	if cfg != nil {
		if c.isLocal() {
			c.setTestNet(true)
		} else {
			c.setTestNet(cfg.TestNet)
		}

		if cfg.Wallet.MinFee < cfg.Mempool.MinTxFeeRate {
			panic("config must meet: wallet.minFee >= mempool.minTxFeeRate")
		}
		if cfg.Mempool.MaxTxFeeRate == 0 {
			cfg.Mempool.MaxTxFeeRate = 1e7 //0.1 coins
		}
		if cfg.Mempool.MaxTxFee == 0 {
			cfg.Mempool.MaxTxFee = 1e9 // 10 coins
		}
		c.setTxFeeConfig(cfg.Mempool.MinTxFeeRate, cfg.Mempool.MaxTxFeeRate, cfg.Mempool.MaxTxFee)
		if cfg.Consensus != nil {
			c.setMinerExecs(cfg.Consensus.MinerExecs)
		}
		c.setChainConfig("FixTime", cfg.FixTime)

		//coinExec默认coins执行器, 如果配置了coinExec，用户必须实现相应的合约
		c.coinExec = DefaultCoinsExec
		if len(cfg.CoinExec) > 0 {
			if strings.Contains(cfg.CoinExec, "-") {
				panic("config CoinExec must without '-'")
			}
			c.coinExec = cfg.CoinExec
		}

		if cfg.CoinSymbol != "" {
			if strings.Contains(cfg.CoinSymbol, "-") {
				panic("config CoinSymbol must without '-'")
			}
			c.coinSymbol = cfg.CoinSymbol
		} else {
			if c.isPara() {
				panic("must config CoinSymbol in para chain")
			}
			c.coinSymbol = DefaultCoinsSymbol
		}

		//配置coinPrecision支持0~8, 最大8,也就是1e8
		c.coinPrecision = DefaultCoinPrecision
		if cfg.CoinPrecision > 0 {
			if !checkPrecision(cfg.CoinPrecision) {
				panic(fmt.Sprintf("config coinPrecision=%d should be 1~100000000", cfg.CoinPrecision))
			}
			c.coinPrecision = cfg.CoinPrecision
		}

		c.tokenPrecision = DefaultCoinPrecision
		if cfg.TokenPrecision > 0 {
			if !checkPrecision(cfg.TokenPrecision) {
				panic(fmt.Sprintf("config tokenPrecision=%d should be 1~100000000", cfg.TokenPrecision))
			}
			c.tokenPrecision = cfg.TokenPrecision
		}
		//TxHeight
		c.setChainConfig("TxHeight", cfg.TxHeight)

		if cfg.RPC != nil && cfg.RPC.ParaChain.MainChainGrpcAddr == "" {
			cfg.RPC.ParaChain.MainChainGrpcAddr = "localhost:8802"
		}

	}
	if c.isLocal() {
		c.setChainConfig("Debug", true)
	}
	if c.needSetForkZero() { //local 只用于单元测试
		if c.isLocal() {
			c.forks.setLocalFork()
		} else {
			c.forks.setForkForParaZero()
		}
	} else {
		if cfg != nil && cfg.Fork != nil {
			c.initForkConfig(cfg.Fork)
		}
	}
	// CIP-002 P1: ForkQuantumV1 is the governance activation switch for the
	// leanSPHINCS crypto driver and the pq-v2 address driver.
	c.applyQuantumForkActivation()
	// 更新fork配置信息
	if c.mver != nil {
		c.mver.UpdateFork(c.forks)
	}
	// 黑名单快照依赖最终的fork高度与mver版本表，必须在两者都就绪之后构建
	c.initAccountBlacklist(cfg)
	// leanSPHINCS 与 pq-v2 地址驱动必须同时启用且启用高度一致，否则会出现
	// 签名可按 pq 地址派生付款人、收款地址却仍被拒绝的本地配置。
	if err := c.CheckPQConfig(); err != nil {
		panic(err)
	}
}

// 只检查是否是10的指数，不限制最大精度
func checkPrecision(precision int64) bool {
	s := strconv.Itoa(int(precision))
	n := strings.Count(s, "0")
	calc := math.Pow10(n)
	return precision == int64(calc)
}

// needSetForkZero reports whether the chain should use the legacy all-fork-zero
// test defaults. An explicit [fork.system] section is always honored, including
// for local development chains.
//
// Upgrade note: existing local configs that only list part of [fork.system]
// now enter the complete fork check and fail at startup until all registered
// forks (including the three Quantum keys and [fork.sub.pq]) are present.
// With DisableForkCheck=true the check is skipped, but forks missing from the
// explicit section keep their registered test-net heights instead of all zero.
func (c *Chain33Config) needSetForkZero() bool {
	if c.isLocal() {
		return c.mcfg == nil || c.mcfg.Fork == nil || c.mcfg.Fork.System == nil
	} else if c.isPara() &&
		(c.mcfg == nil || c.mcfg.Fork == nil || c.mcfg.Fork.System == nil) &&
		!c.mcfg.EnableParaFork {
		//如果para 没有配置fork，那么默认所有的fork 为 0（一般只用于测试）
		return true
	}
	return false
}

func (c *Chain33Config) setTestNet(isTestNet bool) {
	if !isTestNet {
		c.setChainConfig("TestNet", false)
		return
	}
	c.setChainConfig("TestNet", true)
	//const 初始化TestNet 的初始化参数
}

// GetP 获取ChainParam
func (c *Chain33Config) GetP(height int64) *ChainParam {
	conf := Conf(c, "mver.consensus")
	chain := &ChainParam{}
	chain.MaxTxNumber = conf.MGInt("maxTxNumber", height)
	chain.PowLimitBits = uint32(conf.MGInt("powLimitBits", height))
	return chain
}

// GetMinerExecs 获取挖矿的合约名单
func (c *Chain33Config) GetMinerExecs() []string {
	return c.minerExecs
}

func (c *Chain33Config) setMinerExecs(execs []string) {
	if len(execs) > 0 {
		c.minerExecs = execs
	}
}

// GetFundAddr 获取基金账户地址
func (c *Chain33Config) GetFundAddr() string {
	return c.MGStr("mver.consensus.fundKeyAddr", 0)
}

// G 获取ChainConfig中的配置
func (c *Chain33Config) G(key string) (value interface{}, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	value, err = c.getChainConfig(key)
	return
}

// MG 获取mver config中的配置
func (c *Chain33Config) MG(key string, height int64) (value interface{}, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.mver == nil {
		panic("mver is nil")
	}
	return c.mver.Get(key, height)
}

// GStr 获取ChainConfig中的字符串格式
func (c *Chain33Config) GStr(name string) string {
	value, err := c.G(name)
	if err != nil {
		return ""
	}
	if i, ok := value.(string); ok {
		return i
	}
	return ""
}

// MGStr 获取mver config 中的字符串格式
func (c *Chain33Config) MGStr(name string, height int64) string {
	value, err := c.MG(name, height)
	if err != nil {
		return ""
	}
	if i, ok := value.(string); ok {
		return i
	}
	return ""
}

func parseInt(value interface{}) int64 {
	if i, ok := value.(int64); ok {
		return i
	}
	if s, ok := value.(string); ok {
		if strings.HasPrefix(s, "0x") {
			i, err := strconv.ParseUint(s, 0, 64)
			if err == nil {
				return int64(i)
			}
		}
	}
	return 0
}

// GInt 解析ChainConfig配置
func (c *Chain33Config) GInt(name string) int64 {
	value, err := c.G(name)
	if err != nil {
		return 0
	}
	return parseInt(value)
}

// MGInt 解析mver config 配置
func (c *Chain33Config) MGInt(name string, height int64) int64 {
	value, err := c.MG(name, height)
	if err != nil {
		return 0
	}
	return parseInt(value)
}

// IsEnable 解析ChainConfig配置
func (c *Chain33Config) IsEnable(name string) bool {
	isenable, err := c.G(name)
	if err == nil && isenable.(bool) {
		return true
	}
	return false
}

// MIsEnable 解析mver config 配置
func (c *Chain33Config) MIsEnable(name string, height int64) bool {
	isenable, err := c.MG(name, height)
	if err == nil && isenable.(bool) {
		return true
	}
	return false
}

// HasConf 解析chainConfig配置
func (c *Chain33Config) HasConf(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.chainConfig[key]
	return ok
}

// S 设置chainConfig配置
func (c *Chain33Config) S(key string, value interface{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if strings.HasPrefix(key, "config.") {
		if !c.isLocal() && !c.isTestPara() { //only local and test para can modify for test
			panic("prefix config. is readonly")
		}
		tlog.Error("modify " + key + " is only for test")
	}
	c.setChainConfig(key, value)
}

// SetTitleOnlyForTest set title only for test use
func (c *Chain33Config) SetTitleOnlyForTest(ti string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.title = ti

}

// GetTitle 获取title
func (c *Chain33Config) GetTitle() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.title
}

// GetCoinSymbol 获取 coin symbol
func (c *Chain33Config) GetCoinSymbol() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.coinSymbol
}

// GetCoinExec 获取 coin symbol
func (c *Chain33Config) GetCoinExec() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.coinExec
}

// GetCoinPrecision 获取 coin 精度，缺省小数点后8位， 1e8
func (c *Chain33Config) GetCoinPrecision() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.coinPrecision
}

// GetTokenPrecision 获取 token 精度，缺省小数点后8位， 1e8
func (c *Chain33Config) GetTokenPrecision() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tokenPrecision
}

func (c *Chain33Config) isLocal() bool {
	return c.title == "local"
}

// IsLocal 是否locak title
func (c *Chain33Config) IsLocal() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isLocal()
}

// GetMinTxFeeRate get min transaction fee rate
func (c *Chain33Config) GetMinTxFeeRate() int64 {
	return c.GInt("MinTxFeeRate")
}

// GetMaxTxFeeRate get max transaction fee rate
func (c *Chain33Config) GetMaxTxFeeRate() int64 {
	return c.GInt("MaxTxFeeRate")
}

// GetMaxTxFee get max transaction fee by blockheight
func (c *Chain33Config) GetMaxTxFee(height int64) int64 {

	if c.IsFork(height, "ForkMaxTxFeeV1") {
		conf := Conf(c, "mver.mempool")
		if conf.MGInt("maxTxFee", height) != 0 {
			return conf.MGInt("maxTxFee", height)
		}

	}
	return c.GInt("MaxTxFee")
}

// SetTxFeeConfig 设置交易费相关配置
func (c *Chain33Config) SetTxFeeConfig(minTxFeeRate, maxTxFeeRate, maxTxFee int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setTxFeeConfig(minTxFeeRate, maxTxFeeRate, maxTxFee)
}

func (c *Chain33Config) setTxFeeConfig(minTxFeeRate, maxTxFeeRate, maxTxFee int64) {
	if minTxFeeRate < 0 {
		panic("minTxFeeRate less than zero")
	}

	if minTxFeeRate > maxTxFeeRate || maxTxFeeRate > maxTxFee {
		panic("SetTxFee, tx fee must meet, minTxFeeRate <= maxTxFeeRate <= maxTxFee")
	}
	c.setChainConfig("MinTxFeeRate", minTxFeeRate)
	c.setChainConfig("MaxTxFeeRate", maxTxFeeRate)
	c.setChainConfig("MaxTxFee", maxTxFee)
	c.setChainConfig("MinBalanceTransfer", minTxFeeRate*10)
}

// SetMinFee 设置最小费用
func (c *Chain33Config) SetMinFee(fee int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setTxFeeConfig(fee, fee*100, fee*10000)
}

func (c *Chain33Config) isPara() bool {
	return strings.Count(c.title, ".") == 3 && strings.HasPrefix(c.title, ParaKeyX)
}

func (c *Chain33Config) isTestPara() bool {
	return strings.Count(c.title, ".") == 3 && strings.HasPrefix(c.title, ParaKeyX) && strings.HasSuffix(c.title, "test.")
}

// IsPara 是否平行链
func (c *Chain33Config) IsPara() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isPara()
}

// IsParaExecName 是否平行链执行器
func IsParaExecName(exec string) bool {
	return strings.HasPrefix(exec, ParaKeyX)
}

// IsMyParaExecName 是否是我的para链的执行器
func (c *Chain33Config) IsMyParaExecName(exec string) bool {
	return IsParaExecName(exec) && strings.HasPrefix(exec, c.GetTitle())
}

// IsSpecificParaExecName 是否是某一个平行链的执行器
func IsSpecificParaExecName(title, exec string) bool {
	return IsParaExecName(exec) && strings.HasPrefix(exec, title)
}

// 检查是否为配置中的转发执行器
func isForwardTxExecer(cfg *Chain33Config, execer string) bool {

	for _, exec := range cfg.GetModuleConfig().RPC.ParaChain.ForwardExecs {
		if exec == "all" || strings.HasSuffix(execer, exec) {
			return true
		}
	}
	return false
}

func isForwardTxActionName(cfg *Chain33Config, tx *Transaction) bool {

	actionNames := cfg.GetModuleConfig().RPC.ParaChain.ForwardActionNames
	if len(actionNames) == 0 {
		return true
	}
	name := tx.ActionName()
	for _, n := range actionNames {
		if n == name {
			return true
		}
	}
	return false

}

// IsForward2MainChainTx 检查交易是否转发到主链, 此类交易需要在主链执行或优先执行
func IsForward2MainChainTx(cfg *Chain33Config, tx *Transaction) bool {

	// 主链不需要转发逻辑
	if !cfg.IsPara() {
		return false
	}

	execer := string(tx.GetExecer())
	// 非本平行链的其他交易, 包括主链/其他平行链交易, 转发到主链
	if !IsSpecificParaExecName(cfg.GetTitle(), execer) {
		return true
	}
	// 本平行链特殊类型交易, 根据配置转发到主链
	if isForwardTxExecer(cfg, execer) && isForwardTxActionName(cfg, tx) {
		return true
	}

	// 交易组解析, 此处不进行错误判定
	txs, _ := tx.GetTxGroup()
	// 交易组内包含了需要转发的交易, 则整个交易组需要转发到主链
	for _, gtx := range txs.GetTxs() {
		if isForwardTxExecer(cfg, string(gtx.GetExecer())) && isForwardTxActionName(cfg, gtx) {
			return true
		}
	}

	return false
}

// GetParaExecTitleName 如果是平行链执行器，获取对应title
func GetParaExecTitleName(exec string) (string, bool) {
	if IsParaExecName(exec) {
		for i := len(ParaKey); i < len(exec); i++ {
			if exec[i] == '.' {
				return exec[:i+1], true
			}
		}
	}
	return "", false
}

// IsTestNet 是否测试链
func (c *Chain33Config) IsTestNet() bool {
	return c.IsEnable("TestNet")
}

// GetParaName 获取平行链name
func (c *Chain33Config) GetParaName() string {
	if c.IsPara() {
		return c.GetTitle()
	}
	return ""
}

// FlagKV 获取kv对
func FlagKV(key []byte, value int64) *KeyValue {
	return &KeyValue{Key: key, Value: Encode(&Int64{Data: value})}
}

// MergeConfig Merge配置
func MergeConfig(conf map[string]interface{}, def map[string]interface{}) string {
	errstr := checkConfig("", conf, def)
	if errstr != "" {
		return errstr
	}
	mergeConfig(conf, def)
	return ""
}

// 检查默认配置文件
func checkConfig(key string, conf map[string]interface{}, def map[string]interface{}) string {
	errstr := ""
	for key1, value1 := range conf {
		if vdef, ok := def[key1]; ok {
			conf1, ok1 := value1.(map[string]interface{})
			def1, ok2 := vdef.(map[string]interface{})
			if ok1 && ok2 {
				errstr += checkConfig(getkey(key, key1), conf1, def1)
			} else {
				errstr += "rewrite defalut key " + getkey(key, key1) + "\n"
			}
		}
	}
	return errstr
}

func mergeConfig(conf map[string]interface{}, def map[string]interface{}) {
	for key1, value1 := range def {
		if vdef, ok := conf[key1]; ok {
			conf1, ok1 := value1.(map[string]interface{})
			def1, ok2 := vdef.(map[string]interface{})
			if ok1 && ok2 {
				mergeConfig(conf1, def1)
				conf[key1] = conf1
			}
		} else {
			conf[key1] = value1
		}
	}
}

func getkey(key, key1 string) string {
	if key == "" {
		return key1
	}
	return key + "." + key1
}

// MergeCfg ...
func MergeCfg(cfgstring, cfgdefault string) string {
	if cfgdefault != "" {
		return mergeCfgString(cfgstring, cfgdefault)
	}
	return cfgstring
}

func mergeCfgString(cfgstring, cfgdefault string) string {
	//1. defconfig
	def := make(map[string]interface{})
	_, err := tml.Decode(cfgdefault, &def)
	if err != nil {
		panic(err)
	}
	//2. userconfig
	conf := make(map[string]interface{})
	_, err = tml.Decode(cfgstring, &conf)
	if err != nil {
		panic(err)
	}
	errstr := MergeConfig(conf, def)
	if errstr != "" {
		panic(errstr)
	}
	buf := new(bytes.Buffer)
	tml.NewEncoder(buf).Encode(conf)
	return buf.String()
}

func initCfgString(cfgstring string) (*Config, error) {
	var cfg Config
	if _, err := tml.Decode(cfgstring, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// InitCfg 初始化配置
func InitCfg(path string) (*Config, *ConfigSubModule) {
	return InitCfgString(readFile(path))
}

func flatConfig(key string, conf map[string]interface{}, flat map[string]interface{}) {
	for key1, value1 := range conf {
		conf1, ok := value1.(map[string]interface{})
		if ok {
			flatConfig(getkey(key, key1), conf1, flat)
		} else {
			flat[getkey(key, key1)] = value1
		}
	}
}

// FlatConfig Flat配置
func FlatConfig(conf map[string]interface{}) map[string]interface{} {
	flat := make(map[string]interface{})
	flatConfig("", conf, flat)
	return flat
}

func (c *Chain33Config) setMver(cfgstring string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mver = newMversion(cfgstring)
}

// InitCfgString 初始化配置
func InitCfgString(cfgstring string) (*Config, *ConfigSubModule) {
	//cfgstring = c.mergeCfg(cfgstring) // TODO 是否可以去除
	//setFlatConfig(cfgstring)         // 将set的全部去除
	cfg, err := initCfgString(cfgstring)
	if err != nil {
		panic(err)
	}
	//setMver(cfg.Title, cfgstring)    // 将set的全部去除
	sub, err := initSubModuleString(cfgstring)
	if err != nil {
		panic(err)
	}
	return cfg, sub
}

// ReadFile ...
func ReadFile(path string) string {
	return readFile(path)
}

func readFile(path string) string {
	data, err := ioutil.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func initSubModuleString(cfgstring string) (*ConfigSubModule, error) {
	var cfg subModule
	if _, err := tml.Decode(cfgstring, &cfg); err != nil {
		return nil, err
	}
	return parseSubModule(&cfg)
}

func parseSubModule(cfg *subModule) (*ConfigSubModule, error) {
	var subcfg ConfigSubModule
	subcfg.Store = parseItem(cfg.Store)
	subcfg.Exec = parseItem(cfg.Exec)
	subcfg.Consensus = parseItem(cfg.Consensus)
	subcfg.Wallet = parseItem(cfg.Wallet)
	subcfg.Mempool = parseItem(cfg.Mempool)
	subcfg.Metrics = parseItem(cfg.Metrics)
	subcfg.P2P = parseItem(cfg.P2P)
	subcfg.Crypto = parseItem(cfg.Crypto)
	subcfg.RPC = parseItem(cfg.RPC)
	return &subcfg, nil
}

// ModifySubConfig json data modify
func ModifySubConfig(sub []byte, key string, value interface{}) ([]byte, error) {
	var data map[string]interface{}
	err := json.Unmarshal(sub, &data)
	if err != nil {
		return nil, err
	}
	data[key] = value
	return json.Marshal(data)
}

func parseItem(data map[string]interface{}) map[string][]byte {
	subconfig := make(map[string][]byte)
	if len(data) == 0 {
		return subconfig
	}
	for key := range data {
		if key == "sub" {
			subcfg := data[key].(map[string]interface{})
			for k := range subcfg {
				subconfig[k], _ = json.Marshal(subcfg[k])
			}
		}
	}
	return subconfig
}

// ConfQuery 结构体
type ConfQuery struct {
	cfg    *Chain33Config
	prefix string
}

// Conf 配置
func Conf(cfg *Chain33Config, prefix string) *ConfQuery {
	if prefix == "" || (!strings.HasPrefix(prefix, "config.") && !strings.HasPrefix(prefix, "mver.")) {
		panic("ConfQuery must init buy prefix config. or mver.")
	}
	return &ConfQuery{cfg: cfg, prefix: prefix}
}

// ConfSub 子模块配置
func ConfSub(cfg *Chain33Config, name string) *ConfQuery {
	return Conf(cfg, "config.exec.sub."+name)
}

// G 获取指定key的配置信息
func (query *ConfQuery) G(key string) (interface{}, error) {
	return query.cfg.G(getkey(query.prefix, key))
}

func parseStrList(data interface{}) []string {
	var list []string
	if item, ok := data.([]interface{}); ok {
		for i := 0; i < len(item); i++ {
			one, ok := item[i].(string)
			if ok {
				list = append(list, one)
			}
		}
	}
	return list
}

// GStrList 解析字符串列表
func (query *ConfQuery) GStrList(key string) []string {
	data, err := query.G(key)
	if err == nil {
		return parseStrList(data)
	}
	return []string{}
}

// GInt 解析int类型
func (query *ConfQuery) GInt(key string) int64 {
	return query.cfg.GInt(getkey(query.prefix, key))
}

// GStr 解析string类型
func (query *ConfQuery) GStr(key string) string {
	return query.cfg.GStr(getkey(query.prefix, key))
}

// IsEnable 解析bool类型
func (query *ConfQuery) IsEnable(key string) bool {
	return query.cfg.IsEnable(getkey(query.prefix, key))
}

// MG 解析mversion
func (query *ConfQuery) MG(key string, height int64) (interface{}, error) {
	return query.cfg.MG(getkey(query.prefix, key), height)
}

// MGInt 解析mversion int类型配置
func (query *ConfQuery) MGInt(key string, height int64) int64 {
	return query.cfg.MGInt(getkey(query.prefix, key), height)
}

// MGStr 解析mversion string类型配置
func (query *ConfQuery) MGStr(key string, height int64) string {
	return query.cfg.MGStr(getkey(query.prefix, key), height)
}

// MGStrList 解析mversion string list类型配置
func (query *ConfQuery) MGStrList(key string, height int64) []string {
	data, err := query.MG(key, height)
	if err == nil {
		return parseStrList(data)
	}
	return []string{}
}

// MIsEnable 解析mversion bool类型配置
func (query *ConfQuery) MIsEnable(key string, height int64) bool {
	return query.cfg.MIsEnable(getkey(query.prefix, key), height)
}

// SetCliSysParam ...
func SetCliSysParam(title string, cfg *Chain33Config) {
	if cfg == nil {
		panic("set cli system Chain33Config param is nil")
	}
	cliSysParam[title] = cfg
}

// GetCliSysParam ...
func GetCliSysParam(title string) *Chain33Config {
	if v, ok := cliSysParam[title]; ok {
		return v
	}
	panic(fmt.Sprintln("can not find CliSysParam title", title))
}

// AssertConfig ...
func AssertConfig(check interface{}) {
	if check == nil {
		panic("check object is nil (Chain33Config)")
	}
}

// GetChainID 获取链ID,提供给其他模块使用
func (c *Chain33Config) GetChainID() int32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.chainID
}
