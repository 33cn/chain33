# CIP-002：Chain33 抗量子迁移方案

| 字段 | 内容 |
|---|---|
| CIP 编号 | 002 |
| 标题 | Chain33 抗量子迁移：leanSPHINCS（以太坊版）签名与分阶段日落 |
| 状态 | Draft（草案，供社区讨论） |
| 类型 | 共识 / 密码学 / 生态迁移 |
| 作者 | Chain33 核心开发组（草案整理，待补充联系人） |
| 创建日期 | 2026-12-05 |
| 适用对象 | Chain33 框架及其账户模型平行链（兼容 EVM） |
| 参考实现 | [EthLib leanSPHINCS 规范（PR #152）](https://github.com/ethereum/EthLib/pull/152)、[leanVM](https://github.com/leanEthereum/leanVM)、[SPHINCS-](https://github.com/nconsigny/SPHINCS-)；Dilithium 测试网原型见 [chain33 quantum 分支](https://github.com/andyYuanFZM/chain33/tree/quantum) |

> **实现状态（对照 Chain33 v1.80.0，`7fd490e29`）**：阶段 A 的 leanSPHINCS 签名、pq-v2 地址与钱包，以及阶段 B 的预登记、轮换、原生币迁移和交易日落门控已进入主线。**代码合入不等于链上激活**：三个 Quantum 分叉默认关闭。阶段 C 的专用 CLI 不计入此基线；EVM 预编译注册、插件共识迁移、治理救援和快照仍是提案。实现分期见 4.3.4，链上阶段 P0–P3 见 4.5，配置见 4.6。

---

## 0. 一页结论

1. **比特币**：BIP-360 的 P2MR（`bc1z`）只解决“公钥长期暴露”，不引入后量子签名；BIP-361 再用“+3 年禁止转入旧地址、+5 年旧签名加救援约束”的日落时间表逼生态迁移。核心是**软分叉、可选、不强制换地址**，代价是短期暴露仍未解决。
2. **以太坊**：把量子迁移拆成四块（共识 BLS、DA 的 KZG、EOA 的 ECDSA、应用层 ZK）。执行层用 EIP-8141/账户抽象 + **leanSPHINCS 哈希签名**让用户“换签名不换账户”；共识层因 BLS 聚合架构必须另起 leanXMSS + leanVM 工程，目标 2029 年完成核心 L1。
3. **Chain33**：账户签名建议只采用 **leanSPHINCS-layered（以太坊版，Keccak-256）**：公钥 32 B、私钥 32 B 种子、签名 7,740 B。**单一算法**，不保留 Dilithium / FIPS 205 SLH-DSA / 混合签名。使用账户签名的共识（出块/验证）与账户签名走**同一个可插拔 crypto 驱动**（按 `Signature.Ty` 路由，区块与交易的校验规则不同）；自带验证人密钥的共识按该共识轮换。这些**不需要 leanXMSS/leanVM 那套聚合工程**，但 ticket、para/paracross、rollup 等插件共识仍有硬编码的签名/VRF/BLS 链路，要按 4.11 单独排期。测试网的 Dilithium 原型只保留为参考实现与基准对照，不再作为主网算法。
4. **升级前保护资产**：先确认目标链已公告激活并完成恢复演练，再把资产迁到受支持的 PQ 地址；来不及搬的，必须在预期 Q-day 之前完成“旧地址 → 后量子公钥”的预登记，且预登记窗口要在那之前关闭。预登记**不是花费锁**：P3 之前旧密钥仍能花掉余额，它授权已登记 PQ 密钥从 V1 起迁移原生币，日落后仍可用。只转到新的 ECDSA 地址、等主网升级、或把币留在已暴露公钥的旧地址，都不构成保护。个人、交易所、节点、基金会的动作清单见第 5 节。

---

## 1. 威胁模型：到底什么会被量子计算机打掉

### 1.1 两种攻击面

| 类型 | 定义 | 比特币对应 | Chain33 对应 |
|---|---|---|---|
| **长期暴露（long exposure）** | 公钥已经在链上公开，攻击者有充足时间运行 Shor 算法反推私钥 | P2PK、P2TR key-path、重复使用地址 | 任何**发过交易**的 ECDSA 地址；签名交易会公开公钥 |
| **短期暴露（short exposure）** | 公钥只在交易进入 mempool 到打包的几秒/几分钟内可见，攻击者要在这个窗口内完成反推并抢跑 | 所有转账在 mempool 中暴露公钥 | 同样存在；出块间隔越短，窗口越小，但不为零 |

结论：

- **哈希地址本身不是抗量子签名**。地址没花过时只暴露哈希，风险较低；一旦要花，公钥就会出现在交易里。
- **Shor 打签名（椭圆曲线），Grover 打哈希**。Grover 对 256-bit 哈希做原像约需 `2^128` 次量子操作；对 160-bit 哈希只有 `2^80`。
- **哈希签名对 Shor 天然免疫**：leanSPHINCS 的安全性只依赖 Keccak-256，量子计算机对它只有 Grover 级的平方加速——这正是以太坊账户层选 leanSPHINCS、本提案也只保留 leanSPHINCS 的原因。
- **“先记录、后伪造”** 对椭圆曲线签名成立：攻击者今天可以保存链上所有公钥，等机器成熟再反推私钥。
- **时间表高度不确定**。NIST IR 8547 计划 2035 年后在联邦政府禁用 ECC（混合模式除外），CNSA 2.0 要求 2030 年前升级。工程上应按“**可能比预期早**”准备，但不制造恐慌。

### 1.2 Chain33 需要覆盖的组件

| 组件 | 是否量子脆弱 | 说明 |
|---|---|---|
| 用户 EOA（secp256k1/ECDSA） | 是 | 主要资产入口；发过交易即暴露公钥 |
| 多签/门限地址 | 是 | 若底层仍是 ECDSA，多签只提高门槛，不抗量子 |
| 验证人/出块人密钥 | 是 | 账户型共识与账户共用可插拔驱动；自带验证人密钥的共识按该共识轮换，见 1.3 |
| EVM 合约中的 ECDSA 校验、签名恢复 | 是 | 合约钱包、跨链桥、订单签名等 |
| Token/NFT/DeFi 合约状态 | 部分 | 合约本身不“换钥匙”，需要 dApp 迁移或兑付 |
| 钱包备份、助记词、xpub | 是 | 备份泄露 + 公钥暴露会放大风险 |
| 哈希地址、Merkle 根 | 部分 | Grover 降级，不是“完全安全” |

### 1.3 为什么 Chain33 不需要以太坊式的“共识层独立工程”

以太坊的难点在共识层的**架构**：几十万验证人的 BLS 聚合签名是信标链共识的骨架，签名体积从 96 B 涨到约 3 KB 会让每个 slot 的数据量爆炸，所以必须另建 leanXMSS（哈希签名）+ leanVM（zkVM 聚合）整套工程，并用 EIP-8450 预登记、到 fork 再切换。

Chain33 的结构不同：

1. **出块签名由可插拔 crypto 驱动验证**：使用账户签名的共识（如 solo）通过 [`types.CheckSign`](../../types/block.go) 按 `Signature.Ty` 路由，与用户交易共用驱动选择和验签入口；交易路径另做地址驱动的启用高度/地址↔crypto 双向绑定，并绑定 CIP-002 交易域（`Ty`/`chainID`，见 4.3.1）；区块签名目前不使用该交易域，也不检查地址格式绑定。ticket 的区块签名也走 `CheckSign`，但矿工交易与 VRF 另有硬编码（4.11.2）；
2. **驱动可配置不等于共识自动切换**：`[wallet] signType` 是钱包默认值，不能设为地址绑定型的 `leansphincs`；PQ 账户按地址类型选择驱动。节点的 crypto/address 启用高度与执行器分叉另见 4.6；
3. **框架层不依赖 BLS 聚合，但插件生态里有**：上游 chain33 本体没有“把几十万验证人签名压成一个聚合签名”的共识骨架；验证人规模、出块间隔、区块签名体积由具体链的共识参数决定。但 `33cn/plugin` 里的 para/paracross（`plugin/consensus/para/parablssign.go` 用 `crypto.Load("bls", -1)`，由 `blsSign` 开关启用）、rollup（`plugin/consensus/rollup/validator.go` 的验证人 BLS 签名）、qbft/tendermint（注册了可选 `bls`，`AuthBLS = 259`；代码默认 `signName=ed25519`、`useAggregateSignature=false`）都存在 BLS 依赖。这些链路不能靠“换 crypto 驱动”迁移，必须单列（见 4.11）。

因此，Chain33 的迁移工作量是**按共识类型分支**的，而不是以太坊那种“整个共识层重建”：

- 账户签名 + 依赖账户签名的共识：可复用驱动，仍要分别验证矿工交易、区块签名域与验证人授权；
- 自带验证人密钥、但签名路径可插拔的共识：按该共识的密钥体系做轮换；
- 把签名/VRF/BLS 硬编码进共识的（ticket 的 VRF、para/paracross/rollup 的 BLS）：需要改共识代码，不是配置动作（4.11）。

结论：Chain33 不需要 leanXMSS/leanVM 那套聚合工程，但**不能笼统说“Chain33 不依赖 BLS”**，也不能说“共识层只需轮换密钥”——具体链要先列出自己的共识类型、验证人密钥清单和硬编码签名点，再判断是配置动作还是代码改动。验证人可用第 4 节的登记机制迁移普通账户原生币，不会自动迁移验证人资格。

---

## 2. 比特币的方案：P2MR + 旧签名日落

### 2.1 设计约束

比特币是 UTXO 模型，没有账户抽象，共识极难改。任何方案必须满足：

- 尽量是**软分叉**，旧节点不失效；
- 不强制所有人同时换地址；
- 不把“冻结别人的币”写死进共识；
- 能在没有中心协调的情况下，给钱包、交易所、托管方一个明确时间表。

### 2.2 BIP-360：P2MR（Pay-to-Merkle-Root）

[BIP-360](https://github.com/bitcoin/bips/blob/master/bip-0360.mediawiki) 提出新的输出类型 P2MR，地址前缀 `bc1z`：

- 输出只承诺一个 **脚本树的 Merkle 根**，**去掉 key-path spend**；
- 花费时走 script path，和 P2TR 的 tapscript 类似；
- 因为输出里没有公钥，**长期暴露攻击**（公钥在链上放几年）被消除；
- 但它**没有引入后量子签名**：脚本里仍然是 ECDSA/Schnorr（或未来某条新 opcode）。花费时公钥仍会出现在 witness 中，所以**短期暴露**依旧存在。

一句话：P2MR 是“先把公钥藏起来”的地基，不是“量子安全签名”的完成品。BIP-360 自己也明确说，短暴露需要未来的后量子签名提案。

### 2.3 BIP-361：旧签名日落

[BIP-361](https://github.com/bitcoin/bips/blob/master/bip-0361.mediawiki)（2026 年草案，Informational，依赖一个尚待定义的 PQ 签名 BIP）把迁移拆成两个阶段：

| 阶段 | 时间（相对激活） | 规则 | 实际效果 |
|---|---|---|---|
| **A** | +160,000 区块（约 3 年） | 只允许从旧脚本**转到** PQ 脚本，禁止再往旧地址打钱 | 新资金被迫进入 PQ 地址；旧地址还能花，但不能再收 |
| **B** | A 之后 +2 年（约 5 年） | 对 ECDSA/Schnorr 的花费加“量子安全救援”约束 | 没有救援证明的旧签名花费被拒绝；媒体常简化成“冻结” |

关键细节：

- BIP-361 不是简单“到点全冻”。它设想用**知识不对称**做救援：例如 BIP-32 硬化派生路径的父 xprv、或 ZK-STARK 证明，让真正的持币人能证明自己不是量子攻击者。对 P2PK 这类没有知识不对称的早期输出，作者承认很难救援，只能寄望 Hourglass 之类的独立方案。
- 它引用 2026-03 的数据：**超过 34% 的比特币已经暴露公钥**；媒体估算约 650–690 万枚，包括中本聪早期地址。
- 争议点：这是事实上的“不用就冻结”，涉及财产权、矿工激励、链分裂风险；提案本身仍是 Draft，且没有正式激活时间表。

### 2.4 评价与对 Chain33 的启示

**做对的**：

1. **分层**：先改输出/地址格式（BIP-360），再改签名和日落（BIP-361），不一次动所有东西。
2. **可选 + 预告**：不强制某天全体换地址，而是用“不能再转进旧地址”这种温和约束推动采用。
3. **把协调问题变成时间表问题**：交易所、钱包、托管方都需要一个 deadline，否则永远拖。
4. **承认短暴露**：没有把 P2MR 包装成“已经抗量子”。

**没解决的**：

1. P2MR 不提供 PQ 签名，短暴露仍在；
2. BIP-361 依赖一个还不存在的 PQ 签名 BIP；
3. P2PK/早期币基本无法救援；
4. “冻结”在社区没有共识，可能拖很多年；
5. 签名变大后，区块空间、手续费、节点带宽都是新问题。

**对 Chain33 的直接启示**：

- 不要把“地址格式升级”当成“量子安全完成”；
- 日落必须配**救援路径**，否则就是没收；
- 先让新地址/新签名可用，再谈限制旧地址；
- 时间是最大的敌人，钱包和交易所的改造要提前 12–18 个月启动；
- **迁移授权与地址分开**：Chain33 登记的是旧地址对应的 PQ 公钥，迁移会把原生币转到新地址，不会原地替换旧账户的验签逻辑。

---

## 3. 以太坊的方案：账户抽象优先，共识层后行

### 3.1 四个脆弱面

2026 年 2 月 Vitalik Buterin 给出的路线图，把以太坊的量子迁移拆成四块（见 [ethereum.org 抗量子页面](https://ethereum.org/en/roadmap/security/quantum-resistance/) 与 [thirdweb 开发者迁移指南](https://blog.thirdweb.com/post-quantum-ethereum-a-developers-migration-guide/)）：

| 领域 | 现在用什么 | 为什么脆弱 | 方向 |
|---|---|---|---|
| **共识层签名** | BLS12-381 聚合签名 | 椭圆曲线配对，Shor 可破 | leanXMSS（哈希签名）+ leanVM（zkVM 聚合） |
| **数据可用性** | KZG 多项式承诺 | 椭圆曲线配对 | STARK-based commitment / 格基承诺 |
| **EOA 签名** | secp256k1 ECDSA | 发过交易就暴露公钥 | **账户抽象 + leanSPHINCS（哈希签名）** |
| **应用层 ZK** | Groth16 等（部分） | 依赖椭圆曲线 | STARK（哈希基础） |

### 3.2 执行层：leanSPHINCS——本提案的对标点

以太坊账户层选择的是 **leanSPHINCS**（SPHINCS 系的精简变体，无状态哈希签名）：

- 安全性**只依赖哈希函数**，对 Shor 免疫、对 Grover 只有平方加速；
- **无状态**（stateless）：与 XMSS 等有状态方案不同，不需要维护“用过哪些一次性密钥”的计数器，不会因为状态回退/复用而崩溃——这是账户链能直接用它替换 ECDSA 的前提；
- 公私钥极小（32 B 公钥、32 B 种子），签名 7,740 B；EIP-8141 协议验签 13,200 gas，纯 EVM verifier 约 82K gas，靠 EIP-8288 链下聚合压成本；
- 配合 **EIP-8141（Frame Transactions）** 的签名敏捷框架，账户可以自行声明验证逻辑，“换签名不换账户”。

leanSPHINCS 本身不是 NIST 标准；它是以太坊在 Keccak-256 上实现的 SLH-DSA 变体（7,740 B 签名、32 B 公钥、固定 32 B 消息）。NIST 的标准化同族是 **FIPS 205 SLH-DSA**（SHA2/SHAKE，128s 签名 7,856 B），两者同族但非同一参数集。**本提案选择 leanSPHINCS，以换取与以太坊 EIP-8141 的验证器布局一致与工具链复用；这不等同于 FIPS 205 合规，也不是交易级跨链互操作（见 4.1、4.10）。**

### 3.3 共识层：leanXMSS + leanVM（Chain33 不需要对应物）

- **leanXMSS**：哈希签名替代 BLS，为聚合而设计（有状态，靠预登记管理）；
- **leanVM**：最小 zkVM，把大量 leanXMSS 签名聚合成一个 SNARK，官方口径约 **250×** 压缩；
- 单个 PQ 签名约 **3,000 字节**，BLS 只有 96 字节；不聚合的话每个 slot 的数据量会爆炸；
- **EIP-8450（Post-Quantum Consensus Key Registry）**：验证人/构建者提前注册 leanXMSS 公钥，密钥“休眠”到后续 fork 再切换。

路线图用 `I* / J* / L* / M*` 四个 fork 串起来，核心 L1 目标 **2029 年左右**。**这一整套是为“几十万验证人 + BLS 聚合”架构定制的；Chain33 框架层不依赖 BLS 聚合（插件生态里的 para/paracross、rollup、qbft 有可选 BLS，见 4.11.3），账户型共识签名逐个验证、走可插拔驱动（见 1.3），验证人规模由具体链的共识参数决定，因此不需要引入对应工程。**

### 3.4 评价与对 Chain33 的启示

**做对的**：

1. **账户层优先**：用户和应用先动，共识层后动；
2. **签名敏捷**：不把某个算法写死，留了换算法的接口；
3. **选哈希签名做账户签名**：无状态、密钥小、与以太坊 leanSPHINCS 同路线；
4. **预登记**：EIP-8450 的“先注册、后启用”值得直接借鉴；
5. **聚合**：承认 PQ 签名大，用工程手段解决带宽。

**风险**：

1. 依赖大量 Draft EIP，时间表可能顺延；
2. gas 成本高，DeFi/隐私协议迁移更慢；
3. “2029 完成核心 L1”是规划目标，不是承诺。

**对 Chain33 的启示**：

- **采纳其账户层选型**（无状态哈希签名），但**跳过其共识层工程**（架构不同）；
- Chain33 已对 PQ 交易绑定 `Ty`（4.3.1），旧签名与区块头不自动继承该交易域；
- 预登记 + 休眠密钥 + 到点切换，是比“某天全体换地址”更平滑的路径。

---

## 4. Chain33 的升级方案：leanSPHINCS + 同一套切换机制

### 4.1 算法选型：只保留 leanSPHINCS（以太坊版）

测试网原型用的是 Dilithium2（[plugin quantum 分支](https://github.com/andyYuanFZM/plugin/tree/quantum)，crypto ID 261 / address ID 4 / `4...` 地址），全链路已跑通。**本提案不再保留 Dilithium，也不保留 FIPS 205 SLH-DSA 作为第二算法；主网只启用一个算法：leanSPHINCS-layered（以太坊 EthLib / [nconsigny/SPHINCS-](https://github.com/nconsigny/SPHINCS-) 的 `leanSphincs-layered` 参数集）。**

| 维度 | Dilithium2（测试网原型） | FIPS 205 SLH-DSA-128s | **leanSPHINCS-layered（本提案）** |
|---|---|---|---|
| 数学基础 | 格（Module-LWE/SIS） | 哈希（FORS + hypertree） | **哈希（WOTS+C / FORS + 分层 hypertree）** |
| 哈希函数 | — | SHA2 / SHAKE | **Keccak-256** |
| 标准 | circl 实现是 NIST **round-3** Dilithium，非 FIPS 204 ML-DSA | **FIPS 205 正式标准** | **EIP-8141 Draft + EthLib 规范；非 NIST** |
| 公钥 | 1,312 B | 32 B | **32 B（`PK.root(16) ‖ P(16)`，P 即 PK.seed；实现与 EthLib KAT 一致）** |
| 私钥 | 2,528 B（钱包存储/备份/二维码都要重做） | 64 B | **32 B 种子 `S_0`** |
| 签名 | 2,420 B | 7,856 B | **7,740 B** |
| 消息 | 任意 | 任意长度 + context | **固定 32 B** |
| 验签成本 | 快（实测 ~35 µs） | 实现相关 | **EVM 约 82K gas；515 次 Keccak-f[1600]** |
| 每密钥签名上限 | 无硬上限 | 2^64 | **2^30 安全/建议用量上限；超过后 127-bit 安全证明降级，签名仍可验证** |
| 与以太坊对齐 | 无 | 同族，非同一字节格式 | **EIP-8141 `key‖msg‖sig` 外层布局，公钥分量顺序见 4.3.3** |

**为什么只留一个算法**

1. **减少双栈成本**：地址、钱包、审计、测试矩阵只维护一套；不会出现“两个 PQ 地址格式、两套 KAT、两套费率”。
2. **与以太坊验证器布局对齐**：EIP-8141 的 `LEANSPHINCS_VERIFIER` 输入就是 `key(32) ‖ msg(32) ‖ signature(7,740)`，共 7,804 B；采用同一布局后，还须核对公钥分量顺序与参数集（4.3.3），但两边 `msg` 构造不同（见 4.10），交易级跨链互验做不到。
3. **密钥最小**：32 B 种子、32 B 公钥，和现有 secp256k1 私钥/压缩公钥同量级；Dilithium 的 2.5 KB 私钥是钱包基础设施的倒退。
4. **纯哈希**：只依赖 Keccak-256，Shor 免疫，Grover 只有平方加速。

**代价（必须写进风险披露）**

- **不是 FIPS 205**：leanSPHINCS 是 Ethereum 的 Keccak-256 变体，不是 NIST 标准参数集。若监管/合规要求 FIPS 205，只能另开 CIP 讨论第二算法，本提案不覆盖。
- **规范仍是 Draft**：EIP-8141/EIP-8288 未定稿；EthLib 在 2026-12-04 已移除 leanSPHINCS 实现，迁往 leanVM；leanVM 明确“not production ready”。
- **实现不成熟**：SPHINCS- 是未审计的研究原型；safu 是 pre-audit；不能直接当生产依赖。
- **2^30 是安全/建议用量上限，不是硬性失效点**：超过后 127-bit 安全证明降级，签名仍可验证；钱包侧的持久化用量计数与轮换提醒已在阶段 B 实现（见 4.3.3），不构成链上限制。
- **keygen/sign 成本**：keygen 约 231k 次 Keccak 调用（Python 约 0.9 s），签名约 1 s；移动端/硬件钱包要缓存顶层树或做优化。
- **签名 7,740 B**：区块/带宽/存储代价见 4.9。

**结论**：本提案接受上述 tradeoff，用“单一算法 + 以太坊验证器布局”换“更小的密钥、更简单的地址体系、可复用以太坊工具链”。主网上线前必须固定 EthLib 规范 commit、做跨实现 KAT、第三方审计，并准备 leanSPHINCS 被攻破时的紧急迁移预案。

**测试网 Dilithium 原型的处置**：保留为性能基准与参考实现，主网不激活 crypto ID 261；测试网可重置。

**选型前提与 go/no-go（主网前必须满足）**

本提案押注的是以太坊 lean 路线：能拿到的实际收益是**验证器输入布局与 EIP-8141 一致**（可复用验证器、工具链和 KAT），**不是交易级跨链互操作**——两边 `msg` 构造不同（4.10.1），签名不能直接跨链重放。因此主网前设三道门槛：

1. **规范冻结**：EthLib/leanVM 的 leanSPHINCS 规范固定到不可再变的 commit，KAT 可复现；
2. **双实现 + 审计**：至少两个独立实现在 KAT 上逐字节一致（如 leanVM Go bindings、SPHINCS- EVM verifier、本仓 Go 实现），且其中至少一个通过第三方审计；
3. **布局稳定**：EIP-8141/EIP-8288 的 `key‖msg‖sig` 输入布局与 `msg` 构造不再有 breaking change。

任一条在 P1 前不满足就触发 no-go，另开 CIP 换算法。**体积上最直接的替代是 FIPS 205 SLH-DSA-128s**：公钥同为 32 B、签名 7,856 B（只比 leanSPHINCS 大 116 B / 约 1.5%），代价是放弃以太坊布局、改用 SHA2/SHAKE；地址的 `algoID` 和 crypto ID 已为切换留位，但仍坚持“单一算法”，不做双算法并存。若 leanSPHINCS 在运行期出现可信伪造或实现高危漏洞，按 4.6 紧急条款停用新 PQ 交易并迁移到新算法/新地址版本。

### 4.2 设计原则

1. **不换链、不空投、不强制立刻换地址**（默认路径）；快照新链只作为极端兜底。
2. **双栈长期共存，但旧签名有明确日落**；没有日落的“共存”等于永远不迁移。
3. **算法敏捷 + 地址版本化**：新算法用新 crypto ID、新地址版本，绝不改旧地址含义。
4. **先修安全，再上主网**：地址强度、签名类型绑定两项不过关，不上主网。
5. **共识与账户按类型分支**：账户型共识与用户账户走同一条迁移路径；自带验证人密钥的共识按该共识单独轮换，不照搬以太坊的 leanXMSS+leanVM 聚合工程；已有 BLS 聚合链路按 4.11 单列。
6. **降低资产无法迁移的风险**：预登记、救援窗口、快照、治理多签，均需评审，不保证兑付。
7. **公开时间表和可验证快照**：所有截止高度、快照、迁移合约地址都要签名公告。

### 4.3 目标架构

| 层 | 升级前基线 | CIP-002 目标（实现进度见 4.3.4） | 是否硬分叉 |
|---|---|---|---|
| 账户签名算法 | secp256k1（ECDSA） | **leanSPHINCS-layered（唯一算法），crypto ID 262**；不设 263/264，不保留第二算法 | 是（新类型激活） |
| 共识/出块签名 | 视共识类型：账户签名或独立验证人密钥 | **账户型共识**随账户迁到 PQ 地址；**可插拔的验证人密钥**按该共识轮换；**BLS 链路**（para/paracross、rollup，以及可选 BLS 的 qbft/tendermint）单列迁移（4.11.3） | 视共识类型 |
| 地址 | RIPEMD160/keccak，20 B | **地址 ID 5（本提案保留），版本 9，32 字节 Keccak 哈希 + 算法 ID + 4 字节 checksum** | 是 |
| 交易签名 | `Ty = (addressID << 12) \| cryptoID`，`Ty` 不参与签名 | PQ 交易由 `SignTyBinder.ValidSignTy(ty)` 只接受 canonical `Ty=EncodeSignID(262,5)`，并通过 `TxSignMessageBuilder.TxSignMessage` 把 `Ty`/`chainID` 纳入 32 B `msg`；地址驱动声明绑定 crypto 并做双向校验（启用高度前拒绝交易）；旧交易保持兼容 | 是（仅新类型） |
| 钱包 | `-p <id>` 推导签名算法 | BIP39 → HKDF → **32 B 种子**；CLI/RPC/SDK 全套；缓存公钥/顶层树 | 否（客户端） |
| EVM | ECDSA `ecrecover` | 新增 `PQVERIFY` 预编译（输入 7,804 B，与 EIP-8141 布局一致） | 是（新预编译） |
| 手续费/mempool | 按字节 `size/1000+1` 计费；MaxTxSize 100 KB | 8,000 B 交易按 `size/1000+1` 计 **9 段**最低费；钱包必须先按签名类型预估长度（4.11.5）；PQ 折扣/单账户上限按治理定 | 是/参数 |
| 区块容量 | MaxBlockSize 20 MB；maxTxNumber 默认 10,000（目标链可能不同） | 7.7 KB/笔 → 20 MB 按字节约 2,500 笔；`maxTxNumber=10,000` 时笔数降约 4×，比特元现网 `maxTxNumber=1,500` 时笔数不变、字节放大 40×；见 4.9、4.11.1 | 参数 |
| 索引/浏览器 | 主要识别 `0x`/`1...` | 识别 PQ 地址、算法 ID、迁移状态 | 否（服务） |

#### 4.3.1 签名与地址编码

交易签名结构（不改变 protobuf 字段，只定义新 `Ty` 的语义）：

```
Ty        = EncodeSignID(262, 5)        // leanSPHINCS-layered + pq-v2 地址
Pubkey    = 32 B                         // PK.root(16) ‖ P(16)（P 即 PK.seed，见 4.3.3）
Signature = 7,740 B                      // leanSPHINCS signature
```

签名域（必须是 32 B，leanSPHINCS 只签 32 B 消息）：

```
msg = keccak256("C33-PQ-TX-v1" ‖ uint32_le(Ty) ‖ uint32_le(tx.ChainID) ‖ unsignedTxBytes)
```

- 验证器输入为 `Pubkey ‖ msg ‖ Signature`，共 **7,804 B**，与 EIP-8141 `LEANSPHINCS_VERIFIER` 的 `key‖msg‖sig` 布局一致；
- `Ty` 不在 `unsignedTxBytes` 中（签名前会清空 `Signature` 再编码），拼入域后才获得密码学绑定；`tx.ChainID` 本来已经是 `Transaction` 字段、包含在 `unsignedTxBytes` 中，域里的 `uint32(tx.ChainID)` 是显式重复绑定，不单独提供跨链保护——跨链重放仍依赖接收链校验 `tx.ChainID == cfg.GetChainID()`；
- 交易前像由 crypto 驱动构造，驱动统一做 Keccak-256 得到 32 B `msg`；未实现新能力的现有签名类型保持原 hash 方式和签名结果不变，通用交易/验签路径不按算法分支；
- 若要和以太坊交易字节级互验，`msg` 必须按 EIP-8141 的 `compute_sig_hash(tx)` 构造；Chain33 原生交易使用自己的 domain，跨链需要适配层（见 4.10）；
- 验签时必须检查 address ID 是否为该驱动允许的地址类型，拒绝“同一签名换地址 ID”。crypto 驱动通过可选能力 `SignTyBinder.ValidSignTy(ty)` 限制完整 `Ty`（leanSPHINCS 只接受 `EncodeSignID(262,5)`）；地址驱动通过 `CryptoIDSupporter.CryptoID()` 声明绑定的 crypto ID，通用交易验签（`CheckSign` 交易分支、`CheckSignAddressAtHeight`）按区块高度确认地址驱动已启用，并检查 `address.GetCryptoID(addrID) == ExtractCryptoID(ty)`（legacy 地址驱动返回 0 不受影响）；
- 地址格式和签名类型按区块高度启用：交易验签用 `address.LoadDriver(addrID, blockHeight)`，启用高度前不接受该地址格式；`leansphincs` 与 `pq` 必须同时启用且启用高度一致，节点先应用分叉配置，再校验最终高度（`CheckPQConfig`）；
- 上述交易域只用于交易签名。区块头验签仍由驱动直接对 block hash 做 hash，只做 crypto 驱动加载、`SignTyBinder` 和 `Validate`，不检查地址格式的启用高度/绑定；若账户型共识改用 PQ 密钥签区块，必须另行定义区块签名域，不能复用 `C33-PQ-TX-v1`。

地址编码（v2）：

```
version(1) = 9
algoID(1)  = 1 (leanSPHINCS-layered)     // 只有一个算法
hash(32)   = keccak256("C33-PQ-ADDR-v1" ‖ algoID ‖ pubkey)
checksum(4)= keccak256(keccak256(version ‖ algoID ‖ hash))[:4]
总长度 38 B，base58 约 52 字符
```

- 32 字节 Keccak 哈希把量子原像安全拉到约 128-bit；
- `algoID` 写进地址，为未来算法升级留位置，但当前只允许 `1`；
- 可选 bech32m（HRP 由具体链配置，例如 `c33`）作为后续 UX 改进，首版用 base58 减少改动。

#### 4.3.2 单一算法：不设混合签名，也不保留第二算法

本提案只启用 **leanSPHINCS-layered** 一个 PQ 算法：

- 不设 `ECDSA + leanSPHINCS` 混合模式；
- 不保留 FIPS 205 SLH-DSA 或 Dilithium 作为第二算法；
- 地址 `algoID` 只写 `1`，`crypto ID` 只用 `262`。

好处：地址、钱包、审计、测试矩阵只有一套，不会出现“同一笔资产有两个 PQ 地址格式”的混乱。代价：没有算法 fallback；如果 leanSPHINCS 被攻破或实现出高危漏洞，只能走紧急 CIP/治理迁移。缓解措施：

1. 固定 EthLib 规范 commit 与测试向量；
2. 至少两个独立实现做 KAT 交叉验证；
3. 第三方密码学 + 协议审计；
4. 钱包本地用量计数与轮换提醒（阶段 B 已实现）；
5. 预留紧急停用/迁移的治理条款。

如果未来监管要求 FIPS 205，另开 CIP 讨论是否引入第二算法；不在本提案范围。

#### 4.3.3 密钥派生

leanSPHINCS 的密钥材料是一个 **32 B 种子 `S_0`**；公钥 32 B = `PK.root(16) ‖ P(16)`（`P` 即 `PK.seed`）。

> 字节序注意：SPHINCS- 的 Solidity 接口与 Chain33 的参考实现（以及 EthLib KAT）按 `root ‖ P` 接收/输出（见 `system/crypto/leansphincs/leansphincs/sign.go` 的 `PublicKey`）；EIP-8141/EIP-8288 文本以 `PK.seed ‖ PK.root` 描述。Chain33 实现按 `root ‖ P` 编码；接按 EIP-8141 顺序的 verifier 时必须做字节序转换，并在 KAT 中固定。

```
BIP39 助记词 → PBKDF2-HMAC-SHA512 → root secret
  → HKDF-SHA256(ikm=root secret, salt="", info, len=32)
  → S_i
  → leanSPHINCS keygen（PK.root / PK.seed）

info = "C33-PQ-LEANSPHINCS"                        // 账户 i == 0
info = "C33-PQ-LEANSPHINCS" ‖ uint32_be(i)          // 账户 i > 0
```

- **多账户索引**：账户 0 严格使用 `info="C33-PQ-LEANSPHINCS"`；账户 i > 0 在上述 info 末尾追加 big-endian `uint32(i)`，使各账户种子相互独立且不改变账户 0 的派生结果；实现见 [`wallet/seed.go`](../../wallet/seed.go) 的 `derivePQSeed`（HKDF salt 为空）；
- **测试向量**（助记词 `abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about`）：账户 0 的 `S_0 = 1f0924d3bd85804e1d354564042de2fc39e511d50d93e723d8b8cde65a1d8fe1`，账户 1 的 `S_1 = 3ad447d25e0e3078bcdb1f76830655467365f103dab69d272d91464d658e3d95`；
- **不走 BIP32/ECC**：避免量子攻击者从 ECDSA 子钥反推种子，思路与 ERC-8499 一致；
- 32 B 种子与现有 secp256k1 私钥同量级，但必须保留地址类型和计数信息，不能只靠私钥长度识别算法；
- keygen 需要构建顶层树（约 231k 次 Keccak 调用，Python 约 0.9 s），钱包应缓存公钥/顶层树，不要每笔重算；
- **签名用量是本地提醒，不是共识限额**：阶段 B 的 [钱包签名路径](../../wallet/sign.go) 按 pq-v2 地址持久化成功签名次数，组内逐笔计数，不计丢弃的估费试签，也不以交易上链为条件。`GetPQSignUsage` 是钱包 Go 方法；达到 `floor(2^30 × 9/10)` 或历史未知时 `RotationNeeded=true`，签名时告警，不强制停签或自动轮换。
- **恢复不能假定从零开始**：仅本钱包生成并标记为全新的种子可初始化为 0。恢复种子、首次裸私钥导入或缺少可信计数时按 `unknown` 处理。V3 备份可携带计数；重复导入不降低已知计数，也不把已有未知历史改为已知。跨设备或离线签名无法靠本地计数汇总。

#### 4.3.4 代码改动点（参考）

| 文件/模块 | 改动 | 备注 |
|---|---|---|
| `system/crypto/leansphincs/leansphincs.go` | 按 EthLib 规范实现 crypto.Driver（ID 262）；实现 `TxSignMessageBuilder`（CIP-002 交易前像）、`SignTyBinder`（只接受 canonical `EncodeSignID(262,5)`）与 `SignSizeReporter`（7740/32）；`MessageHash` 统一 Keccak-256，去掉 32 B 特判；默认禁用 | 不激活 Dilithium ID 261 |
| [`common/address/driver.go`](../../common/address/driver.go) | 增加可选 `CryptoIDSupporter`（`CryptoID()`）与 `GetCryptoID`，供钱包从地址 ID 反推签名算法、供通用验签做地址→crypto 反向绑定；`LoadDriver(id, height)` 按高度检查启用 | 主线已实现 |
| [`system/address/pq/address.go`](../../system/address/pq/address.go) | 注册 pq-v2 地址驱动（Keccak 32 B 哈希、`CryptoID()==262`、默认禁用） | 与 btc/eth 驱动并列 |
| [`common/crypto/types.go`](../../common/crypto/types.go) | 新增可选 `TxSignMessageBuilder`（`TxSignContext{Ty, ChainID}` → 交易签名前像）、`SignTyBinder`（`ValidSignTy(ty)`）与现有 `SignSizeReporter`；未实现时保持旧行为 | 通用交易/验签路径不再按 PQ 分支 |
| [`types/sign.go`](../../types/sign.go) | `signTxMessage` 统一调用 `TxSignMessageBuilder`（驱动加载失败返回错误）；`CheckSignAddressAtHeight` 按高度加载 crypto/address 驱动、检查 canonical `Ty` 与地址→crypto 反向绑定；保留单参数 `CheckSignAddress(sign)` 按 `-1` 转调 | 拒绝未启用的地址格式与非法 `Ty` |
| [`types/tx.go`](../../types/tx.go) | `Sign`/`SignTx` 与交易验签统一走驱动 `TxSignMessageBuilder`，驱动 hash 后得到 32 B `msg`；`SignTx` 失败不留签名，`Sign` 失败清空签名 | 旧交易路径不变 |
| [`types/block.go`](../../types/block.go) | `checkSign` 仅在交易上下文（`txCtx != nil`）检查地址启用高度/双向绑定和交易域；区块头只做 crypto 驱动加载、`SignTyBinder` 与 `Validate` | 区块签名域后续单独定义 |
| [`types/pq.go`](../../types/pq.go) / [`types/config.go`](../../types/config.go) | `CheckPQConfig`：启动时要求 `leansphincs` 与 `pq` 同时启用且启用高度一致，否则配置初始化报错 | 配置防护 |
| [`wallet/wallet_proc.go`](../../wallet/wallet_proc.go) / [`wallet/seed.go`](../../wallet/seed.go) | `-t/-p` 通过 `CryptoID()` 选择算法；HKDF 派生 32 B 种子（账户索引按 4.3.3）；`getPrivKeyByAddr` 解码地址后比较（兼容 EIP-55）；备份带格式版本头 `C33-WALLET-BACKUP-V3`，每条记录写入地址 ID 与 PQ 签名计数（`unknown` 表示历史计数不可信；旧两字段默认 AddressID=0，三字段保留地址 ID，二者均无计数；旧钱包遇到新格式解密失败，不再静默跳过；未知更高版本导入返回明确错误）；dump 失败不落盘；拒绝把地址绑定式驱动设为 `wallet.signType` | 兼容现有 CLI |
| [pq 执行器](../../system/dapp/pq/executor/pq.go) / [查询](../../system/dapp/pq/executor/query.go) | `Enroll` / `Migrate` / `Rotate` / `GetEnrollment` | V1 起可用，见 4.5.2 |
| [交易检查](../../types/tx.go) / [黑名单](../../types/account_blacklist_pq.go) | V1 前拒绝 pq，Sunset 起检查驱动能力；检查迁移和轮换负载地址 | 不代表块头签名同步日落 |
| [leanSPHINCS 驱动](../../system/crypto/leansphincs/leansphincs.go) | `VerifyPrecompile(input []byte) bool` 直接验 7,804 B 输入中的 32 B 消息，不再次哈希 | 不是 EVM 预编译注册或 gas 规则 |

**实现分期（与目标链激活时间分开）**

- **阶段 A（#1433，已合入）**：签名驱动、地址、交易域和双向绑定、钱包派生及签名前估费。只启用这两个驱动不会开放登记。
- **阶段 B（#1442，已合入，含后续修订）**：三个分叉、pq 执行器和原生币写权限、黑名单、钱包计数与备份、PQVERIFY 输入验签函数。未实现 Token/合约状态迁移、治理找回、EVM 插件接入或验证人自动换钥。
- **阶段 C（不在本基线）**：专用迁移命令属于客户端工作，不能据此推断节点版本、链上高度或新增共识规则。
- **独立修复**：`Ty` 重贴是既有设计问题，与量子无关；#1430 已合入（mempool 用 `CheckSignAddress`/`CheckSignAddressAtHeight` 拒绝无法派生或未启用的地址 ID、`CheckSign` recover panic），但不覆盖合法 address ID 之间的重贴；PQ 的 address 类型绑定与 `Ty` 签名域绑定随 #1433 落地；旧类型的重贴面仍需单独评估，不阻塞阶段 A。

### 4.4 已落地的 PQ 防护与待评审边界

#### 问题 A：地址哈希强度（旧地址 20 B 哈希只有约 80-bit 量子安全）

现状 BTC 系地址取 `RIPEMD160(SHA256(pubkey))`（20 B），eth 系取 `keccak256(pubkey)[12:]`（20 B）。Grover 下原像约 `2^80`，低于 128-bit 目标。PQ 地址必须用 32 字节哈希（见 4.3.1），并且：

- 哈希输入加域分离字符串和 `algoID`；
- 地址解析必须校验长度、版本、算法 ID、checksum；
- 旧 20 B 地址格式不改语义，仅由日落时间表自然退出。

> 测试网 Dilithium 原型取 `SHA256(pubkey)[:20]`，同样只有 80-bit，一并废弃；32 B 公钥 + 32 B Keccak 哈希的 leanSPHINCS 地址天然达到 128-bit。

#### 问题 B：`Ty` 不参与签名，地址类型可被重贴

旧驱动签名时，交易编码前会移除整个 `Signature`，其中也包括 `Ty`。发送方地址又取决于 `Ty` 的地址 ID 和公钥，因而只校验旧签名不足以证明发送方使用了预期的地址格式。这里讨论的是旧路径，不是当前 PQ 交易可接受的行为。

**现状（2026-12）**：#1430 已合入两层加固，分工要写清：mempool 入口在派生 `From()` 之前调用 `CheckSignAddressAtHeight`，拒绝**无法派生地址**或未启用的地址 ID；`CheckSign` 增加了 `recover`，某个驱动 panic 只让该签名判为无效，不再拖垮节点。两者都**不校验**“同一 crypto ID 下多个合法 address ID 之间”的重贴（btc normal ↔ btcMultiSign），这一面仍留给独立评审。PQ 新类型由 #1433 提供：leanSPHINCS 驱动实现 `SignTyBinder.ValidSignTy(ty)`，只接受 canonical `Ty=EncodeSignID(262,5)`；地址驱动 `pq` 通过 `CryptoID()` 声明绑定 262，通用交易验签（`CheckSign` 交易分支与 `CheckSignAddressAtHeight`）按区块高度确认地址驱动已启用，并检查 `address.GetCryptoID(addrID) == ExtractCryptoID(ty)`；交易签名通过驱动的 `TxSignMessageBuilder.TxSignMessage` 把 `Ty` 和 `chainID` 绑定进 CIP-002 域。通用验签路径不包含 PQ 专用条件分支；区块头验签只做 crypto 驱动加载、`SignTyBinder` 与 `Validate`，不检查地址格式启用高度/绑定，避免改变未升级节点的区块接受集合。

后续评审：保留 PQ 域和双向绑定回归测试；若要限制旧类型的合法地址组合或改变旧签名域，应单独评估历史重放兼容性和分叉高度。

#### 其他需要一起修的

- **多签/门限**：现有 multisig 若基于 ECDSA，需要 leanSPHINCS 多签；本提案不设 ECDSA+PQ 混合多签；
- **EVM 预编译**：给合约提供 `PQVERIFY`，否则合约钱包、跨链桥、订单系统无法在链上验证 PQ 签名；
- **验签性能**：leanSPHINCS 验签以 Keccak 为主（EVM 约 82K gas、515 次 Keccak-f[1600]）；区块 1000 笔 PQ 交易的验签总耗时要实测，必要时并行验签（现有 `verifyTxsSignature` 已多 goroutine，确认 CPU 核数扩展性）；
- **区块容量**：7.7 KB/笔签名下，20 MB 区块按字节的笔数上限约 2,500（vs ECDSA 理论上万）；但最终笔数还受目标链 `maxTxNumber` 限制，**要按目标链实际配置单独算**（4.9.1、4.11.1），不要套用默认 10,000。

> 注：`Ty` 重贴是既有设计问题，与 PQ 无关。第一层加固已由 #1430 单独合入；本提案的新类型已强制 canonical `Ty`，旧类型的重贴面仍需独立评估，不要和 leanSPHINCS 主网绑定。

### 4.5 迁移路线：双栈 → 预登记 → 日落 → 兜底

#### 4.5.1 四个阶段

| 阶段 | 时间（相对 H0） | 共识/功能 | 用户动作 | 风险控制 |
|---|---|---|---|---|
| **P0 准备** | 现在 – H0 | 测试网验证 leanSPHINCS 插件 + v2 地址 + `Ty` 绑定；审计；钱包/交易所联调；公开演练 | 生成 PQ 地址、小额试转、备份 | 不上主网；测试网可重置 |
| **P1 双栈** | H0 起 | 激活 leanSPHINCS-layered、pq-v2 地址、`pq` 系统执行器；旧 ECDSA 仍可用；登记后即可 Rotate/Migrate，出块账户另行演练 | 迁移资产；可做**预登记**；交易所支持 PQ 提币 | 双栈共存；限额/监控；保留回滚 |
| **P2 迁移激励** | H0 + 12 个月 | PQ 交易费率优惠；新转入旧地址给出强提醒/限制（可选）；交易所截止日公告 | 完成迁移或预登记 | 预登记以实际关闭高度为准；不立即冻结 |
| **P3 旧签名日落** | H0 + 24–36 个月 | `ForkQuantumSunset`：拒绝旧椭圆曲线签名的新交易（按驱动能力：只接受实现 `crypto.QuantumSafeSigner` 的驱动，当前仅 leanSPHINCS；secp256k1/ed25519/sm2 及无签名交易均被拒）；预登记由 `ForkQuantumEnrollClose` 在预期 Q-day 前关闭（未配置该项时最晚在 P3 关闭）；已登记地址可用 PQ 救援；**账户型验证人完成出块账户迁移；ticket/BLS 等硬编码链路按 4.11 完成改造** | 迁移/救援；未登记地址无协议内迁移通道 | 救援窗口、治理多签、法律评估 |
| **兜底** | 任意 | 若 CRQC 提前或共识无法达成：按快照启动 PQ 新链/兑付 | 按公告领取 | 只作为最后手段；合约状态难迁移 |

> 时间是相对值，具体高度由治理提案确定。**不要在没有测试网演练和交易所确认的情况下定死主网高度。** 预登记窗口必须在**预期 Q-day 之前硬关闭**，不是等到 P3：Q-day 之后旧密钥已被攻破，晚关只会让攻击者有机会抢先登记未绑定的地址（4.5.2）。关闭时间由治理按威胁情报决定，关闭后已登记地址仍可轮换和迁移，旧签名是否可用另由 Sunset 决定。

#### 4.5.2 预登记、轮换和迁移（阶段 B）

三个动作均从 `ForkQuantumV1` 起开放，且要求两个驱动已启用。字段见 [pq.proto](../../system/dapp/pq/proto/pq.proto)，执行条件见 [pq.go](../../system/dapp/pq/executor/pq.go)。

| 动作 | 签名者及负载 | 成功后的效果 |
|---|---|---|
| `Enroll` (1) | 旧地址签名，排除 crypto ID 262 或地址 ID 5，并非只允许 ECDSA。`pqPubKey` 为 32 B，`algoID=1`，`nonce>0` | 只取 `tx.From()` 为旧地址，首次登记生效，不能覆盖。到 EnrollClose 或 Sunset 即关闭 |
| `Rotate` (3) | 当前登记的 PQ 密钥签整笔交易。`oldAddr` 指定记录，负载 `pqPubKey` 和签名公钥必须都匹配当前值；另含 32 B `newPQPubKey`、`algoID=1`、`nonce` | 更新登记公钥、轮换高度与 nonce，保留首次登记高度。不会转移原 PQ 地址的资产 |
| `Migrate` (2) | 当前登记的 PQ 密钥签名。负载含 `oldAddr`、`to`、`amount`、`nonce`；`amount` 为正整数（原生币最小单位），`to` 留空默认 `tx.From()`，非空必须为有效 pq-v2 地址 | 从旧地址可用余额转出指定金额，更新 nonce，保留登记，可分次迁移。无需等到 Sunset |

**状态与顺序**：[状态键](../../system/dapp/pq/types/types.go) 为 `mavl-pq-enroll-` 加 `address.FormatAddrKey(oldAddr)`。`GetEnrollment` 接收 `ReqString{Data: oldAddr}`，返回 `PQEnrollment`（旧地址、当前公钥、算法、状态、登记/轮换高度、最后成功的动作 nonce）；未登记返回 `ErrEnrollmentNotFound`。当前仅有 Active 状态，不存在“已迁完”标志。

每个旧地址共用一个 `uint64` 动作 nonce，与外层 `Transaction.Nonce`、钱包签名计数无关。首次须大于 0，后续 Rotate 和 Migrate 都必须**严格大于**记录值，允许跳号，无须恰好加一。例如登记 1 → 轮换 3 → 迁移 4 合法；再次使用 3 或 4 返回 `ErrNonceTooLow`。提交前查询最新记录，并为同一旧地址的并发操作协调顺序。不要耗尽 uint64 空间，当前没有重置机制。

**费用与范围**：单笔 Rotate/Migrate 按普通交易路径由签名的 PQ 地址付费，须预备手续费，不能依赖本次迁入的余额。迁移调用 `GetCoinsAccount().Transfer`，仅处理配置的 `coinExec`（含自定义 coinsx）下普通账户的原生币可用余额，不解冻、不提取执行账户资金，不迁移 Token、NFT、合约状态或权限。[跨执行器写权限](../../executor/allow.go) 对 V1 起的本链 pq、PQ crypto ID、migrate 动作和 `mavl-<coinExec>-` 前缀作限制；具体来源、目标、金额和授权由执行器校验。黑名单除交易收发方外还检查 Migrate 的 `oldAddr`、显式 `to` 及 Rotate 的 `oldAddr`。

**预登记不是花费锁**：Enroll 只检查新公钥长度和算法，不要求新密钥另签持有证明，务必先验证备份和公钥。窗口关闭与日落都不关闭 Rotate/Migrate；日落前旧密钥仍能花费余额，日落后未登记地址没有上述迁移授权。治理救援仍是建议。

**残余风险（必须披露）**：如果旧私钥在窗口关闭前已经泄露、或 Q-day 早于预期，攻击者可以抢先 `Enroll`，first-wins 让结果不可逆；而治理救援原本只覆盖“未登记地址”，覆盖不了被抢登的已登记项。这个场景在协议层无法用密码学区分——攻击者持有与被攻击者相同的旧密钥，任何“旧钥 + 新钥”双签都拦不住（两把钥匙他都有）。能做的只有：预登记状态公开可查、登记后向旧地址发提醒、把“有证据的被抢登”纳入治理救援（证据如登记高度之前的旧钥签名消息、交易所记录、继承文件），并推动用户在密钥可能泄露前完成登记。**不要承诺协议能自动纠错。**

#### 4.5.3 日落与救援

- **P3 不是“一键没收”**：先禁用旧椭圆曲线签名（secp256k1/ed25519/sm2 等）的新交易——代码按驱动能力 `crypto.QuantumSafeSigner` 判定（当前仅 leanSPHINCS），没有单独的治理名单，也不会自动冻结账户、禁止向旧地址转入或改变块头签名规则；保留已登记地址的 PQ 救援通道；
- **救援窗口**：建议至少 6–12 个月，作为运营支持期；当前代码没有迁移截止高度或自动转入治理的状态变更；
- **治理救援（未实现）**：多签 + 时间锁 + 公开地址清单 + 法律意见；只对能提供历史控制证明（如早期签名消息、交易所 KYC、继承文件）的案例开放；
- **合约资产**：通用救援不适用于合约内部状态；dApp 必须自行迁移/兑付，用户应提前撤出流动性；
- **验证人**：账户型共识在 P3 前完成出块账户迁移（须先确认该共识的签名域与授权规则）；自带验证人密钥、签名路径可插拔的共识按该共识完成密钥轮换。ticket 的 VRF、para/paracross/rollup 的 BLS 是共识代码里的独立链路，需要代码改造，不能按配置动作处理（4.11）。

#### 4.5.4 备选方案与取舍

| 方案 | 优点 | 缺点 | 结论 |
|---|---|---|---|
| **A. leanSPHINCS 单算法 + 预登记 + 日落（本提案）** | 不换链；密钥 32 B 种子/32 B 公钥；与以太坊字节布局一致 | 签名 7.7 KB；规范仍 Draft、实现未审计 | **推荐** |
| B. FIPS 205 SLH-DSA 单算法 | NIST 标准、合规性最好 | 与以太坊 leanSPHINCS 字节格式不同；需另做地址/验证器 | 合规优先时另开 CIP |
| C. Dilithium 单算法（测试网原型直上） | 签名小（2.4 KB）、验签快 | 非标准 round-3 实现；公钥 1.3 KB 私钥 2.5 KB 钱包改造大；密码学上信任格问题 | 参考/备选 |
| D. 快照新链 + 兑付 | 共识简单；一次性切干净 | 合约/DeFi 状态难迁移；交易所/用户易错过；信任基金会 | 仅兜底 |
| E. 只加 PQ 地址，不日落旧签名 | 改动最小；无争议 | 旧地址永远脆弱；“量子安全”名不副实 | 不可接受 |
| F. 强制所有地址在 H 日失效 | 简单粗暴 | 极易丢币；交易所/散户灾难；法律风险 | 拒绝 |

### 4.6 激活与治理

- **高度激活**：`ForkQuantumV1`（P1）、`ForkQuantumEnrollClose`（预登记窗口关闭，须 `V1 < EnrollClose <= Sunset`）、`ForkQuantumSunset`（P3）用链上高度门控，不用时间戳，避免出块波动；三个分叉默认都关闭（`MaxHeight`），治理必须显式配置。若未配置 `ForkQuantumEnrollClose`，`Enroll` 只会在 `ForkQuantumSunset` 被拒（与“Q-day 前硬关闭”的要求不符，部署时必须单独配置）；
- **节点升级**：主网激活前至少留 3 个月窗口；所有验证人/交易所/托管方必须升级；旧节点从 P1 接受新交易时就可能分叉；
- **测试网先行**：完整演练“激活 → 迁移 → 预登记 → 日落 → 救援”，至少两轮，包含交易所模拟；
- **回滚**：P1/P2 保留回滚预案；P3 之后不承诺回滚（否则日落无意义）；
- **治理**：CIP 公开评论 → 社区投票/验证人信号 → 基金会发布签名公告 → 激活；
- **紧急条款**：若出现可信 CRQC 证据或链上异常，按预授权流程提前激活 P3；紧急动作需多签 + 公开说明，不能暗箱冻结。

**配置与升级顺序**（[初始化](../../types/config.go)、[分叉联动](../../types/pq.go)、[默认值](../../types/fork.go)）：

1. **关闭和排序**：配置值 `-1` 表示关闭（内部 `MaxHeight`）。V1 关闭时另外两项必须关闭。V1 开启后可分别设置 EnrollClose、Sunset；开启的高度均须严格晚于 V1，两者都开时 EnrollClose 不得晚于 Sunset。两者都关则登记持续开放。
2. **阶段 A 本地开关**：不设 V1 时，只有在 `[crypto].enableTypes` 中显式包含 `leansphincs` 并设置 `[address.enableHeight].pq=H` 才可配对启用；`[crypto.enableHeight].leansphincs` 缺省为 0。两者须同启同高，否则初始化失败。保留其他所需驱动，不能把白名单替换成单一 PQ 算法。各节点的历史高度必须一致。
3. **配置 V1 后先联动再校验**：非空 crypto 白名单补入 `leansphincs`；空名单展开为已注册驱动（排除 `none`）并包含 `leansphincs`。两驱动统一到 V1，唯一例外是已显式配对且同在更早的非负高度启用，重放时保留该高度。`[fork.sub.pq].Enable` 始终跟随 V1，不能提前或独立打开执行器；V1 前 `tx.check` 对真实执行器名为 pq 的交易（含平行链前缀）返回 `ErrActionNotSupport`。
4. **升级旧配置**：显式提供 `[fork.system]` 时，即使 local 链也按显式表处理。开启完整检查时须补齐全部注册分叉，包括三个 Quantum 键和 `[fork.sub.pq]`。`DisableForkCheck=true` 跳过完整性检查，缺项沿用注册高度而非全零；V1 开启仍补入 `AllowUserExec`，不跳过 `CheckPQConfig` 的排序与配对校验。

**日落判定**：[交易检查](../../types/tx.go) 在零费率提前返回之前执行 V1/Sunset 门控。Sunset 起，[isQuantumSafeSign](../../types/sign.go) 按执行器和签名类型加载该高度可用的驱动，检查可选的 `SignTyBinder`，要求 `QuantumSafeSigner.IsQuantumSafe()` 返回 true，否则返回 `ErrQuantumSunset`。这是交易准入条件，不替代验签，也不是给所有具有该能力的驱动授予 pq 轮换或迁移权。

### 4.7 生态改造清单

| 角色 | 必须做的事 | 验收标准 |
|---|---|---|
| 钱包 | 生成/导入 leanSPHINCS 种子（32 B）；迁移/预登记入口；地址簿识别；2^30 用量计数（阶段 B） | 测试网全流程 + 恢复演练 |
| CLI/SDK | `account create -t 5`、`wallet sign -p 5`、专用迁移 CLI 待阶段 C | 与钱包一致；错误码清晰 |
| RPC/索引/浏览器 | 识别 `Ty`、算法 ID、PQ 地址、迁移状态 | 不把 PQ 地址当非法地址 |
| 交易所/托管 | PQ 充值地址、提币、冷热钱包迁移、储备证明 | 至少 2 家完成联调后再定 H0 |
| 验证人 | 升级节点；**账户型共识迁出块账户，独立验证人密钥按共识轮换；ticket 迁矿工签名/VRF/票绑定；para/paracross/rollup 等 BLS 链路单列迁移（4.11）**；监控区块签名体积 | 出块/传播不退化；ticket 能连续出块 |
| dApp/合约 | 迁移合约；接入 `PQVERIFY`；公告用户撤资 | 迁移前后状态可对账 |
| Token 发行方 | 快照/兑付/迁移方案 | 持币人可验证 |
| 跨链桥 | 两端签名方案升级；暂停/恢复流程 | 不因单端升级丢币 |
| 基金会 | 审计、漏洞赏金、签名发布、迁移门户、法律意见 | 第三方审计报告公开 |

#### 4.7.1 阶段 C：命令行演练（需阶段 C 版本，不属于 v1.80.0）

以下示例使用同一旧地址。`PK` 和 `NEXT_PK` 是 32 字节公钥的十六进制表示，**不要填私钥或助记词**。`enroll`、`rotate`、`migrate` 只输出未签名交易，须逐笔核对、签名、广播并确认执行成功，再按链上记录选择下一笔 nonce；示例假定没有其他操作。

```sh
chain33-cli pq enroll --pubkey "$PK" --nonce 1
# 由旧地址签名并确认上链后查询
chain33-cli pq enrollment --old "$OLD"
chain33-cli pq rotate --old "$OLD" --pubkey "$PK" --new-pubkey "$NEXT_PK" --nonce 2
# 由 PK 对应的当前登记密钥签名。确认轮换后，迁移改由 NEXT_PK 对应的密钥签名
chain33-cli pq migrate --old "$OLD" --amount 100000000 --nonce 3
chain33-cli pq usage --addr "$NEXT_PQ_ADDR"
```

- `--amount` 是原生币**最小单位**的正整数，不是按显示精度输入的币数。省略 `--to` 转给签名者；指定时必须是有效的 pq-v2 地址。轮换、迁移前应为相应的签名地址准备手续费。
- `enrollment` 调用 `Chain33.Query` 的 `pq.GetEnrollment`；未登记是查询错误，不代表 nonce 为零的有效记录。`usage` 调用 `Chain33.ExecWallet`（`execer: "wallet"`、`funcName: "GetPQSignUsage"`、`payload: {"data":"<pq-v2 地址>"}`），只反映所连接钱包的本地记录。`unknown=true` 时不能将 `count=0` 理解为从未使用，应按 `rotationNeeded` 提醒轮换；其他钱包或离线签名不在本地计数内。请使用可信钱包节点。

### 4.8 测试与验收

**密码学**：

- **已有 KAT**：[向量](../../system/crypto/leansphincs/leansphincs/testdata/ethlib_vectors.json) 来自 EthLib PR #152 `aa99d5f`（经 SPHINCS- fixture，CC0-1.0），含 4 组 key_gen、5 组 sign、24 组 verify 和 Lean known answer。[测试](../../system/crypto/leansphincs/leansphincs/kat_test.go) 核对确定性输出、拒绝用例和逐层中间值。复现：`go test ./system/crypto/leansphincs/leansphincs -run 'EthlibVectors|LeanKnownAnswer' -count=1`。固定向量不代表上游规范冻结或完成独立审计；
- 至少两个独立实现（如 leanVM Go bindings、SPHINCS- Rust/WASM、Python 参考）交叉验证；
- 畸形公钥/签名/长度 fuzz；侧信道与常量时间检查；
- 域分离、`Ty` 绑定、`chainID` 重放测试；
- 通用签名能力回归：未实现 `TxSignMessageBuilder` 的旧驱动签名 hash/结果不变；`MessageHash(TxSignMessage(ctx, msg)) == PQTxMsg`，改 `Ty`/`tx.ChainID` 会改变前像；unsigned 编码恰好 32 B 的交易仍签域摘要；
- 地址类型绑定：未实现 `SignTyBinder` 的旧驱动保持原有 `Ty` 行为；leanSPHINCS 只接受 canonical `EncodeSignID(262,5)`；地址驱动通过 `CryptoID()` 声明绑定，交易验签按高度确认地址启用并检查 address→crypto 反向绑定，legacy 地址驱动返回 0 不受影响；mempool 的 `CheckSignAddressAtHeight` 与共识 `CheckSign` 一致拒绝非法 `Ty`/未启用地址格式；
- 块头边界：默认配置下旧 crypto 借用 pq 地址 ID 的块头签名仍可验签，块头不接受地址格式绑定/启用高度约束，保持未升级节点接受集合；
- 激活与配置：`leansphincs`/`pq` 默认禁用；未设 V1 时仅启用其中一个或高度不一致则启动失败，设 V1 后检查联动与历史高度保留；mempool 的签名、收款地址与黑名单检查统一使用下一块高度；账户黑名单同时接受 20 B 旧地址与 32 B pq-v2 地址 hash；`ForkQuantumV1` 之前 `pq` 执行器的所有动作被拒绝（`ErrActionNotSupport`）；
- 钱包：PQ/ETH dump/import 往返保留地址类型（旧两字段备份按 AddressID=0 兼容）；V3 备份带 `pqUsage` 计数（unknown 表示不可信）；带版本头的新备份被旧钱包拒绝而不是静默跳过；导入未知更高格式版本返回明确错误；dump 错误不落盘；`getPrivKeyByAddr` 接受 EIP-55 与大小写形式；默认禁用驱动 dump 报错；

**协议/共识**：

- 单测：地址编解码、checksum、`EncodeSignID`/`ExtractAddressID`、`CheckSign`；[执行器端到端用例](../../executor/pq_integration_test.go) 覆盖登记、轮换、迁移、查询及日落检查；
- 集成：testnode 上创建 PQ 账户、转账、Token、EVM 调用、多签、交易组；
- 恶意用例：改 `Ty`、改 `chainID`、截断签名、重放、跨地址类型重贴；
- 交易/区块域区分：交易使用 `C33-PQ-TX-v1` 前像，区块签名不使用该交易域；若后续定义区块域需单独回归；
- 共识：激活高度前后区块重放一致；旧节点分叉检测；**账户型验证人 PQ 出块账户 + 独立验证人密钥轮换的全周期演练**；
- 费率/入口：PQ 交易按实际签名长度计费，能通过节点 `CheckSign`/mempool 检查（不出现 `ErrTxFeeTooLow`）；PQ 地址调用 EVM 时要么按映射规则正常执行，要么返回明确错误，不能 panic；
- 目标链基线：按目标链的 `maxTxNumber`、`poolCacheSize`、`disableLtBlock`、出块间隔跑满块演练（4.11.1）。

**性能/运维**：

- 验签吞吐：以实测为准（EVM 约 82K gas/笔；链下 Keccak 515 次置换），满块笔数的总耗时与并行扩展性；
- TPS、区块传播、mempool 命中率、存储增长（1000 笔 PQ 交易区块约 8 MB）；
- 交易所批量提币、钱包批量迁移；
- 灾难恢复：节点重启、快照恢复、私钥恢复。

**验收门槛（建议）**：

1. 第三方密码学 + 协议审计无高危未修；
2. 测试网连续 30 天无共识故障；
3. 至少 2 家交易所 + 2 家钱包完成联调；
4. 迁移演练覆盖 10 万地址、成功率 > 99.9%；
5. 治理提案通过，激活高度提前 90 天公告；
6. 4.1 的 go/no-go 三道门槛全部满足（规范冻结、双实现 + 审计、布局稳定）。

### 4.9 区块体积：7,740 B 签名的代价与优化路径

#### 4.9.1 先算账

| 指标 | ECDSA（secp256k1） | leanSPHINCS-layered | 倍数/说明 |
|---|---|---|---|
| 单笔签名 | 约 71 B | **7,740 B** | 约 109× |
| 单笔交易（含 body/pubkey） | 约 200 B | **约 8.0 KB** | 约 40× |
| 1,000 笔交易 | 约 200 KB | **约 8.0 MB** | 约 40× |
| 20 MB 按字节满块 | 约 100,000 笔 | **约 2,500 笔** | 字节放大 40×；实际还受 `maxTxNumber` 限制 |
| 满块（`maxTxNumber=10,000`，上游默认） | 10,000 笔 | **约 2,500 笔** | 取字节上限；笔数降约 4× |
| 满块（`maxTxNumber=1,500`，比特元现网） | 1,500 笔 | **1,500 笔** | 笔数不变，块约 12 MB |
| 10 TPS 日增 | 约 170 MB | **约 6.9 GB** | PQ 年增约 2.5 TB；170 MB 是 ECDSA 基线，别混用 |
| 100 TPS 日增 | 约 1.7 GB | **约 69 GB** | 年增约 25 TB |
| 10 TPS 带宽 | 约 2 KB/s | **约 80 KB/s** | 每 10s 块约 800 KB（默认配置） |
| 100 TPS 带宽 | 约 20 KB/s | **约 800 KB/s** | 每 10s 块约 8 MB |

结论：**真正的问题不是“20 MB 装不下”，而是“每个经济动作 8 KB”**。20 MB 上限（[`types/config.go`](../../types/config.go)、[`system/consensus/base.go`](../../system/consensus/base.go)）在 10–50 TPS 下并不紧；紧的是平均带宽、存储和手续费。因此优化目标是**摊薄每笔签名**，不是简单调大区块上限。**但“笔数降 4×”只在 `maxTxNumber=10,000` 的默认配置成立**：比特元现网 `maxTxNumber=1,500`，PQ 不减少每块笔数，只把块从约 300 KB 放大到约 12 MB。下表按 10s 出块估算，实际以目标链配置和出块间隔为准（4.11.1）。

优化分三类：不改签名/块结构、改共识、换算法。

#### 4.9.2 不改签名/块结构：应用层与网络层优化

1. **批量输出/批量动作（性价比最高）**
   - 一次签名对应多个收款动作：交易所 100 笔提现打包成 1 笔交易，签名成本从 `7,740 × 100` 降到 `7,740 × 1`，加上输出字段后每笔约 **100–120 B**（仍比 8.0 KB 小约 70×）。
   - 落地方式：给 `coins` 增加 `BatchTransfer`（`To/Amount` 数组），给 `token` 增加批量转账 action；所有输出同一发送方、原子执行。新 action 需要 protobuf 变更与高度门控，但不动签名算法和区块结构。
   - 注意：**现有交易组不省签名**——`CreateTxGroup` 负责组装，组内交易仍须分别签名；要省签名必须新增“一个签名覆盖多个动作”的信封，不能只靠 tx group。
   - EVM 场景可用 multicall 合约达到同样效果：一次调用、一个签名、多个内部动作。

2. **LightBlock 轻广播（上游默认开启，但目标链可能关掉）**
   - `system/p2p/dht/protocol/broadcast` 在 `disableLtBlock=false` 且区块大于 `minLtBlockSize`（默认 100 KB）时，只广播 header + miner tx + 交易哈希，其余交易让对端从 mempool 取（[`broadcast.go`](../../system/p2p/dht/protocol/broadcast/broadcast.go)、[`lightbroadcast.go`](../../system/p2p/dht/protocol/broadcast/lightbroadcast.go)）。
   - PQ 区块几乎必然超过 100 KB；上游默认会触发，但比特元现网配置是 `disableLtBlock=true`，12 MB 满块会整块广播。**PQ 上线前必须先确认目标链 `disableLtBlock=false`，并按 PQ 区块大小调 `minLtBlockSize`**，否则 P1 就会遇到带宽问题。
   - 它**省的是区块传播，不省交易 gossip**（交易本身仍要广播一次 8 KB）。

3. **手续费与 mempool 参数**
   - `GetRealFee` 按 `size/1000+1` 计费（[`types/tx.go`](../../types/tx.go)）：7,999 B 是 8 段，8,000 B 是 9 段，不能从约 8 KB 推定固定段数。若 `minFee` 不为 0，PQ 用户会被动多付；可考虑**按字节的统一费率**或阶段性 PQ 折扣（配单账户上限，防止刷量）。
   - mempool 上游默认 `poolCacheSize=102400`（[`types/defaultcfg.go`](../../types/defaultcfg.go)）→ 8 KB/笔时**约 819 MB**；`system/mempool/const.go` 里的 10,240 只是配置缺失时的兜底常量，不是默认配置。目标链若把 `poolCacheSize` 调小，要按 8 KB/笔重算容量；同时评估 `maxTxNumPerAccount`，避免大交易挤爆缓存。

4. **存储分层（全节点增长是硬约束）**
   - 按 10 TPS、8 KB/笔，PQ 交易本身**年增约 2.5 TB**；这还只是交易体，不含签名独立存储/索引。所有全量保存交易体的节点（全归档、交易所、浏览器索引）都要承担这个量级；若目标链现有全节点数据在数百 GB 量级，一年内就可能翻倍甚至更多。
   - `chunkblockNum`/`disableShard`/分片比例已支持归档与裁剪；上线前必须明确“全归档节点 / 裁剪节点（最终性后丢 witness → 4.9.3）/ 轻节点（只存 header）”各自保留什么，交易所和浏览器用归档索引，而不是每台业务节点都存全量。
   - 存储策略要和 4.9.3 的 witness 分离排期绑定：**不能默认所有节点都永久保存 8 KB 签名**。

#### 4.9.3 改共识：能真正减小“块”的只有两类

1. **签名与交易体分离（detached witness）**
   - 关键代码事实：`ForkRootHash` 之后，Merkle 根用 `tx.FullHash()`（**包含签名**）；`ForkRootHash` 之前才用 `tx.Hash()`（不含签名），见 [`common/merkle/merkle.go`](../../common/merkle/merkle.go)。
   - 所以当前主网的签名已经**承诺进块头**，不能简单“把签名挪出去”；要做必须新开一个 fork：header 增加 `WitnessRoot`，body 用 `tx.Hash()` 建 Merkle 根，签名放独立 witness 段，块头同时承诺 witness 根。
   - 效果：全节点在出块时仍要接收/验证 8 KB；**裁剪节点可在最终性后丢弃 witness，存储降约 97%**；轻块广播可跳过 witness。它不是“让全节点少收字节”，而是“让不同节点只存自己需要的部分”。
   - 代价：区块版本、header、数据库 schema、P2P 协议、轻客户端证明全要改，属于大工程，不建议放进 P1。

2. **聚合证明（STARK/递归证明）**
   - 把 N 个签名验证压成一个常数大小 proof（约 100–300 KB），链上只验一个 proof，理论最优。
   - 但 leanSPHINCS 的验签本身就是大量 Keccak-256 压缩；2,500 笔/块的证明在 10s 出块窗口内**当前不可行**。可研究“每 N 个块聚合一次”的 checkpoint 方案，但那会改变验证/信任模型，不适合作为主网前提。
   - 结论：研究方向保留，不阻塞主网。

3. **自定义 leanSPHINCS 参数（不推荐）**
   - leanSPHINCS-layered 已经把签名压到 7,740 B；再减少 hypertree 层数/FORS 数量会改变安全参数和 2^30 生命周期，需要重新做安全性分析与规范对齐，主网不建议。

#### 4.9.4 换算法：这是政策选择，不是优化

- 本提案**只保留 leanSPHINCS**；不引入 FIPS 205 SLH-DSA 作为第二算法，也不做分层算法。
- 若 8 KB 不可接受，唯一的方向是**另开 CIP 换算法**：ML-DSA-44（FIPS 204，约 2,420 B）、Falcon-512（约 666 B，FIPS 206 尚未定稿），或把高频交易放到 L2/支付通道。
- 这些方案都会放弃“与以太坊 leanSPHINCS 字节布局一致”的选型理由；不要把“加第二算法”当成块大小的优化手段。

#### 4.9.5 推荐组合

| 阶段 | 措施 | 目标 |
|---|---|---|
| **P1（主网首发）** | leanSPHINCS-layered + `coins/token` 批量输出 + LightBlock + 费用/mempool 调参 | 接受 8 KB/笔，先服务 10–50 TPS；交易所提现走批量 |
| **P2（存储/带宽吃紧时）** | witness 分离研究 + 批量签名推广到 EVM multicall | 裁剪节点存储降约 97%，不改变全节点验证成本 |
| **长期（研究）** | STARK 聚合 / checkpoint 聚合 | 只在证明成本可接受时启用，不阻塞主网 |

一句话：**先用“批量”把 8 KB 摊到多个经济动作上，再用“witness 分离”解决存储；不要为了块大小放弃 leanSPHINCS，除非另开 CIP 换算法。**

### 4.10 与以太坊签名格式的关系：能兼容到哪一层

#### 4.10.1 先结论

- **不能**把 leanSPHINCS 做成以太坊 ECDSA 的 65 字节 `(v,r,s)` 可恢复签名，也不能用 `ecrecover` 验证：leanSPHINCS 是哈希签名，签名约 7,740 B，公钥 32 B，消息固定 32 B，没有恢复位。
- **可以**采用以太坊已经定义的 leanSPHINCS **proof/frame 格式**：EIP-8141 的 `LEANSPHINCS_VERIFIER` 输入是 `key(32) || msg(32) || signature(7740)`，共 7,804 B；主线已实现该长度的输入验签函数，公钥分量顺序须按 4.3.3 核对。但两边 `msg` 构造不同（Chain33 用 `C33-PQ-TX-v1` 域），交易本身不能跨链互验，也不能跨链重放。
- **可以**在应用层做到“以太坊兼容”：20 字节地址 + ERC-1271 `isValidSignature(bytes32,bytes)` + EIP-712/EIP-191 摘要；现有 dApp 只要支持 ERC-1271 就能验证。
- **不能**让现有 EOA / `eth_sign` / `personal_sign` / `ecrecover` 工具链无感兼容；这需要 EIP-8141 这类原生账户抽象，而 EIP-8141 仍是 Draft。

#### 4.10.2 三个层次

| 层次 | 以太坊现状 | leanSPHINCS 能否 | 说明 |
|---|---|---|---|
| 交易签名（EOA） | ECDSA secp256k1，`(yParity,r,s)` 65 B，`ecrecover` | **否** | 共识层签名格式，不是应用层可替换的 |
| 合约签名验证 | ERC-1271（Final） | **能** | 合约钱包 `isValidSignature` 接受任意 bytes；dApp 需支持 |
| 原生 PQ 交易 | EIP-8141 Frame Tx（Draft） | **能（草案）** | `LEANSPHINCS_VERIFIER`，输入 7,804 B，gas 13,200 |
| 签名聚合 | EIP-8288（Draft） | **能（草案）** | `LEANSPHINCS_SCHEME=0x10`，96 B dependency |
| 密钥派生 | ERC-8499（Draft） | **部分** | ERC-8499 定义 SLH-DSA 派生；leanSPHINCS 复用其“BIP39 → HKDF、不走 BIP32/ECC”的思路 |

#### 4.10.3 以太坊已有的签名标准

**已经 Final 的**：

- **ECDSA 交易签名**：Yellow Paper + EIP-155/2718/2930/1559/4844；`(yParity,r,s)`，低 s。这是“以太坊交易签名格式”的本体描述。
- **ERC-1271（2018 Final）**：合约签名验证标准 `isValidSignature(bytes32,bytes)`。这是当前唯一生产可用的“任意签名算法”标准，也是 leanSPHINCS 智能账户今天就能落地的方式。
- **ERC-4337**：UserOperation 的 `signature` 是 `bytes`，算法由账户定义；它不是签名格式标准，但给了任意签名一个传输位。
- **ERC-6492**：预部署合约的签名验证。

**Draft / 未定稿的**：

- **EIP-8141（2026-01，Draft）**：Frame Transaction，定义 `LEANSPHINCS_VERIFIER`（devnet 临时地址 `0x81a3`），输入 `key(32)||msg(32)||signature(7,740)`，固定 7,804 B；`compute_sig_hash(tx)` 把 signer key 和 proof 长度/摘要绑进签名哈希。
- **EIP-8288（2026-06，Draft）**：mempool 聚合，`LEANSPHINCS_SCHEME=0x10`，dependency 为 96 B `(scheme, data_hash, verification_key_hash)`。
- **ERC-8499（2026-11，Draft）**：BIP39 派生哈希签名密钥，明确不走 BIP32/ECC。
- **没有**一个最终版的“leanSPHINCS 账户签名标准”；以太坊自己也在等 EIP-8141/8288 定稿。

#### 4.10.4 leanSPHINCS 与 SLH-DSA 不是同一个参数集

| 项 | leanSPHINCS（以太坊） | SLH-DSA（FIPS 205） |
|---|---|---|
| 哈希 | **Keccak-256** | SHA2 / SHAKE |
| 公钥 | 32 B（`root ‖ P`，SPHINCS- 布局） | 32 B（128s） |
| 签名 | **7,740 B** | 7,856 B（128s） |
| 消息 | 固定 32 B | 任意长度 + context |
| 标准状态 | EIP-8141/EIP-8288 Draft | NIST Final |
| 验证输入 | `key \|\| msg \|\| sig` = 7,804 B | 由实现定义 |

二者同属 SPHINCS+ 系无状态哈希签名，但**不能字节级互换**；地址/算法 ID 必须区分。

#### 4.10.5 对 Chain33 的建议

1. **原生交易**：保留 `Signature`，按 4.3.1 构造交易域。`algoID` 参与地址哈希，不是交易域额外字段；7,804 B 是验证器输入，不是原生交易编码。
2. **EVM 兼容**：插件仍须注册 `PQVERIFY` 预编译，输入与 EIP-8141 `LEANSPHINCS_VERIFIER` 保持一致（7,804 B），但地址和 gas 用 Chain33 自己的参数；合约钱包、跨链桥、dApp 可以直接复用验证逻辑。
3. **合约账户**：提供 ERC-1271 适配器（`isValidSignature`），让现有 dApp 用标准接口验证；这是“今天就能兼容”的路径。
4. **单一算法**：只启用 `algoID=1` 的 leanSPHINCS-layered；不设 `algoID=2`，不保留 FIPS 205 / Dilithium。若监管要求 FIPS 205，另开 CIP，不在本提案内引入第二算法。
5. **不要**把 7.7 KB 签名塞进以太坊 legacy/typed tx 的 `(v,r,s)` 字段；需要新 tx 类型或 4337/relayer 模式。

一句话：**leanSPHINCS 可以采用“以太坊的 leanSPHINCS frame 格式”，但不能采用“以太坊 ECDSA 的 65 字节签名格式”；前者是 EIP-8141 Draft，后者是共识层且不可替换。**

#### 4.10.6 实现现状（2026-12）

| 实现 | 形态 | 状态 | 备注 |
|---|---|---|---|
| ethereum/EthLib `Cryptography/Sphincs` | Lean 4 规范 + C export + Python bindings + KAT | **已实现**（PR #152，2026-11-03 合并）；**2026-12-04 从 EthLib 移除**（PR #5460） | 移除说明：leanVM 已迁到 `leanEthereum/leanVM`；EIP-8141 仍引用旧 commit 的规范 |
| leanEthereum/leanVM | Rust/Lean，leanSPHINCS 聚合 + Python/Node/Java/Go/Zig/Nim bindings | **开发中，not production ready** | README：leanSPHINCS aggregation 约 690/s；形式化声明仍在 review，Rust 实现与规范的 faithfulness 证明仍 WIP |
| nconsigny/SPHINCS- | Solidity EVM verifier（`leanSphincs-layered`） | **研究原型，未审计** | 7,740 B 签名，约 82K gas，2^30 安全上限；仅部署在 ethrex privacy testnet，未上 Sepolia |
| safu（BermudaBay） | ERC-1271 PQ Safe，owner 为 leanSPHINCS 密钥 | **pre-audit** | 可在今天的以太坊上运行（不需要新 EIP）；AUDIT_RFQ 阶段 |
| EIP-8141 / EIP-8288 | 协议层 frame / aggregation | **Draft，devnet** | `LEANSPHINCS_VERIFIER` 地址 `0x81a3` 为临时 devnet 分配 |

结论：**有代码实现，但还没有“主网级、已审计、最终标准”的实现。** 对 Chain33 来说，可以参考 EthLib 规范、leanVM 的 Go bindings 和 SPHINCS- 的 EVM verifier，但必须自己做审计、参数冻结和跨实现 KAT，不能把研究原型直接当生产依赖。

### 4.11 各链落地前提：框架结论不能直接套到每条链

1.3 说“不需要 leanXMSS/leanVM 那套聚合工程”，指的是**上游 chain33 框架**。生产链大量使用 `33cn/plugin` 里的共识/dApp，这些代码不在本仓库，也不能靠“换 crypto 驱动 + 轮换密钥”完成迁移。合入前请把下面几条写进目标链的实施清单。

#### 4.11.1 先锁定目标链的配置基线

| 参数 | 上游默认 | 比特元现网（v6.9.6，据 #1429 评论） | 影响 |
|---|---|---|---|
| `maxTxNumber` | 10,000 | 1,500 | 满块笔数上限；PQ 下按字节约 2,500 笔，但最终取 `min(字节上限, maxTxNumber)` |
| `poolCacheSize` | 102,400 | 102,400 | 8 KB/笔时约 819 MB；10,240 只是代码兜底常量 |
| `disableLtBlock` | false | true | PQ 满块 12 MB 会整块广播 |
| 出块间隔 | 视链 | 5 s | 带宽/验签窗口 |

**4.9 的结论必须按这两列分别代入**：比特元现网是“1,500 笔 / 12 MB”，笔数不变、字节放大 40×；上游默认配置才是“2,500 笔 / 20 MB，笔数降 4×”。“按 maxTxNumber 容量降 4×”只对 `maxTxNumber=10,000` 成立。

#### 4.11.2 ticket 共识：不是“账户签名可插拔”

`plugin/consensus/ticket` 把 secp256k1 写死在签名和 VRF 里：

- `createMinerTx`：`tx.Sign(types.EncodeSignID(types.SECP256K1, addressID), priv)`，矿工交易永远是 secp256k1 Ty；
- VRF：`secp256k1.PrivKeyFromBytes(priv.Bytes())` + `vrf.PrivateKey`，是 ECVRF；
- `genPrivHash` 与票/矿工地址绑定，矿工迁到 PQ 地址后 `getPrivMap` 找不到私钥、票也对不上。

所以 ticket 链的迁移是**代码工作**：矿工交易签名 → PQ 驱动、票绑定地址 → pq-v2、VRF → 需要 PQ 可验证随机函数（哈希签名不能直接替代 ECVRF；目前没有成熟标准，属于未决问题），以及冻结期内的票处理。**不能归入“运营/配置动作”，否则 P3 会停链。**

#### 4.11.3 BLS 链路：para/paracross、rollup，以及可选 BLS 的 qbft/tendermint

- `plugin/consensus/para/parablssign.go`：`crypto.Load("bls", -1)`，由 `blsSign` 配置启用；启用后 paracross 用 BLS 聚合签名；
- `plugin/consensus/rollup/validator.go`：验证人固定用 BLS 公私钥签名/聚合验签；
- `plugin/consensus/qbft`、`tendermint`：`SignMap` 注册可选 `bls`（`AuthBLS = 259`）；代码默认 `signName=ed25519`、`useAggregateSignature=false`，qbft 的示例配置启用了 BLS 聚合，是否启用以目标链配置为准。

BLS12-381 是配对曲线，Shor 可破；把 `crypto.Load("bls")` 换成哈希签名驱动**不会**自动工作，因为聚合签名是共识消息格式的一部分。迁移需要：单签改逐验证人 PQ 签名（体积/带宽重算），或引入 PQ 聚合方案（类似 leanXMSS + 证明，工程量大）。建议在 P3 前给这些链单独排期，不要假设“账户迁完就结束”。

#### 4.11.4 EVM 入口：原生 PQ 地址会让 `getCaller` panic

`plugin/dapp/evm/executor/exec.go` 的 `getCaller` 直接解引用：

```go
func getCaller(tx *types.Transaction) common.Address {
    return *common.StringToAddress(tx.From())
}
```

`StringToAddress` 用 btc 驱动 `FromString` 解析，而 btc 驱动要求 25 B（`len(raw) != 25` 直接报错）；pq-v2 地址是 38 B，解析失败返回 nil，`*nil` 直接 panic → `ErrExecPanic`，**手续费已扣**。`PQVERIFY` 只解决合约内验证，救不了调用入口。

上线前必须二选一并写进规范：

- **映射**：定义 pq-v2 → 20 B 的确定性映射（例如 `keccak256(algoID‖pubkey)[:20]`），EVM 账户状态挂在这个 20 B 地址上，PQ 签名验签在入口完成；或
- **隔离**：明确“PQ 账户不直接调用 EVM”，只允许通过合约钱包（ERC-1271 / `PQVERIFY`）参与。

无论选哪种，都要加一条集成用例：pq-v2 地址发起 EVM 调用，不得 panic。

#### 4.11.5 钱包费率：按签名类型预估，按实际大小验收

[GetRealFee](../../types/tx.go) 在 `Signature == nil` 或驱动无长度提示时只预留 300 B。未签名交易可设置 `Signature.Ty` 且留空签名字节，此时按驱动报告补足签名和缺少的公钥字节，另加 32 B 编码及 Fee 增长余量；已签名交易按实际编码长度计算。

**钱包估费路径（阶段 A 起）**：已实现 `SignSizeReporter`（leansphincs 报告签名 7,740 B、公钥 32 B）；`types.SignSizeHint` 与 `GetRealFee` 在未签名交易带 `Signature.Ty` 提示时按报告长度估算，钱包 `getRealFeeForSignID` 在 `sendTransaction`、`ProcSendToAddress`、`ProcSignRawTx` 等入口签名前按实际 `signID` 估算，修复了 7.4 KB 签名漏算。`CreateTxGroup` 生成组的默认组费只按每个成员 300 B 预留；指定成员单签（`index>0`）时钱包按该成员 `Ty` 重新估算整组费用，费用不足返回 `ErrTxFeeTooLow` 且不修改组头/组费（不破坏其他成员已签的 Header），整组签名（`index<=0`）则重算组费并重建 Header；混合 ECDSA/PQ 交易组已有回归测试。`CreateTxGroup` 与所有目标链入口仍需按 4.8 的费率验收用例覆盖。

#### 4.11.6 落地前提清单

| 链路 | 改动类型 | 最小验证 |
|---|---|---|
| 目标链配置基线 | 配置/参数 | 满块 12 MB 演练；LightBlock 开启 |
| ticket 签名 + VRF + 票绑定 | 共识代码 | PQ 矿工连续出块；票迁移演练 |
| para/paracross/rollup BLS | 共识代码/协议 | 跨链结算在 PQ 验证人下完成 |
| EVM 入口 | 代码/规范二选一 | pq 地址调用 EVM 不 panic |
| 钱包费率 | 客户端 + 节点 | PQ 交易通过 checkTx |

---

## 5. 升级前如何保护资产

> 先给结论：**先做备份和测试网演练，未激活的链不要向 PQ 地址转入资产。** 目标链正式支持后，可选两条路径：把资产转到后量子地址，或把旧地址预登记到后量子公钥（必须在预期 Q-day 前完成且窗口关闭，且预登记仅授予原生币迁移权，不锁定余额，4.5.2）。其他动作都是辅助。

### 5.1 个人持币者

1. **先在测试网走一遍**：生成 PQ 地址 → 小额转入 → 转出 → 恢复钱包。确认地址、助记词、备份都正确，再动主网资产。
2. **把长期资产转到 PQ 地址**：只转到“新的 ECDSA 地址”不算保护；新地址一样会被 Shor 打。
3. **不要复用地址**：旧地址只要发过交易，公钥就已暴露；重复使用会扩大长期暴露面。
4. **分散存放**：多个 PQ 地址、不同钱包/设备；大额考虑 leanSPHINCS 多签（待支持）。
5. **备份 32 B 种子**：leanSPHINCS 种子只有 32 字节（64 hex 字符），与现有 secp256k1 私钥同量级；用加密文件 + 离线介质 + 多地备份；定期做恢复演练。
6. **保护助记词**：不拍照、不上云、不发微信；不使用来路不明的“迁移工具”；不在线输入私钥。
7. **只信官方签名公告**：核对官网/ GitHub/GPG 签名；警惕“空投/迁移/兑换”钓鱼链接；不要向陌生合约批量授权。
8. **合约/质押/流动性**：升级前核对解锁期、提现期限和 dApp 支持的收款地址，必要时先撤回到当前支持的自托管地址。目标链和提现入口均支持 PQ 地址后，先小额验证再转入；不要在旧合约里等“自动迁移”。
9. **交易所**：确认交易所支持 PQ 提币地址；先小额测试；关注暂停/恢复公告；不要继续用旧充值地址。
10. **继承与应急**：把“如何恢复 PQ 钱包”写进继承计划；家人/合伙人要知道备份位置和操作步骤。

**常见误区**：

- “我的地址没花过，公钥没暴露，所以安全” → 只在你不花的前提下成立；一旦要花，暴露窗口就出现，且 Q-day 可能在你花之前到来。
- “等主网升级完再迁” → 升级不会自动把旧地址变安全；越晚迁，越接近攻击窗口。
- “项目方会统一空投/兑换” → 没有共识承诺的兑付不可依赖；合约资产尤其难。

### 5.2 交易所、托管与机构

1. **把量子风险纳入董事会/风控**：列出所有地址、公钥暴露情况、托管方、链上合约依赖。
2. **支持 PQ 充值/提币**：至少完成测试网 + 主网小额联调；地址校验、memo/tag、限额都要适配。
3. **冷热钱包迁移**：冷钱包优先；多签支持落地前不要假定可直接替换现有托管方案；迁移过程做双人复核和逐笔对账。
4. **储备证明**：公开 PQ 地址持仓证明；对旧地址的余额做披露和迁移计划。
5. **供应商风险**：HSM/托管商/清算商是否支持 leanSPHINCS/Keccak 验签；不支持就换或加一层自管。
6. **客户沟通**：提前 90/30/7 天公告；明确截止高度、旧地址停用时间、提币限制。
7. **应急**：预留暂停提币/提高确认数的开关；但要有公开触发条件和恢复流程。

### 5.3 节点、验证人与矿工

1. **按公告升级**：P1/P3 前完成二进制替换；不要在主网激活后继续跑旧版本。
2. **测试网演练**：同步、出块、传播、重启、快照恢复；验证满块 PQ 交易的验签耗时与磁盘增长。
3. **验证人密钥迁移**：账户型共识把出块账户换到 PQ 地址（先评审区块签名与矿工交易，1.3 节）；自带验证人密钥的共识按该共识轮换。建议先在测试网/小额观察，再切主网；备份好新密钥。
4. **监控**：区块大小、传播延迟、mempool、验签耗时、磁盘增长；设置 PQ 交易异常告警。
5. **回滚预案**：保留旧二进制和数据库快照；P3 后不轻易回滚，避免双花/分叉。

### 5.4 基金会与核心团队

1. **先审计再主网**：密码学库、协议、钱包、迁移合约、EVM 预编译；公开审计报告。
2. **可复现构建 + 签名发布**：防止供应链攻击；所有公告带 GPG/多签。
3. **漏洞赏金**：覆盖算法实现、地址解析、签名类型绑定、迁移逻辑。
4. **公开测试网 + 迁移演练**：至少两轮，邀请交易所/钱包/dApp 参加。
5. **迁移门户**：官方域名、签名校验、教程、FAQ、状态查询；不要用临时脚本当门户。
6. **快照与对账**：P1/P3 前后做可验证快照；公开 Merkle 根；处理重复计数/合约余额。
7. **法律与合规**：冻结/救援条款先做法律评估；避免“事实没收”叙事；保留人工申诉通道。
8. **沟通**：统一口径，不夸大“量子安全”；明确“已迁移/已登记/未迁移”的区别。

### 5.5 紧急响应

**触发条件**（任一）：

- 可信的、可复现的 CRQC 破解 ECDSA 的证据；
- 链上出现无法解释的旧地址大额转出/签名异常；
- 主流交易所/托管方报告相关安全事件。

**动作**：

1. 发布签名安全公告，给出高度/时间表；
2. 交易所提高确认数、暂停大额提币（custodial 侧）；
3. 按 4.6 协调验证人和节点升级，复核 V1、登记关闭与日落高度的顺序，再按治理流程提前激活 P3，监控分叉；
4. 对已登记地址立即提供迁移指引：自 V1 起即可用当前登记密钥迁移原生币，无需等待 P3 或另开救援窗口（4.5.2）；
5. 如另有获批并已实施的快照或治理救援方案，公布适用范围和入口；未登记地址不能直接使用 `Migrate`。

**不要做**：

- 没有预案就临时冻结全部旧地址；
- 让用户把私钥导入“官方迁移脚本”；
- 在未审计的情况下仓促分叉；
- 用“量子安全”营销掩盖未迁移风险。

---

## 6. 风险与未决问题

### 6.1 技术风险

| 风险 | 影响 | 缓解 |
|---|---|---|
| leanSPHINCS 实现漏洞/侧信道 | 签名被伪造/私钥泄露 | 固定 EthLib 规范、独立实现 KAT/交叉验证、第三方审计；无混合签名 fallback |
| 地址哈希强度不足 | 量子原像/碰撞 | 32 字节哈希 + 域分离 |
| `Ty` 重贴 | 发送方身份错位，可能导致扣款/授权错误 | canonical `Ty` + 签名域绑定 + 白名单 + 逐执行器评审 |
| 签名 7.7 KB（约 109× ECDSA） | 带宽/存储/同步变慢；满块笔数按字节降约 40×、按 maxTxNumber 降约 4× | 费率策略、区块参数调整、批量输出、归档策略 |
| 验签以 Keccak 为主（EVM 约 82K gas） | 满块验签总耗时上升 | 并行验签（现有 worker 池）、实测定容量 |
| 合约/跨链桥不迁移 | 用户资产卡死 | 提前公告、撤资窗口、兑付方案 |
| 旧节点未升级 | 分叉/重放 | 强制升级、分叉检测、交易所协调 |

### 6.2 治理/社会风险

- **日落是否等于没收**：需要明确救援、治理多签、法律意见；否则社区可能分裂。
- **用户惰性**：即使有 2 年窗口，仍会有大量地址不迁移；预登记是降低损失的关键。
- **交易所/托管不配合**：没有他们的支持，主网激活不能定死。
- **“量子安全”营销过度**：哈希地址不是 PQ 签名；必须区分“长期暴露缓解”和“完整 PQ 安全”。

### 6.3 未决问题（需要在 CIP 讨论中定）

1. leanSPHINCS-layered 参数冻结：锁定 EthLib PR #152 的 2^30 配置，还是允许后续参数升级？
2. 已实现 38 B 原始地址的 base58 编码，是否另增 bech32m 展示格式？
3. 日落窗口 24 还是 36 个月？预登记窗口在 Q-day 前多久关闭、由什么信号（威胁情报/治理投票）触发？
4. 治理救援边界：未登记地址、以及被抢登的已登记项，分别接受哪些证明？是否设置上限？
5. 合约资产：只靠 dApp 自迁移，还是提供链级兑付/快照？
6. PQ 交易手续费折扣多少？折扣会不会被刷？
7. 与跨链桥/其他链的互操作：对方不支持 leanSPHINCS 时怎么办？
8. Dilithium 测试网原型是否彻底移除，只保留历史分支/基准数据？
9. 若监管要求 FIPS 205，是否另开 CIP 引入第二算法？本提案默认不引入。
10. ticket 等依赖 ECVRF 的共识：PQ VRF 用哪个方案（哈希签名 + 后处理 / ZK），还是冻结这类共识？
11. para/paracross/rollup 的 BLS 聚合：改逐验证人 PQ 单签，还是做 PQ 聚合？
12. 原生 PQ 地址进 EVM：采用 20 B 映射，还是只允许合约钱包路径？
13. 各目标链的 `maxTxNumber`/`poolCacheSize`/`disableLtBlock` 基线由谁维护、何时冻结？

### 6.4 主网前须单独评审的共识边界

- **历史重放与链 ID**：比较 V1 前后、阶段 A 提前启用和未启用时的历史区块接受结果。交易域绑定的是交易自带的 ChainID；`tx.check` 在 `minfee == 0` 时早于末尾的链 ID 比较返回，须逐入口核实目标链校验，不能把域分离等同于接收链检查。
- **日落适用范围**：逐链确认矿工交易、系统交易、交易组、平行链与独立区块签名的验证路径。交易日落不自动处理块头或插件内部签名；新增例外、改动块头域或收紧旧类型均须单独评审兼容性与分叉高度。
- **迁移权限**：确认是否维持首次登记仅旧钥授权、允许跳号及迁到任意合法 pq-v2 地址的规则；审查自定义 coinExec 写权限、黑名单与冻结资产策略。新公钥持有证明、nonce 重置、代付或扩大资产范围不是现行协议的承诺。

---

## 7. 里程碑（相对时间，不是承诺日期）

| 里程碑 | 内容 | 出口条件 |
|---|---|---|
| M0 | 冻结 CIP-002 范围；确定参数集/地址/签名域 | 社区评论结束；安全评审立项 |
| M1 | leanSPHINCS-layered 插件 + v2 地址 + `Ty` 绑定测试网 | EthLib/SPHINCS- KAT/交叉验证通过；单测/集成通过 |
| M2 | 钱包/CLI/SDK/浏览器/交易所联调 | 2 交易所 + 2 钱包完成 |
| M3 | 第三方审计 + 漏洞赏金 | 无高危未修 |
| M4 | 公开测试网迁移演练 | 10 万地址；30 天无共识故障 |
| M5 | 治理投票 + H0 公告 | 提前 90 天；节点/交易所确认 |
| M6 | P1 主网激活 | 双栈稳定；监控 30 天 |
| M7 | P2 迁移激励与交易所截止 | 迁移率/登记率达标 |
| M8 | P3 旧签名日落（含账户型验证人出块账户迁移/独立验证人密钥轮换） | 救援窗口开启；治理救援就绪 |

---

## 8. 参考资料

**比特币**

- [BIP-360: Pay-to-Merkle-Root (P2MR)](https://github.com/bitcoin/bips/blob/master/bip-0360.mediawiki)
- [BIP-361: Post Quantum Migration and Legacy Signature Sunset](https://github.com/bitcoin/bips/blob/master/bip-0361.mediawiki)

**以太坊**

- [ethereum.org: Post-quantum cryptography on Ethereum](https://ethereum.org/en/roadmap/security/quantum-resistance/)
- [thirdweb: Post-Quantum Ethereum — A Developer's Migration Guide](https://blog.thirdweb.com/post-quantum-ethereum-a-developers-migration-guide/)
- [EIP-8141: Frame Transactions](https://eips.ethereum.org/EIPS/eip-8141)
- [EIP-8141 PR #12616: add leanSPHINCS verifier](https://github.com/ethereum/EIPs/pull/12616)
- [EIP-8450: Post-Quantum Consensus Key Registry](https://eips.ethereum.org/EIPS/eip-8450)
- [EIP-8288: Off-chain aggregation for PQ signatures/proofs](https://eips.ethereum.org/EIPS/eip-8288)
- [ERC-1271: Standard Signature Validation Method for Contracts](https://eips.ethereum.org/EIPS/eip-1271)
- [ERC-8499: Hash-Based Key Derivation from BIP-39](https://eips.ethereum.org/EIPS/eip-8499)

**Chain33**

- [chain33 quantum 分支](https://github.com/andyYuanFZM/chain33/tree/quantum)
- [plugin quantum 分支](https://github.com/andyYuanFZM/plugin/tree/quantum)
- 本仓库相关代码：[`types/tx.go`](../../types/tx.go)、[`types/sign.go`](../../types/sign.go)、[`types/block.go`](../../types/block.go)、[`common/crypto/crypto.go`](../../common/crypto/crypto.go)、[`common/address/driver.go`](../../common/address/driver.go)、[`system/address/btc/address.go`](../../system/address/btc/address.go)

**leanSPHINCS 实现**

- [ethereum/EthLib PR #152: specify leanSPHINCS（2026-11 合并）](https://github.com/ethereum/EthLib/pull/152)
- [ethereum/EthLib PR #5460: remove leanSPHINCS（2026-12，迁往 leanVM）](https://github.com/ethereum/EthLib/pull/5460)
- [leanEthereum/leanVM（leanSPHINCS 聚合 + 多语言 bindings）](https://github.com/leanEthereum/leanVM)
- [nconsigny/SPHINCS-（Solidity EVM verifier，研究原型）](https://github.com/nconsigny/SPHINCS-)
- [leanSphincs-layered 字节级规范](https://github.com/nconsigny/SPHINCS-/blob/main/docs/leanSphincs-layered-keccak.md)
- [BermudaBay/safu（ERC-1271 PQ Safe）](https://github.com/BermudaBay/safu)

**标准与实现库**

- [NIST FIPS 205: Stateless Hash-Based Digital Signature Standard (SLH-DSA)](https://csrc.nist.gov/pubs/fips/205/final)
- [NIST FIPS 204: Module-Lattice-Based Digital Signature Standard (ML-DSA)](https://csrc.nist.gov/pubs/fips/204/final)

---

## 附录 A：术语

| 术语 | 含义 |
|---|---|
| CRQC | Cryptographically Relevant Quantum Computer，能实际破解现行公钥密码的量子计算机 |
| 长期暴露 | 公钥在链上长期可见，攻击者有充足时间反推私钥 |
| 短期暴露 | 公钥只在 mempool/出块窗口短暂可见，攻击者需抢跑 |
| P2MR | Pay-to-Merkle-Root，BIP-360 提出的脚本树输出类型，去掉 key-path |
| SLH-DSA | FIPS 205 标准化的**无状态**哈希签名（SPHINCS+ 的标准化版本）；**本提案未采用** |
| leanSPHINCS | 本提案**唯一采用**的算法：以太坊 Lean Ethereum 的 Keccak-256 变体，7,740 B 签名、32 B 公钥、32 B 种子 |
| leanXMSS | 以太坊 lean 路线中的**有状态**哈希签名，用于共识层替代 BLS |
| leanVM | 以太坊 lean 路线中的最小 zkVM，用于聚合 PQ 签名（Chain33 不需要） |
| AA | Account Abstraction，账户抽象 |
| 预登记 | 旧地址以原有签名绑定一个 PQ 公钥，供日后救援/迁移 |
| 日落 | 旧签名/旧地址的停用时间表 |
| 账户型共识 | 出块签名使用账户签名体系的共识；矿工交易、VRF 与验证人资格须分别确认 |
| 独立验证人密钥共识 | 自带验证人密钥体系的共识（如 Tendermint/ed25519）；按该共识单独轮换 |

## 附录 B：主网前检查清单（可勾选）

- [ ] 复现主线已固定的 EthLib KAT，完成第二独立实现交叉验证与参数冻结
- [ ] 复核 pq-v2 地址的 32 字节哈希 + 算法 ID + checksum 及历史兼容性
- [ ] `Ty` 纳入交易签名域，并由驱动 `SignTyBinder.ValidSignTy(ty)` 强制 canonical 类型（leanSPHINCS 仅 `EncodeSignID(262,5)`）；地址驱动声明 `CryptoID()` 并做地址↔crypto 双向绑定
- [ ] 若账户型共识使用 PQ 密钥签区块，定义独立的区块签名域并完成回归
- [ ] 32 B 种子加密存储/备份/恢复演练通过；核实本地计数、未知历史告警与密钥轮换流程
- [ ] 验签吞吐与满块 PQ 交易实测（容量/出块参数定案）
- [ ] 钱包/CLI/SDK/RPC/浏览器/交易所联调
- [ ] 账户型验证人出块账户迁移 + 独立验证人密钥轮换方案与全周期演练
- [ ] 目标链配置基线确认（`maxTxNumber`/`poolCacheSize`/`disableLtBlock`）
- [ ] ticket 等插件共识的签名/VRF/BLS 迁移方案（4.11.2/4.11.3）
- [ ] PQ 地址 EVM 入口不 panic（映射或隔离，4.11.4）
- [ ] 钱包按签名类型预估费率，PQ 交易能过 checkTx（4.11.5）
- [ ] EVM `PQVERIFY` 预编译（如合约场景需要）
- [ ] 验证三个分叉边界、共享 nonce、原生币迁移、手续费与黑名单；另行批准治理救援和快照方案
- [ ] 第三方密码学/协议审计 + 漏洞赏金
- [ ] 治理提案、激活高度、90 天公告
- [ ] 交易所/托管/做市商/桥的书面确认
