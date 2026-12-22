// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types

import (
	"strings"

	"github.com/33cn/chain33/common/address"
)

/*
MaxHeight 出于forks 过程安全的考虑，比如代码更新，出现了新的fork，旧的链只要不明确指定 fork的高度，那么默认fork高度为 MaxHeight
也就是新的代码默认不会被启用，直到使用的人明确指定了fork的高度
*/
const MaxHeight = 10000000000000000

// ForkTxChainIDStrict 交易 chainID 严格校验分叉名, 配置在 [fork.system] 节。
// 启用后, 交易组内的每笔交易以及 minTxFeeRate=0 时的单笔交易都会校验 chainID,
// 关闭时保持历史行为(这两条路径跳过校验)以保证旧区块可以原样重放。
const ForkTxChainIDStrict = "ForkTxChainIDStrict"

// ForkGenesisOnlyAtHeightZero 创世动作执行高度限制的分叉名, 配置在 [fork.system] 节。
// 启用后, 框架在系统 dapp 派发 Exec_Genesis 之前统一拒绝 height != 0 的创世动作,
// 返回 ErrReRunGenesis。coins/coinsx/token 的执行器各自已有该校验, ticket 曾经缺失；
// 该分叉把这条件提升为框架不变量, 保护漏写校验的执行器。
// 关闭该分叉(配置为 -1)时框架不做拦截, 以保持旧区块可以原样重放。
// 注意: 配置为 0 表示对全部历史高度生效, 启用前必须确认链上不存在高度 != 0 成功执行的
// 创世交易(否则重放会得到不同状态根); 另外若链的配置里根本没有 [fork] 段(例如
// cmd/chain33/bityuan.toml), initForkConfig 会被跳过, 该分叉静默按注册默认值生效,
// 不会有缺键/未知键的启动校验提示。
const ForkGenesisOnlyAtHeightZero = "ForkGenesisOnlyAtHeightZero"

// ForkEthSignEnvelope eth 签名交易的信封校验分叉名, 配置在 [fork.system] 节。
// 启用后, 交易检查会按当前高度重建 eth 交易对应的 chain33 信封(execer、To、fee、
// payload、交易组形态、有效期窗口等)并要求完全一致, 防止签名未覆盖的信封字段被改写。
// 关闭(缺省 MaxHeight 或配置为 -1)时不做该校验, 历史区块按旧行为重放。
const ForkEthSignEnvelope = "ForkEthSignEnvelope"

// ForkEthSignEnvelopeV2 收尾 ForkEthSignEnvelope 留下的两个口子, 配置在 [fork.system] 节。
// 启用后: 信封的有效期窗口以区块时间(而非校验节点本地时钟)为基准, 共识判定只依赖块内容;
// 同时 eth 签名交易的 nonce 在扣手续费之前校验, 改写 Expire 造出的变体不再被扣费。
// 关闭(缺省 MaxHeight 或配置为 -1)时保持旧行为, 历史区块按旧规则重放。
const ForkEthSignEnvelopeV2 = "ForkEthSignEnvelopeV2"

// ForkEthSignEnvelopeV3 补齐 ForkEthSignEnvelopeV2 对执行失败交易的遗漏, 配置在 [fork.system] 节。
// V2 的扣费前 nonce 校验只挡住了执行成功的交易: 执行失败的交易在 ExecLocal 运行前就返回,
// 区块执行期间存储的 EVM nonce 不会前进, 同一笔 eth 交易改写 Expire 造出的后续变体仍能
// 通过校验、被留在区块里并再次扣费。启用后, 被保留但执行失败的 eth 签名信封交易会推进
// 存储的 EVM nonce, 后续变体在扣费前被拒绝。需同时开启 ForkEthSignEnvelope 与 V2。
// 关闭(缺省 MaxHeight 或配置为 -1)时保持旧行为, 历史区块按旧规则重放。
// 注意: 必须配置为未来高度。对已包含"同一区块内重复出现同一嵌入 eth 交易变体"的历史
// 高度生效时, 重放会在扣费前的 gate 处得到与该块执行时不同的结论, 验证节点会拒绝该块。
const ForkEthSignEnvelopeV3 = "ForkEthSignEnvelopeV3"

// ForkQuantumV1 is the CIP-002 P1 activation height for the post-quantum
// migration primitives: the pq system executor (Enroll/Rotate/Migrate) is
// registered from this height, and the config loader sets the leanSPHINCS
// crypto driver and pq-v2 address driver enable heights to this same height.
// The stage-A local enable switches remain available when the fork is off.
// The default is off (MaxHeight): existing chains keep their old behaviour
// until they explicitly configure a height in [fork.system].
const ForkQuantumV1 = "ForkQuantumV1"

// ForkQuantumEnrollClose closes the enrollment window from this height. CIP-002
// requires the window to close before the expected Q-day, not at P3; governance
// configures this height accordingly. Enroll is rejected at or after this height
// (and at or after ForkQuantumSunset even when the close height is unset). When
// configured, it must be greater than ForkQuantumV1 and not greater than
// ForkQuantumSunset.
// The default is off (MaxHeight).
const ForkQuantumEnrollClose = "ForkQuantumEnrollClose"

// ForkQuantumSunset is the CIP-002 P3 activation height. From this height the
// transaction check accepts only signatures from crypto drivers that declare
// themselves quantum-safe (crypto.QuantumSafeSigner), such as leanSPHINCS; legacy
// elliptic curve signatures are rejected for every transaction, including
// consensus transactions whose plugins must migrate separately
// (CIP-002 4.11.2/4.11.3). Enroll is closed from this height; Migrate and Rotate
// stay available through the pq executor.
// When configured, it must be greater than ForkQuantumV1.
// The default is off (MaxHeight) until governance configures a height.
const ForkQuantumSunset = "ForkQuantumSunset"

// Forks fork分叉结构体
type Forks struct {
	forks map[string]int64
}

func checkKey(key string) {
	if strings.Contains(key, ".") {
		panic("name must not have dot")
	}
}

// SetFork 设置fork信息
func (f *Forks) SetFork(key string, height int64) {
	checkKey(key)
	f.setFork(key, height)
}

// ReplaceFork 替换fork信息
func (f *Forks) ReplaceFork(key string, height int64) {
	checkKey(key)
	f.replaceFork(key, height)
}

// SetDappFork 设置dapp的fork信息
func (f *Forks) SetDappFork(dapp, key string, height int64) {
	checkKey(key)
	f.setFork(dapp+"."+key, height)
}

// ReplaceDappFork 替换dapp的fork信息
func (f *Forks) ReplaceDappFork(dapp, key string, height int64) {
	checkKey(key)
	f.replaceFork(dapp+"."+key, height)
}

func (f *Forks) replaceFork(key string, height int64) {
	if f.forks == nil {
		f.forks = make(map[string]int64)
	}
	if _, ok := f.forks[key]; !ok {
		panic("replace a not exist key " + " " + key)
	}
	f.forks[key] = height
}

func (f *Forks) setFork(key string, height int64) {
	if f.forks == nil {
		f.forks = make(map[string]int64)
	}
	f.forks[key] = height
}

// GetFork 如果不存在，那么fork高度为0
func (f *Forks) GetFork(key string) int64 {
	height, ok := f.forks[key]
	if !ok {
		tlog.Error("get fork key not exisit -> " + key)
		return MaxHeight
	}
	return height
}

// HasFork fork信息是否存在
func (f *Forks) HasFork(key string) bool {
	_, ok := f.forks[key]
	return ok
}

// GetDappFork 获取dapp fork信息
func (f *Forks) GetDappFork(app string, key string) int64 {
	return f.GetFork(app + "." + key)
}

// SetAllFork 设置所有fork的高度
func (f *Forks) SetAllFork(height int64) {
	for k := range f.forks {
		f.forks[k] = height
	}
}

// GetAll 获取所有fork信息
func (f *Forks) GetAll() map[string]int64 {
	return f.forks
}

// IsFork 是否fork高度
func (f *Forks) IsFork(height int64, fork string) bool {
	ifork := f.GetFork(fork)
	if height == -1 || height >= ifork {
		return true
	}
	return false
}

// IsDappFork 是否dapp fork高度
func (f *Forks) IsDappFork(height int64, dapp, fork string) bool {
	return f.IsFork(height, dapp+"."+fork)
}

// RegisterSystemFork 注册系统分叉, 部分分叉高度设为测试网分叉值
func (f *Forks) RegisterSystemFork() {
	f.SetFork("ForkChainParamV1", 110000)
	f.SetFork("ForkChainParamV2", 1692674)
	f.SetFork("ForkCheckTxDup", 75260)
	f.SetFork("ForkBlockHash", 209186)
	f.SetFork("ForkMinerTime", 350000)
	f.SetFork("ForkTransferExec", 408400)
	f.SetFork("ForkExecKey", 408400)
	f.SetFork("ForkWithdraw", 480000)
	f.SetFork("ForkTxGroup", 408400)
	f.SetFork("ForkResetTx0", 453400)
	f.SetFork("ForkExecRollback", 706531)
	f.SetFork("ForkTxHeight", 806578)
	f.SetFork("ForkCheckBlockTime", 1200000)
	f.SetFork("ForkMultiSignAddress", 1298600)
	f.SetFork("ForkStateDBSet", 1572391)
	f.SetFork("ForkBlockCheck", 1560000)
	f.SetFork("ForkLocalDBAccess", 1572391)
	f.SetFork("ForkTxGroupPara", 1687250)
	f.SetFork("ForkBase58AddressCheck", 1800000)
	//这个fork只影响平行链，注册类似user.p.x.exec的driver，新开的平行链设为0即可，老的平行链要设置新的高度
	f.SetFork("ForkEnableParaRegExec", 0)
	f.SetFork("ForkCacheDriver", 2580000)
	f.SetFork("ForkTicketFundAddrV1", 3350000)
	f.SetFork("ForkRootHash", 4500000)
	f.SetFork(address.ForkFormatAddressKey, 0)
	f.SetFork(address.ForkEthAddressFormat, 0)
	f.setFork("ForkCheckEthTxSort", 0)
	f.setFork("ForkProxyExec", 0)
	f.setFork("ForkMaxTxFeeV1", 0)
	f.setFork("ForkParaFee", -1)
	// 账户黑名单分叉。名单按高度演进时在此追加新分叉，
	// 并同步补全 [fork.system] 与 [mver.blacklist.<分叉名>]，详见 ForkAccountBlacklist 注释。
	// 代码默认必须是 MaxHeight（关闭）；toml 用 -1 表示关闭，加载后会转成 MaxHeight。
	f.SetFork(ForkAccountBlacklist, MaxHeight)
	f.SetFork(ForkAccountBlacklistV2, MaxHeight)
	f.SetFork(ForkTxChainIDStrict, MaxHeight)
	// eth 签名交易的信封校验, 代码默认关闭; 历史链显式配置一个未来高度后才启用。
	f.SetFork(ForkEthSignEnvelope, MaxHeight)
	// eth 信封的收尾修复, 同上默认关闭。
	f.SetFork(ForkEthSignEnvelopeV2, MaxHeight)
	// eth 信封执行失败交易的 nonce 收尾修复, 同上默认关闭。
	f.SetFork(ForkEthSignEnvelopeV3, MaxHeight)
	// CIP-002 阶段 B 的 pq 执行器与旧签名日落, 代码默认关闭;
	// 主网/测试网需在 [fork.system] 中显式配置治理确认的高度。
	f.SetFork(ForkQuantumV1, MaxHeight)
	f.SetFork(ForkQuantumEnrollClose, MaxHeight)
	f.SetFork(ForkQuantumSunset, MaxHeight)
	// 创世动作只允许在高度 0 执行。历史链上只有执行器自身漏写 height 校验时才可能
	// 在高度 != 0 成功执行创世动作(属于缺陷), 因此该分叉默认按 0 生效;
	// 若某条链确认历史区块中存在此类交易, 需在 [fork.system] 中显式配置为 -1 或未来高度。
	f.SetFork(ForkGenesisOnlyAtHeightZero, 0)

}

func (f *Forks) setLocalFork() {
	f.SetAllFork(0)
	f.ReplaceFork("ForkBlockHash", 1)
	f.ReplaceFork("ForkRootHash", 1)
	// CIP-002 P3 rejects legacy signatures; local/para chains without an
	// explicit [fork] section must not enable it implicitly. A chain with an
	// explicit fork section is initialized from that section instead of here.
	f.ReplaceFork(ForkQuantumV1, MaxHeight)
	f.ReplaceFork(ForkQuantumEnrollClose, MaxHeight)
	f.ReplaceFork(ForkQuantumSunset, MaxHeight)
}

// paraName not used currently
func (f *Forks) setForkForParaZero() {
	f.SetAllFork(0)
	f.ReplaceFork("ForkBlockHash", 1)
	f.ReplaceFork("ForkRootHash", 1)
	f.ReplaceFork(ForkQuantumV1, MaxHeight)
	f.ReplaceFork(ForkQuantumEnrollClose, MaxHeight)
	f.ReplaceFork(ForkQuantumSunset, MaxHeight)
}

// IsFork 是否系统 fork高度
func (c *Chain33Config) IsFork(height int64, fork string) bool {
	return c.forks.IsFork(height, fork)
}

// IsDappFork 是否dapp fork高度
func (c *Chain33Config) IsDappFork(height int64, dapp, fork string) bool {
	return c.forks.IsDappFork(height, dapp, fork)
}

// GetDappFork 获取dapp fork高度
func (c *Chain33Config) GetDappFork(dapp, fork string) int64 {
	return c.forks.GetDappFork(dapp, fork)
}

// SetDappFork 设置dapp fork高度
func (c *Chain33Config) SetDappFork(dapp, fork string, height int64) {
	if c.needSetForkZero() {
		height = 0
		if fork == "ForkBlockHash" {
			height = 1
		}
	}
	c.forks.SetDappFork(dapp, fork, height)
}

// RegisterDappFork 注册dapp fork高度
func (c *Chain33Config) RegisterDappFork(dapp, fork string, height int64) {
	if c.needSetForkZero() {
		height = 0
		if fork == "ForkBlockHash" {
			height = 1
		}
	}
	c.forks.SetDappFork(dapp, fork, height)
}

// GetFork 获取系统fork高度
func (c *Chain33Config) GetFork(fork string) int64 {
	return c.forks.GetFork(fork)
}

// SetFork 设置系统fork高度，主要用于测试
func (c *Chain33Config) SetFork(fork string, height int64) {
	c.forks.SetFork(fork, height)
}

// HasFork 是否有系统fork
func (c *Chain33Config) HasFork(fork string) bool {
	return c.forks.HasFork(fork)
}

// IsEnableFork 是否使能了fork
func (c *Chain33Config) IsEnableFork(height int64, fork string, enable bool) bool {
	if !enable {
		return false
	}
	return c.IsFork(height, fork)
}

// fork 设置规则：
// 所有的fork都需要有明确的配置，不开启fork 配置为 -1; forks即为从toml中读入文件
func (c *Chain33Config) initForkConfig(forks *ForkList) {
	chain33fork := c.forks.GetAll()
	if chain33fork == nil {
		panic("chain33 fork not init")
	}
	//开始判断chain33fork中的system部分是否已经设置
	s := ""
	for k := range chain33fork {
		if !strings.Contains(k, ".") {
			if _, ok := forks.System[k]; !ok {
				s += "system fork " + k + " not config\n"
			}
		}
	}
	for k := range chain33fork {
		forkname := strings.Split(k, ".")
		if len(forkname) == 1 {
			continue
		}
		if len(forkname) > 2 {
			panic("fork name has too many dot")
		}
		exec := forkname[0]
		name := forkname[1]
		if forks.Sub != nil {
			//如果这个执行器，用户没有enable
			if _, ok := forks.Sub[exec]; !ok {
				s += "exec " + exec + " not enable in config file\n"
				continue
			}
			if _, ok := forks.Sub[exec][name]; ok {
				continue
			}
		}
		s += "exec " + exec + " name " + name + " not config in config file\n"
	}
	//配置检查没有问题后，开始设置配置
	for k, v := range forks.System {
		if v == -1 {
			v = MaxHeight
		}
		if !c.HasFork(k) {
			s += "system fork not exist : " + k + "\n"
		}
		// 由于toml文件中保存的是新的fork所以需要替换已有的初始化的fork
		c.forks.SetFork(k, v)
	}
	//重置allow exec 的权限，让他只限制在配置文件设置的
	AllowUserExec = [][]byte{ExecerNone}
	for dapp, forklist := range forks.Sub {
		AllowUserExec = append(AllowUserExec, []byte(dapp))
		for k, v := range forklist {
			if v == -1 {
				v = MaxHeight
			}
			if !c.HasFork(dapp + "." + k) {
				s += "exec fork not exist in code : exec = " + dapp + " key = " + k + "\n"
			}
			// 由于toml文件中保存的是新的fork所以需要替换已有的初始化的fork
			c.forks.SetDappFork(dapp, k, v)
		}
	}
	if !c.disableCheckFork {
		if len(s) > 0 {
			panic(s)
		}
	}
}
