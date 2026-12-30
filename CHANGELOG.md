changelog

# [1.80.0](https://github.com/33cn/chain33/compare/v1.79.0...v1.80.0) (2026-12-30)


### Bug Fixes

* **executor,types:** cover pq migrate on custom coinExec and reject pq before V1 ([9fd8751](https://github.com/33cn/chain33/commit/9fd8751ef8dfdb63b25aefb86093b7b0be04be09))
* **types,dapp,wallet:** address CIP-002 stage B review findings ([1b665e5](https://github.com/33cn/chain33/commit/1b665e5de59135616a668d7969c4b1b2db716963))
* **types,executor:** finish CIP-002 fork review follow-ups ([b23fde6](https://github.com/33cn/chain33/commit/b23fde6aa0103f3614579c5e3e3a05a72a88b3d0))
* **types,wallet,pq:** close account blacklist bypass and review gaps ([e148b95](https://github.com/33cn/chain33/commit/e148b95d2d221caf503eeab463d0675c80d3708b))
* **types:** keep pq in AllowUserExec when ForkQuantumV1 is active ([bb678a7](https://github.com/33cn/chain33/commit/bb678a7488d823546e05640b09c419edb26977bb))


### Features

* **crypto:** add PQVERIFY precompile input verifier ([a98cab4](https://github.com/33cn/chain33/commit/a98cab4e0922870b62ff3bf9fe7e9e880d33805e))
* **types,crypto:** detect quantum-safe signatures by driver capability ([3c16773](https://github.com/33cn/chain33/commit/3c1677304c9050b5c7284cdbe19f2bfc9e6a21c5))
* **types,dapp:** add CIP-002 stage B pq executor and sunset ([3afc2e2](https://github.com/33cn/chain33/commit/3afc2e2f92285e33a0923f874ca90df6baa02810))
* **types:** activate PQ drivers from ForkQuantumV1 ([46f5d57](https://github.com/33cn/chain33/commit/46f5d57f95b93897fbca71e95445e1568de5a814))
* **types:** support pq-v2 32-byte addresses in account blacklist ([5805ef6](https://github.com/33cn/chain33/commit/5805ef6c67cc9945159abb415eaf5780abfe940a))
* **wallet:** persist leanSPHINCS signature usage and warn on rotation ([8243d31](https://github.com/33cn/chain33/commit/8243d314878cc0a2b5525ce2dac03690c71ea5af))

# [1.79.0](https://github.com/33cn/chain33/compare/v1.78.0...v1.79.0) (2026-12-30)


### Bug Fixes

* **cli:** reject address signing for eth raw transactions ([262c40c](https://github.com/33cn/chain33/commit/262c40c1a62c9789791681d8024e2f3d625a289f))


### Features

* **cli:** add send_rpc_addr for local signing and remote broadcast ([0666f69](https://github.com/33cn/chain33/commit/0666f69ff30eabe28183e13ae7872edf0ff06c99))
* **wallet:** support configurable seed bitsize ([75101eb](https://github.com/33cn/chain33/commit/75101eb2d9c07e5a8b32cf89a08a5a878f362a46))

# [1.78.0](https://github.com/33cn/chain33/compare/v1.77.1...v1.78.0) (2026-12-23)


### Bug Fixes

* **blockchain:** address review feedback on the paratx index ([e83ea21](https://github.com/33cn/chain33/commit/e83ea211e093c9624803023cfc06984966592231))
* **blockchain:** guard the whole para tx index save against panics ([cd95bfe](https://github.com/33cn/chain33/commit/cd95bfe182c2c0e1b12bc873d092d52c4864f78e))
* **blockchain:** key the paratx index by the real block height and hash ([c1d1684](https://github.com/33cn/chain33/commit/c1d16849687ba06b23e3c51d9ebcfc84d291ac81))
* **blockchain:** normalize para tx index read errors and cover failure paths ([b35d523](https://github.com/33cn/chain33/commit/b35d5231bbcc2b2cc7ff7eb17cdf2fe3e3150f4d))
* **blockchain:** silence unused builder params in paratx index tests ([e277b42](https://github.com/33cn/chain33/commit/e277b42be5221ffe76d101c1204a221008b439cb))


### Features

* **blockchain:** index para cross txs of a block for commit execution ([1bd6b4c](https://github.com/33cn/chain33/commit/1bd6b4c176f4fee00ceb25480ae014d6c3f90d5e))

## [1.77.1](https://github.com/33cn/chain33/compare/v1.77.0...v1.77.1) (2026-12-22)


### Bug Fixes

* **coverage:** 让 go list 忽略遗留 snowman 依赖错误 ([2104fdb](https://github.com/33cn/chain33/commit/2104fdb1744744fccea047dcfc691a671120d5be))
* **deps:** 对齐 OTLP exporter 到 v1.47.0 ([8b0d822](https://github.com/33cn/chain33/commit/8b0d82224fd4d586e32dabffbfb51f77bf91e07e))

# [1.77.0](https://github.com/33cn/chain33/compare/v1.76.1...v1.77.0) (2026-12-18)


### Bug Fixes

* **crypto,types,wallet:** address CIP-002 review findings ([5530ba7](https://github.com/33cn/chain33/commit/5530ba76500a6f40e132be69c0a4430b625638a6))
* **crypto,types:** hash all leanSPHINCS inputs uniformly ([6faff3a](https://github.com/33cn/chain33/commit/6faff3a6013639437d56bdb51ccafcfc6cadae1f))
* **types,mempool,executor:** harden signature type handling ([742d479](https://github.com/33cn/chain33/commit/742d4794f1a6b7b4176ddfd4981b73711d1d79d8))
* **types,mempool:** select sign type binder by block height ([769585a](https://github.com/33cn/chain33/commit/769585ae62f12a218714ea5ed59b463fc67f9ec6))
* **types,wallet:** enforce PQ activation height and propagate signing errors ([35be41f](https://github.com/33cn/chain33/commit/35be41fa602487afb424b475dda0fe64695aa716))
* **wallet,mempool:** align PQ height checks and harden wallet defaults ([e6af09a](https://github.com/33cn/chain33/commit/e6af09a4dc9aae3497d2396e2e591d908327aea2))
* **wallet:** normalize addresses when checking the derived key ([a75317d](https://github.com/33cn/chain33/commit/a75317dfc4680d90c459284a3dae3301098f55d8))
* **wallet:** preserve address type in private key backups ([d9d409e](https://github.com/33cn/chain33/commit/d9d409e4f48598e97029ddca06a243364d996335))
* **wallet:** reject underfunded single-member group signing ([89ca345](https://github.com/33cn/chain33/commit/89ca345f2ea45359f1cf1bc1b8a08c96145fb9ec))
* **wallet:** validate single-member group fee against actual signature ([04c0af9](https://github.com/33cn/chain33/commit/04c0af98ada619c30b90e9d099d8f56d10588e1f))
* **wallet:** version private key backups for cross-version safety ([9f6ac14](https://github.com/33cn/chain33/commit/9f6ac1476f68c13111bf743157ee73b13979ec61))


### Features

* **address:** add the pq-v2 address format (CIP-002) ([5d768ef](https://github.com/33cn/chain33/commit/5d768ef5a94791920c927fb2ddca05c8ed6a51d0))
* **crypto:** implement leanSPHINCS-layered post-quantum signatures (CIP-002) ([ea59ae6](https://github.com/33cn/chain33/commit/ea59ae6c04bb5fa7edfb60dfbb4d935595d68160)), closes [#152](https://github.com/33cn/chain33/issues/152)
* **types,wallet:** sign PQ transactions over the CIP-002 domain ([0ec6d0a](https://github.com/33cn/chain33/commit/0ec6d0af70387697c2092cfea22d3e03962ea3bc))
* **wallet:** derive PQ seeds with CIP-002 HKDF scheme ([d74a758](https://github.com/33cn/chain33/commit/d74a758e6159be92b94b7a59a7eee1c925f0eef7))


### Reverts

* **executor,types:** drop consensus-side guard and From() rewrite ([84ea7b1](https://github.com/33cn/chain33/commit/84ea7b10e59954e947ec2e8ba3e89bd2ee59a9c8))

## [1.76.1](https://github.com/33cn/chain33/compare/v1.76.0...v1.76.1) (2026-12-17)


### Bug Fixes

* **rpc,wallet:** estimate payer fees at group creation and preserve signed members ([0e9184f](https://github.com/33cn/chain33/commit/0e9184f9303c75b1adc938888f6c28fbafa71927))
* **types,crypto,wallet:** bind signature type to driver and size fees before signing ([a5f35af](https://github.com/33cn/chain33/commit/a5f35af48a71dcc6884c2a158944b9614628ceda))
* **types,wallet,mempool:** address review on PQ fee estimation ([489c239](https://github.com/33cn/chain33/commit/489c239d375858042233c67d9c9e5bcf00155646))
* **types,wallet:** use secure RNG for transaction nonces ([2ff6ef2](https://github.com/33cn/chain33/commit/2ff6ef2352d1c4a8efc059af561c9fbb3455d9d3))
* **types:** estimate unsigned transaction fees with a prefilled public key ([7c2a447](https://github.com/33cn/chain33/commit/7c2a447310dc90ce03094c8280bbc7bf4d90494e))
* **wallet,mempool,types:** charge group head and check group members ([aa2060e](https://github.com/33cn/chain33/commit/aa2060ee500dd5b132d9ecdf5aef19ad18f18714))
* **wallet:** skip balance merges when fees consume the entire balance ([ffa90ed](https://github.com/33cn/chain33/commit/ffa90edc2a2530f3f32557b376be8e69c91fc724))

# [1.76.0](https://github.com/33cn/chain33/compare/v1.75.12...v1.76.0) (2026-12-16)


### Bug Fixes

* **executor:** validate proxy carrier version before unwrapping ([8c866aa](https://github.com/33cn/chain33/commit/8c866aa43158d93d4a2656e6f56c61904dd8d9f4))
* **types:** enforce transaction MaxVersion and expose version in RPC ([1c78b43](https://github.com/33cn/chain33/commit/1c78b435946089ae9a141b07b4da03840aa678b5))
* **types:** reject nonzero versions in ETH transaction envelopes ([1b0d884](https://github.com/33cn/chain33/commit/1b0d884efdacf98f9496f67ea23b9a6f8aebef05))


### Features

* **types:** add transaction version field ([15c8c89](https://github.com/33cn/chain33/commit/15c8c8998fc63e66079bd1a203875ea3313e87b8))

## [1.75.12](https://github.com/33cn/chain33/compare/v1.75.11...v1.75.12) (2026-12-16)


### Bug Fixes

* **executor:** advance the evm nonce of a kept eth transaction that failed to execute ([#1437](https://github.com/33cn/chain33/issues/1437)) ([e9454c3](https://github.com/33cn/chain33/commit/e9454c3da22c154304ddcc4973dacf4d82c95aab))

## [1.75.11](https://github.com/33cn/chain33/compare/v1.75.10...v1.75.11) (2026-12-16)


### Bug Fixes

* **util,mempool:** verify on misaligned mempool replies and rollback re-entry ([221cd45](https://github.com/33cn/chain33/commit/221cd4513168d6c80300c412afe9439e410803b4))
* **util:** only skip signature checks for the identical pooled transaction ([fca5f76](https://github.com/33cn/chain33/commit/fca5f7671d32175a7b097734456cd0815343fee8))

## [1.75.10](https://github.com/33cn/chain33/compare/v1.75.9...v1.75.10) (2026-12-16)


### Bug Fixes

* **ethrpc:** align eth_sign V encoding and harden Sign input handling ([1e33047](https://github.com/33cn/chain33/commit/1e33047fb452fb984c83716d0c6f04890dfd93a1))
* **ethrpc:** format personal_sign messages from raw bytes ([0776c79](https://github.com/33cn/chain33/commit/0776c790ff69e8f2482c23b2ea04b3945429a325))
* **ethrpc:** sign eth_sign messages with the EIP-191 prefix ([b767465](https://github.com/33cn/chain33/commit/b76746513f5c3ac5874134f3787cc9998fed2f8f))

## [1.75.9](https://github.com/33cn/chain33/compare/v1.75.8...v1.75.9) (2026-12-11)


### Bug Fixes

* **executor:** clear pending LocalDB writes on rollback ([8bd41ba](https://github.com/33cn/chain33/commit/8bd41ba335bb05df12c6237f97d570b3b8227f3b))
* **executor:** discard rolled-back LocalDB writes ([eb96ad2](https://github.com/33cn/chain33/commit/eb96ad2c02894c7024f1b9d5ff48276a53c99c8d))
* **executor:** preserve pending writes across rollback ([62b1df5](https://github.com/33cn/chain33/commit/62b1df5d387e3e99372150f2f8b84cff1be6f3cf))

## [1.75.8](https://github.com/33cn/chain33/compare/v1.75.7...v1.75.8) (2026-12-11)


### Bug Fixes

* **lint:** make the lint gate effective on Go 1.23 ([#1434](https://github.com/33cn/chain33/issues/1434)) ([b7714c2](https://github.com/33cn/chain33/commit/b7714c2737924a197b0d0c9d999892ec430a9190))

## [1.75.7](https://github.com/33cn/chain33/compare/v1.75.6...v1.75.7) (2026-12-09)


### Bug Fixes

* **types,mempool,executor:** harden signature type handling ([#1430](https://github.com/33cn/chain33/issues/1430)) ([c194e91](https://github.com/33cn/chain33/commit/c194e91e182124a7eda2bac25c019ec70d7a6de2))

## [1.75.6](https://github.com/33cn/chain33/compare/v1.75.5...v1.75.6) (2026-12-08)


### Bug Fixes

* **cggmp:** only evict expired pending buffers, never a fresh one ([59843dd](https://github.com/33cn/chain33/commit/59843ddedbf75df19b845fb74b891da0761984e0))
* **tss:** bound the pending-session buffer with a TTL and oldest-first eviction ([3f6a7d0](https://github.com/33cn/chain33/commit/3f6a7d0abae65f1081699e8f5ffb7adac1600066))

## [1.75.5](https://github.com/33cn/chain33/compare/v1.75.4...v1.75.5) (2026-11-30)


### Bug Fixes

* **p2p:** address the review notes on the dial classification ([a09e81f](https://github.com/33cn/chain33/commit/a09e81f0ac4d476526e07d68d667ac6371cd2d8c))
* **p2p:** judge a dial permanent only when every address failed permanently ([4867dbf](https://github.com/33cn/chain33/commit/4867dbfb810789168c81dc4ab66e680a9758914f))
* **p2p:** let the address verdicts decide, not the aggregate cause ([7aac412](https://github.com/33cn/chain33/commit/7aac41223e05a7603d2202d4dee6d9ab86b34643))

## [1.75.4](https://github.com/33cn/chain33/compare/v1.75.3...v1.75.4) (2026-11-27)


### Bug Fixes

* **ethrpc:** return empty input for plain coin transfers ([8f3982d](https://github.com/33cn/chain33/commit/8f3982d6fa8d20e6e70c4569b6b2fad7e3502694)), closes [#1424](https://github.com/33cn/chain33/issues/1424)

## [1.75.3](https://github.com/33cn/chain33/compare/v1.75.2...v1.75.3) (2026-11-17)


### Bug Fixes

* **executor:** keep the bookkeeping for a carrier whose inner execution failed ([a205394](https://github.com/33cn/chain33/commit/a2053948b13c8ffd1cd01af136a36cb23bebccff))
* **executor:** run proxy carrier bookkeeping only after a successful execution ([2127cab](https://github.com/33cn/chain33/commit/2127cab1c9c3dbf68d2b378ba5f6a75ea983a83e))

## [1.75.2](https://github.com/33cn/chain33/compare/v1.75.1...v1.75.2) (2026-11-17)


### Bug Fixes

* **p2p:** blacklist before closing rejected peer ([7ca085d](https://github.com/33cn/chain33/commit/7ca085d92d2ba73c9b85556b5039d175760d9ed5))
* **p2p:** pin peer info to authenticated pid and handle peer errors ([9ff7a82](https://github.com/33cn/chain33/commit/9ff7a8262d3a8b69a9c7ebecdaea88d4abe1aeab))
* **p2p:** use authenticated peer ID for blacklist and bound shard-peers count ([29635b2](https://github.com/33cn/chain33/commit/29635b27c2080f56a4d783cbd89c123c79d0a573))
* **p2p:** use String instead of removed peer.ID.Pretty ([c827fa0](https://github.com/33cn/chain33/commit/c827fa027e399da6a9261114433d68db28fac070))

## [1.75.1](https://github.com/33cn/chain33/compare/v1.75.0...v1.75.1) (2026-11-16)


### Bug Fixes

* **rpc:** harden wallet group signing and gRPC panic recovery ([4f7f868](https://github.com/33cn/chain33/commit/4f7f8683e2f7c47ccadb64e47c1baa20425ed22e)), closes [hi#bit](https://github.com/hi/issues/bit)
* **rpc:** reject out-of-range signature/tx-group input before indexing ([9789e6d](https://github.com/33cn/chain33/commit/9789e6d395eede8d178b7a72effa3abf454ab993))
* **rpc:** reject tx groups with fewer than two members ([82eba94](https://github.com/33cn/chain33/commit/82eba940245993cfda3b38f96fadad4dc1c04c88))
* **rpc:** report oversized JSON-RPC bodies explicitly ([af4b351](https://github.com/33cn/chain33/commit/af4b351bfabf77bc35c0f1eb84a3d851226bf1ad))

# [1.75.0](https://github.com/33cn/chain33/compare/v1.74.0...v1.75.0) (2026-11-16)


### Bug Fixes

* **cggmp:** give the refresh phase its own default timeout ([98aaa4f](https://github.com/33cn/chain33/commit/98aaa4f668fc6140286b0fca041c8beddbe3df94))
* **cggmp:** harden the ppk exchange and validate phase key material ([c50e1ec](https://github.com/33cn/chain33/commit/c50e1ec71b00d80e7157841baae9cf58f6b27435))
* **p2p:** make NAT port mapping optional and stop retrying permanent dial errors ([d6f0b56](https://github.com/33cn/chain33/commit/d6f0b5660a5cfc429f72f246771c653612a5a0e2))
* **p2p:** retry LAN peer dials that fail on simultaneous connect ([c4a8782](https://github.com/33cn/chain33/commit/c4a878230a49a41b972e231580332c38ac23e97f))
* **tss:** authenticate tss message senders by their transport peer id ([626135e](https://github.com/33cn/chain33/commit/626135e9520f9eb1cc40f8414a50053cf210d372))
* **tss:** close the CGGMP identity, timeout and signer-selection gaps ([c966c8e](https://github.com/33cn/chain33/commit/c966c8e465a4d81a8c247aa44b2520139fa99d28))
* **tss:** close the ppk retry hole and harden the cggmp entry points ([b37bc08](https://github.com/33cn/chain33/commit/b37bc08d2dd48378ea5019dba05dd6cd4f978244))
* **tss:** finish the CGGMP review follow-ups ([decd1a4](https://github.com/33cn/chain33/commit/decd1a45e1013c3127fd6f5cdc779bca9d9a0121))
* **tss:** harden CGGMP session entry points and message dispatch ([7dfe8a0](https://github.com/33cn/chain33/commit/7dfe8a0f3f8caf1acaedda8d94a906bee357c1ce))
* **tss:** reject the boundary rank that alice's EnsureRank rejects ([bd40ea6](https://github.com/33cn/chain33/commit/bd40ea6d4bdfdc1804ad2f8db308cafb1985cc95))
* **tss:** tag ppk messages with their DKG round and pin session serialisation ([222c62d](https://github.com/33cn/chain33/commit/222c62dda1b62c833ed4a778d6016ce4c1887db7))
* **tss:** 让失败的 cggmp/gg18 会话可被同名重新注册 ([57b0183](https://github.com/33cn/chain33/commit/57b0183d098dff8b3cacf45e579a0ecfc7e98feb))


### Features

* **tss:** add CGGMP subprotocol wrapper via getamis/alice ([ad7069d](https://github.com/33cn/chain33/commit/ad7069d6a1f1e5f482a4fcced9d5fac1cc4c64b3))
* **tss:** allow CGGMP key refresh to run more than once ([a63ab91](https://github.com/33cn/chain33/commit/a63ab91db1ae6e07efa820bdbd9bc0888e012e63))

# [1.74.0](https://github.com/33cn/chain33/compare/v1.73.1...v1.74.0) (2026-11-13)


### Bug Fixes

* **executor:** close the eth envelope follow-ups ([7fd8afa](https://github.com/33cn/chain33/commit/7fd8afa7d8bc106064837ec9d7855ae06aaa795d))
* **executor:** keep the pre-fee nonce gate off proxy carriers ([a51084b](https://github.com/33cn/chain33/commit/a51084b2d8e1eb54f1b80d256a1e5676c0a0b88c))
* **types,executor:** scope the pre-fee nonce gate to eth envelopes ([1d6daaf](https://github.com/33cn/chain33/commit/1d6daafef36b199d297bfaee02f82c20bc0af312))


### Features

* **fork:** gate the envelope follow-ups behind ForkEthSignEnvelopeV2 ([d2fb1df](https://github.com/33cn/chain33/commit/d2fb1dfaa1ea34685cdccce54222a4092d491bc9))

## [1.73.1](https://github.com/33cn/chain33/compare/v1.73.0...v1.73.1) (2026-11-04)


### Bug Fixes

* **executor:** check the envelope of a proxy carrier before unpacking it ([986851b](https://github.com/33cn/chain33/commit/986851b49f3802675f0291ae6ec03c98f0110c7e))
* **executor:** reject the block on a para chain when a proxy carrier is rewritten ([cda16d9](https://github.com/33cn/chain33/commit/cda16d916b3976475dcd193013bcfb567190e56f))

# [1.73.0](https://github.com/33cn/chain33/compare/v1.72.7...v1.73.0) (2026-11-04)


### Bug Fixes

* **crypto:** bind the eth signature to the chain33 envelope ([3c07a88](https://github.com/33cn/chain33/commit/3c07a88712a3b30bfb6620654e4242bc8fe38a7f))
* **crypto:** gate the eth envelope check behind a system fork ([9f5c055](https://github.com/33cn/chain33/commit/9f5c055ab0506d25bcdcfbc97806ad270961da37))
* **crypto:** keep the eth sub config when it cannot be parsed ([5368907](https://github.com/33cn/chain33/commit/5368907c0821d70a3b20568a04dc5d4d9cfa2f03))
* **crypto:** keep the pre-fork envelope checks and pin the signature type ([3b0b712](https://github.com/33cn/chain33/commit/3b0b7128e1df6570085e0205dbbec6705d558729))
* **crypto:** pin the eth-signed chain33 envelope against rewriting ([456f0e7](https://github.com/33cn/chain33/commit/456f0e7a94bc2f4cdf954d68b2bcdbd1915b4fcd))
* **crypto:** verify the eth-signed chain33 envelope by rebuilding it ([fadabfd](https://github.com/33cn/chain33/commit/fadabfd350a7958fe2c91abab0cd85c8230504bc))
* **mempool:** limit the group eth nonce check to embedded eth carriers ([c3d84eb](https://github.com/33cn/chain33/commit/c3d84eba8e2cb53dcc155ecc68f9ed5c0ba1e7ea))


### Features

* **executor:** let StateDB undo a write in the current transaction ([0ba08b7](https://github.com/33cn/chain33/commit/0ba08b76ebafc3acc8b2ca01bde6cc2c19082ace))

## [1.72.7](https://github.com/33cn/chain33/compare/v1.72.6...v1.72.7) (2026-10-16)


### Bug Fixes

* **p2p:** keep the established dht identity instead of replacing it at runtime ([4200e0f](https://github.com/33cn/chain33/commit/4200e0fe91afe3903e47de1ed3e04300ef3518be))

## [1.72.6](https://github.com/33cn/chain33/compare/v1.72.5...v1.72.6) (2026-10-16)


### Bug Fixes

* **dapp:** only allow genesis actions at height 0 ([c0735bd](https://github.com/33cn/chain33/commit/c0735bd7cfb8e27aa15bb47a447b664f7ba41770))

## [1.72.5](https://github.com/33cn/chain33/compare/v1.72.4...v1.72.5) (2026-10-08)


### Bug Fixes

* **address:** reject the 25-byte checksum error below the base58 fork ([e310d62](https://github.com/33cn/chain33/commit/e310d629e3e668f071b3f9eba50a998dadca8842))

## [1.72.4](https://github.com/33cn/chain33/compare/v1.72.3...v1.72.4) (2026-10-01)


### Bug Fixes

* **blockchain:** bound the rollback floor by the archiver's frontier ([4d4e8c1](https://github.com/33cn/chain33/commit/4d4e8c1a4e807ff3e7d5409d00218764cb9bebc8))
* **blockchain:** refuse a rollback target below the archived block bodies ([969d118](https://github.com/33cn/chain33/commit/969d1189af70cbf37875499f24d31c42a5695c76))
* **blockchain:** refuse targets the node could not start from ([ad4f533](https://github.com/33cn/chain33/commit/ad4f533092686faf1dc48a32a14699aa6e97d3fc))

## [1.72.3](https://github.com/33cn/chain33/compare/v1.72.2...v1.72.3) (2026-09-30)


### Bug Fixes

* **account:** keep GenesisInit's amount bound where its callers already were ([ce95afe](https://github.com/33cn/chain33/commit/ce95afe12c81b4eea24e0f5657544f4cf61ce13f))
* **address:** key the address cache by the enabled drivers ([9f230f1](https://github.com/33cn/chain33/commit/9f230f1e9ca946aa97954cc5b4843a2edf66cb90))
* **address:** return the first driver's error deterministically ([eecef34](https://github.com/33cn/chain33/commit/eecef340d7fba123f7278f0559d3c11ebaf5ab0a))
* **address:** tolerate the legacy checksum error below the base58 fork ([5663043](https://github.com/33cn/chain33/commit/566304371a51cf71434b27b43531333e37fedc41))
* **executor:** apply the fork-gated address check at exec time ([a9a8c7a](https://github.com/33cn/chain33/commit/a9a8c7ad73648c5b8fa834ce2dc807a3904ca40f))


### Performance Improvements

* **address:** keep the driver walk and its cache entry allocation-free ([ef1a143](https://github.com/33cn/chain33/commit/ef1a143df2c2cd63454775b6a7bf6e11d168de44))


### Reverts

* **executor:** drop the exec-time address check ([5319122](https://github.com/33cn/chain33/commit/53191224e3ab6cbdab6e58df59d525f20299eaf0))

## [1.72.2](https://github.com/33cn/chain33/compare/v1.72.1...v1.72.2) (2026-09-23)


### Bug Fixes

* **db:** cap the leveldb write buffer instead of deriving it from dbCache ([9fa5aa0](https://github.com/33cn/chain33/commit/9fa5aa01a3b34d8ef80a2d805652d7c59cc9bb4a))
* **db:** resolve the per-level file count keys in Stats() ([65b08e2](https://github.com/33cn/chain33/commit/65b08e296d8f92bb1614369d33ad6f9de7bb9d28))
* **deps:** bump goleveldb past the MANIFEST rotation table-file leak ([4b42656](https://github.com/33cn/chain33/commit/4b426566b8daf262c71094b6d924d79c45e0830b)), closes [#380](https://github.com/33cn/chain33/issues/380) [#1396](https://github.com/33cn/chain33/issues/1396)

## [1.72.1](https://github.com/33cn/chain33/compare/v1.72.0...v1.72.1) (2026-09-23)


### Bug Fixes

* accept a higher minor version in p2p verLimit ([bd667ed](https://github.com/33cn/chain33/commit/bd667edc3accaaf6235f0c10b0ac4e77af44e0bc))
* assert the airdrop span reaches AirDropMaxIndex ([d2a16d3](https://github.com/33cn/chain33/commit/d2a16d33bf87b4917c8f8168f1fd8ed5261330e7))
* give GG18 test nodes distinct wallet seeds ([b890d1d](https://github.com/33cn/chain33/commit/b890d1d3837aa6284e0d1b9e4b7340b12f81946a))
* keep airdrop index inside the valid wallet range ([ec54763](https://github.com/33cn/chain33/commit/ec5476309f32c417dab534e693c6015167c5b253))
* keep airdrop peer ids unique across processes ([53d304e](https://github.com/33cn/chain33/commit/53d304ea891f55c7882502e582f6304a7d16fe9b))
* keep same-second airdrop indexes distinct and in range ([563e80d](https://github.com/33cn/chain33/commit/563e80d77da5823529e07d93b81f7cdb6f08c362))
* reject unparsable versions in p2p verLimit ([8448762](https://github.com/33cn/chain33/commit/8448762414feef8e872c8f0c5cead6d6dee22846))

# [1.72.0](https://github.com/33cn/chain33/compare/v1.71.0...v1.72.0) (2026-09-17)


### Features

* register ForkAccountBlacklistV2 as a closed system fork ([296f2d3](https://github.com/33cn/chain33/commit/296f2d312b8e42f9fe4b8965ebce19b437b1f112))

# [1.71.0](https://github.com/33cn/chain33/compare/v1.70.0...v1.71.0) (2026-09-11)


### Features

* migrate account blacklist to mver multi-version config ([45b6780](https://github.com/33cn/chain33/commit/45b6780e7a10395733611bd46f2527a7a683c0ad))
* warn when blacklist base section is used without fork gating ([b944c19](https://github.com/33cn/chain33/commit/b944c199179e31c07da18defa956f1b88d7daaaa))

# [1.70.0](https://github.com/33cn/chain33/compare/v1.69.0...v1.70.0) (2026-09-02)


### Bug Fixes

* **account:** add safeAdd overflow protection to exec account balance additions ([9119063](https://github.com/33cn/chain33/commit/91190630427a99113dd907ea824211da36d4169a))
* **account:** reject non-positive amount in GenesisInit ([76a6573](https://github.com/33cn/chain33/commit/76a65737da7528d004931e034731d36ec0aa33a6))
* **account:** reject self-transfer across eth address case variants in ExecTransfer ([f777ab9](https://github.com/33cn/chain33/commit/f777ab9c35740d94998ca31fd133ab1467d7547e))
* **account:** reject self-transfer across eth address case variants in ExecTransferFrozen ([6ea076f](https://github.com/33cn/chain33/commit/6ea076fd1cdd9bea01bf72b75b792a04f7e45275))
* **account:** stop sharing key buffer in accountReadKey ([85c65a9](https://github.com/33cn/chain33/commit/85c65a96ba7b0d995b27926fa0a3a62fc5947b19))
* add integration build tag to testnode tests, fix IsRecordFaultErr test ([a6b998f](https://github.com/33cn/chain33/commit/a6b998f37f8852918342c5436fc6e36769ab1cd8))
* address 20 bugs from codebase review (security, correctness, stability) ([7198f44](https://github.com/33cn/chain33/commit/7198f44b3a32a67e5170fde126cd1bda6c42a376))
* address check_fmt gosec and goimports failures ([23342cd](https://github.com/33cn/chain33/commit/23342cdf2b2b270df27d4d84af43c900d0ab2fa8)), closes [#nosec](https://github.com/33cn/chain33/issues/nosec)
* address CI fmt/vet failures ([bb3fb41](https://github.com/33cn/chain33/commit/bb3fb418d4f8cb66d73c7840928481014249f2f7))
* CBC 随机 IV 后修正下游消费者与测试 ([b707573](https://github.com/33cn/chain33/commit/b70757355f324d77bcc0f745769ebe36a06e7dbd))
* **ci:** exclude gg18 integration test from coverage to stop flaky timeouts ([337a855](https://github.com/33cn/chain33/commit/337a855bd25b0596ee9bd6140dca6cbdfd84f2ac)), closes [#1378](https://github.com/33cn/chain33/issues/1378)
* **ci:** switch semantic-release preset from jshint to angular ([a22cff9](https://github.com/33cn/chain33/commit/a22cff9b6d9ff82ce50f1a96de9348cb7bd7e4b1))
* **ci:** use admin GH_TOKEN to bypass protected branch ([2d8612f](https://github.com/33cn/chain33/commit/2d8612fdefc8d2ae67a6571dc13214d8f6b566d9))
* **ci:** use built-in GITHUB_TOKEN for semantic-release ([95adb16](https://github.com/33cn/chain33/commit/95adb16c9fea16a752db4c93cc8d0723853e3ece))
* **cli:** exit non-zero on RPC failure so scripts can detect errors ([250680c](https://github.com/33cn/chain33/commit/250680cf563bcccc44244127b4c59163aa69e8f6))
* **coins:** add missing ExecDelLocal_Genesis to rollback genesis receiver stats ([aab7c97](https://github.com/33cn/chain33/commit/aab7c9738f7922022318387647d8a6a162c48152))
* **coins:** reject non-positive amount in genesis tx at executor entry ([8121769](https://github.com/33cn/chain33/commit/812176982f0834e5b5d03e210febc4110a4ea6dc))
* drop toolchain directive that breaks lint job ([62c9a20](https://github.com/33cn/chain33/commit/62c9a200c129d41483c27536ff6f6b90260b6e26))
* **ethrpc:** add address field to support fetching logs from called contracts ([#1344](https://github.com/33cn/chain33/issues/1344)) ([2a05aa3](https://github.com/33cn/chain33/commit/2a05aa3e0b57c677b4a0cc013d975a0a3393c664))
* **ethrpc:** add fallback address for evm logs ([f6402bc](https://github.com/33cn/chain33/commit/f6402bc6ffd6da085008b07f4cabc0e7158378a9))
* **ethrpc:** backfill historical logs with missing address field ([404c9d7](https://github.com/33cn/chain33/commit/404c9d75d3849b6c895d1b8b7e8ec1177535b031))
* **ethrpc:** checkIPWhitelist treat '*' as allow-all, consistent with InitIPWhitelist ([528b6ef](https://github.com/33cn/chain33/commit/528b6ef7df0463074903ceadd14563e40d5aeb61))
* **ethrpc:** guard nil deref and empty-slice index in eth handlers ([95622fd](https://github.com/33cn/chain33/commit/95622fd12d1aa5c6c5fe969034b63e87c7acca4c))
* **ethrpc:** prevent uint64→int64 overflow in AssembleChain33Tx ([cbeb5f8](https://github.com/33cn/chain33/commit/cbeb5f831d2be72bb22d7b08de76263cb6a556c9))
* **ethrpc:** reject value overflowing uint64 in EstimateGas ([16f95ae](https://github.com/33cn/chain33/commit/16f95ae8cbb33d4e26cfe17dd393acb775b58fec))
* ForkParaFee default to MaxHeight to avoid breaking para consensus ([ac7af31](https://github.com/33cn/chain33/commit/ac7af31a9c610c79629ff74adfbe455d5222ea6d))
* gofmt formatting for p2p, rpc, and gg18 test files ([3e52242](https://github.com/33cn/chain33/commit/3e5224299cccba7e324e2ed0273f762d0122648a))
* gofmt formatting for types/evm_event.pb.go comment spacing ([4926ac0](https://github.com/33cn/chain33/commit/4926ac035f75b9f973c3f68a495cf1deb355c8ee))
* gofmt whitespace formatting ([3862ddd](https://github.com/33cn/chain33/commit/3862ddd4c900ebaacad5fdf4072e203cb94ecfb4))
* increase TSS integration test timeout for CI ([b6b4a46](https://github.com/33cn/chain33/commit/b6b4a46e43c1d33ccaa3b8bc5af9cf3c2f81a993))
* make gg18 integration test deterministic, remove flaky timeout ([aaf65cf](https://github.com/33cn/chain33/commit/aaf65cf7db85d600a9bc0a05700f303c8f46a1c8)), closes [#1361](https://github.com/33cn/chain33/issues/1361)
* make TestConnManager deterministic, poll for routing-table convergence ([f2b22f7](https://github.com/33cn/chain33/commit/f2b22f7a409766f864cc97ad286fdd36e5fa232c))
* make TimeCache.Has() and List() respect expiration time ([d22471f](https://github.com/33cn/chain33/commit/d22471f44f16e3e230be0d06ee27cf8cf9eb3dad))
* **p2p/dht:** move taskGroup.Add out of goroutines to fix data race ([90e3844](https://github.com/33cn/chain33/commit/90e3844434c27e06d50fdb5030ac2c03ec5e8431))
* **queue:** ensure proper channel closure by associating done channels with subscriptions ([3df23fc](https://github.com/33cn/chain33/commit/3df23fcadcc8f2fb996a1a2d9283d23653da7637))
* **queue:** prevent deadlock and improve channel closing in queue management ([c529bfe](https://github.com/33cn/chain33/commit/c529bfe41fd6f91e900bfa0bc9319cc8600bcd0e))
* read task fields to satisfy structcheck ([9eabcd5](https://github.com/33cn/chain33/commit/9eabcd5d79c8dbfe4a0ab79993406e02f40a64f5))
* remove flaky TestWaitGroupAdd_AfterGoroutine_Race ([5d04a19](https://github.com/33cn/chain33/commit/5d04a191ecac193f2aecc17800e7b01c1d2f7b44))
* replace broken codecov with shields.io badge, remove codecov CI step ([1d3ff58](https://github.com/33cn/chain33/commit/1d3ff58fe6a189067e64872f059e7f22b86dc4f9))
* TestConnManager re-adds peer each poll to beat DHT eviction ([40a62e4](https://github.com/33cn/chain33/commit/40a62e4b16bcb22a0822dfd3e07131e93aafcd3d))
* **tss:** handle nil configuration for TSS service initialization ([9e2053c](https://github.com/33cn/chain33/commit/9e2053c4be8a5b8fda7c6fe841b3692f3f5ad0b6))
* **types:** close chainID replay loopholes on txgroup and zero-minfee paths ([dc480c0](https://github.com/33cn/chain33/commit/dc480c01005082413dcd76e8d67306035476e10a))
* **wallet:** CBCDecrypterPrivkey support 64-byte ed25519 keys with random IV ([7986213](https://github.com/33cn/chain33/commit/79862130543d4765432d7cea7169b375d8b6afe3))
* **wallet:** derive encryption key via pbkdf2 instead of raw password ([98ac33e](https://github.com/33cn/chain33/commit/98ac33ee5da0f23157e134bd25fc6f4e7fe5a7c0))


### Features

* add [blacklist] toml config for account blacklist ([3f8f145](https://github.com/33cn/chain33/commit/3f8f145b215ecc1c67b0eda8a5c37aceb9ea9187))
* add account k2addr CLI command ([2e58d0b](https://github.com/33cn/chain33/commit/2e58d0bb5a54799dd8ad97e25d718a71c19e75d0))
* add Chain33Config.SetFork for programmatic system fork override ([1edb5ac](https://github.com/33cn/chain33/commit/1edb5ac8d4fd34aaa9a5a7887b4d90468dd6dc22))
* add consensus-level account blacklist to block attacker addresses ([aa71469](https://github.com/33cn/chain33/commit/aa71469c0974ea20d69dc01396d7b46d50d3ed40))
* TSS threshold signing (GG18) and DHT integration ([#1341](https://github.com/33cn/chain33/issues/1341)) ([3086d49](https://github.com/33cn/chain33/commit/3086d49f35ec5189f8b948d61240249c9be3cc1c))


### Reverts

* Revert "fix: ForkParaFee default to MaxHeight to avoid breaking para consensus" ([b38fbb3](https://github.com/33cn/chain33/commit/b38fbb311a320c064d4da3eb23e6739b6b0ad2b9))

<a name="1.69.0"></a>
# [1.69.0](https://github.com/33cn/chain33/compare/v1.68.2...v1.69.0) (2024-05-31)


### Features

* import avalanche snowman engine ([25b1b0c](https://github.com/33cn/chain33/commit/25b1b0c))

<a name="1.68.2"></a>
## [1.68.2](https://github.com/33cn/chain33/compare/v1.68.1...v1.68.2) (2024-04-12)


### Bug Fixes

* add format eth address fork ([ee8af86](https://github.com/33cn/chain33/commit/ee8af86))

<a name="1.68.1"></a>
## [1.68.1](https://github.com/33cn/chain33/compare/v1.68.0...v1.68.1) (2023-09-12)


### Bug Fixes

* update go-libp2p dependency to v0.23.4 ([88be560](https://github.com/33cn/chain33/commit/88be560))

<a name="1.68.0"></a>
# [1.68.0](https://github.com/33cn/chain33/compare/v1.67.5...v1.68.0) (2023-02-17)


### Features

* add state committer interface in consensus module(#1268) ([8d907b2](https://github.com/33cn/chain33/commit/8d907b2)), closes [#1268](https://github.com/33cn/chain33/issues/1268)

<a name="1.67.5"></a>
## [1.67.5](https://github.com/33cn/chain33/compare/v1.67.4...v1.67.5) (2022-12-15)


### Bug Fixes

* fix issue #1279 ([f76cfda](https://github.com/33cn/chain33/commit/f76cfda)), closes [#1279](https://github.com/33cn/chain33/issues/1279)

<a name="1.67.4"></a>
## [1.67.4](https://github.com/33cn/chain33/compare/v1.67.3...v1.67.4) (2022-10-11)


### Bug Fixes

* update wallet recover script doc ([ee44bf0](https://github.com/33cn/chain33/commit/ee44bf0))

<a name="1.67.3"></a>
## [1.67.3](https://github.com/33cn/chain33/compare/v1.67.2...v1.67.3) (2022-05-27)


### Bug Fixes

* add address key format fork ([3a3af20](https://github.com/33cn/chain33/commit/3a3af20))

<a name="1.67.2"></a>
## [1.67.2](https://github.com/33cn/chain33/compare/v1.67.1...v1.67.2) (2022-04-18)


### Bug Fixes

* add fork chain detection(#1236) ([192058e](https://github.com/33cn/chain33/commit/192058e)), closes [#1236](https://github.com/33cn/chain33/issues/1236)

<a name="1.67.1"></a>
## [1.67.1](https://github.com/33cn/chain33/compare/v1.67.0...v1.67.1) (2022-03-28)


### Bug Fixes

* fix 32 bit machine build ([a494d18](https://github.com/33cn/chain33/commit/a494d18))
* update patch version ([c0c2d0b](https://github.com/33cn/chain33/commit/c0c2d0b))

<a name="1.67.0"></a>
# [1.67.0](https://github.com/33cn/chain33/compare/v1.66.5...v1.67.0) (2022-03-21)


### Features

* add multiple address format support(#1181) ([659f342](https://github.com/33cn/chain33/commit/659f342)), closes [#1181](https://github.com/33cn/chain33/issues/1181)

<a name="1.66.5"></a>
## [1.66.5](https://github.com/33cn/chain33/compare/v1.66.4...v1.66.5) (2022-02-18)


### Bug Fixes

* fix reset transaction ([96eccb0](https://github.com/33cn/chain33/commit/96eccb0))

<a name="1.66.4"></a>
## [1.66.4](https://github.com/33cn/chain33/compare/v1.66.3...v1.66.4) (2022-01-19)


### Bug Fixes

* fix merge iterator reverse list(#1211) ([fd5b2dd](https://github.com/33cn/chain33/commit/fd5b2dd)), closes [#1211](https://github.com/33cn/chain33/issues/1211)





## [1.66.4](https://github.com/33cn/chain33/compare/v1.66.3...v1.66.4) (2022-01-19)

<a name="1.66.3"></a>
## [1.66.3](https://github.com/33cn/chain33/compare/v1.66.2...v1.66.3) (2022-01-14)


### Bug Fixes

* fix list table primary key(#1203) ([b82008a](https://github.com/33cn/chain33/commit/b82008a)), closes [#1203](https://github.com/33cn/chain33/issues/1203)





## [1.66.3](https://github.com/33cn/chain33/compare/v1.66.2...v1.66.3) (2022-01-14)

<a name="1.66.2"></a>
## [1.66.2](https://github.com/33cn/chain33/compare/v1.66.1...v1.66.2) (2022-01-10)


### Bug Fixes

* fix localdb and statedb del key ([087cdaa](https://github.com/33cn/chain33/commit/087cdaa))





## [1.66.2](https://github.com/33cn/chain33/compare/v1.66.1...v1.66.2) (2022-01-10)

<a name="1.66.1"></a>
## [1.66.1](https://github.com/33cn/chain33/compare/v1.66.0...v1.66.1) (2021-12-28)


### Bug Fixes

* close a closed queue ([971ba67](https://github.com/33cn/chain33/commit/971ba67))





## [1.66.1](https://github.com/33cn/chain33/compare/v1.66.0...v1.66.1) (2021-12-28)

<a name="1.66.0"></a>
# [1.66.0](https://github.com/33cn/chain33/compare/v1.65.5...v1.66.0) (2021-12-28)


### Features

* release 1.66.0 ([edefa66](https://github.com/33cn/chain33/commit/edefa66))





# [1.66.0](https://github.com/33cn/chain33/compare/v1.65.5...v1.66.0) (2021-12-28)


### Performance Improvements

* update key generator ([5c5d864](https://github.com/33cn/chain33/commit/5c5d86450bafd3edcad471591e11afead7fad0fe))

## [1.65.5](https://github.com/33cn/chain33/compare/v1.65.4...v1.65.5) (2021-10-19)


### Bug Fixes

* Adjust github action ([9246b83](https://github.com/33cn/chain33/commit/9246b830a84d9a52ae140d09754ed71291c81548))

## [1.65.4](https://github.com/33cn/chain33/compare/v1.65.3...v1.65.4) (2021-10-15)


### Bug Fixes

* **doc:** release 1.65.4 ([4f53148](https://github.com/33cn/chain33/commit/4f531488049a79640121ba5d950166939dedaebd))

# [1.66.0](https://github.com/33cn/chain33/compare/v1.65.2...v1.66.0) (2021-10-15)


### Bug Fixes

* 🐛version control: Add github action for auto publish release and tag version ([22642e1](https://github.com/33cn/chain33/commit/22642e187aecaa21d5904c5d82e459fc6a0f72c4))
* **chain:** add ticker stop method ([aac09d4](https://github.com/33cn/chain33/commit/aac09d45e0ee64f77e81cc36da569444da511ccd))
* chunk key when delete ([f559759](https://github.com/33cn/chain33/commit/f5597596f5f20e02c29eb699d3cefa53cd42b95b))
* chunkStatusCacheMutex unlock bug ([cd7bdc8](https://github.com/33cn/chain33/commit/cd7bdc8111538c4ac1926f54ce85f78071624fe5))
* close pubsub ([aca60b8](https://github.com/33cn/chain33/commit/aca60b86d6e5d8b613d10e15f20181e3b445c2eb))
* close stream without delay after reading ([678ff0a](https://github.com/33cn/chain33/commit/678ff0a78e32d5be98cd123717f1f396467dac4b))
* compact block body in localdb ([6c6a0aa](https://github.com/33cn/chain33/commit/6c6a0aab49ca885ffb60a25ac79c2667ef3f573e))
* compact db ([c704b6a](https://github.com/33cn/chain33/commit/c704b6a3fcb501f546a19a204247cbbc6db69d3f))
* compact db after deleting chunk ([6371fcf](https://github.com/33cn/chain33/commit/6371fcf336241e5430c30a94c303c1dad84c2ac2))
* dht unit test ([1566a58](https://github.com/33cn/chain33/commit/1566a58369fe4c8f4307dc2fcd156840151ddb6d))
* do not push searched peers into peer channel ([1523267](https://github.com/33cn/chain33/commit/152326733cbaba07e0af7d894b2036481db1b58c))
* fetch chunk routine bug ([1a5b5be](https://github.com/33cn/chain33/commit/1a5b5bef855d1966e7944b146a4d2ad456651619))
* fix ci and add manually auto publish release ([28febf7](https://github.com/33cn/chain33/commit/28febf7face3b8842641c72751150a5bd550017a))
* ignore peers without addr when saving peers ([7a15e22](https://github.com/33cn/chain33/commit/7a15e22a5dcf62d426c304dabbdedd6d8ded0264))
* index bug ([fd6a114](https://github.com/33cn/chain33/commit/fd6a114b69aa169f542f1288d532aeb40cd2f4b1))
* libp2p stream leak ([53988d7](https://github.com/33cn/chain33/commit/53988d78a8335ff4ae95a588ea3a970f38acb80c))
* mustFetchChunk context ([c00ce7d](https://github.com/33cn/chain33/commit/c00ce7d738e38b0d7563975f46b9bca404ef558e))
* push to channel unblockedly ([4d884f1](https://github.com/33cn/chain33/commit/4d884f1bf525ffa9296f097763f775cf2a7378e5))
* query chunk records from peers in routing tableif there is no given peer ([5362c0a](https://github.com/33cn/chain33/commit/5362c0a273b4ffc001343f1ab80ba0779b188d07))
* query public ip ([a73dd61](https://github.com/33cn/chain33/commit/a73dd61ebd6ef96d7c67beb7862e10e8ad96b006))
* refresh peer info ([7e95977](https://github.com/33cn/chain33/commit/7e95977ac73d028d776b4556c42b00c559cf5ecb))
* retry to exec block when error occurs in chunk download mode ([330f8b2](https://github.com/33cn/chain33/commit/330f8b2a03a92782314bf18a412d883f039338ed))
* set dht to server mode ([8de2fb9](https://github.com/33cn/chain33/commit/8de2fb98df00900e3d9bc8bbd9b84d35c53cd070))
* unit test ([2269a15](https://github.com/33cn/chain33/commit/2269a1596766ff0bc95e862467a1b657a2bebf93))
* use peerlist instead of best peers ([198f580](https://github.com/33cn/chain33/commit/198f5800ff818b03e19d5d37360655e07f7eacbc))


### Features

* **deps:** bump github.com/decred/base58 from 1.0.2 to 1.0.3 ([cfbde5e](https://github.com/33cn/chain33/commit/cfbde5ef9e4acca23a7e82a47c777f87779969c2))
* **deps:** bump github.com/influxdata/influxdb from 1.7.9 to 1.9.5 ([162a75c](https://github.com/33cn/chain33/commit/162a75c2457d09a7fb1e99a0ae0bd8c29d7a83a0))
* **deps:** bump github.com/multiformats/go-multiaddr ([44b7c10](https://github.com/33cn/chain33/commit/44b7c10f9c6632b188e85ee0b646e06443547c4f))

# [1.66.0](https://github.com/33cn/chain33/compare/v1.65.2...v1.66.0) (2021-10-15)


### Bug Fixes

* 🐛version control: Add github action for auto publish release and tag version ([22642e1](https://github.com/33cn/chain33/commit/22642e187aecaa21d5904c5d82e459fc6a0f72c4))
* **chain:** add ticker stop method ([aac09d4](https://github.com/33cn/chain33/commit/aac09d45e0ee64f77e81cc36da569444da511ccd))
* chunk key when delete ([f559759](https://github.com/33cn/chain33/commit/f5597596f5f20e02c29eb699d3cefa53cd42b95b))
* chunkStatusCacheMutex unlock bug ([cd7bdc8](https://github.com/33cn/chain33/commit/cd7bdc8111538c4ac1926f54ce85f78071624fe5))
* close pubsub ([aca60b8](https://github.com/33cn/chain33/commit/aca60b86d6e5d8b613d10e15f20181e3b445c2eb))
* close stream without delay after reading ([678ff0a](https://github.com/33cn/chain33/commit/678ff0a78e32d5be98cd123717f1f396467dac4b))
* compact block body in localdb ([6c6a0aa](https://github.com/33cn/chain33/commit/6c6a0aab49ca885ffb60a25ac79c2667ef3f573e))
* compact db ([c704b6a](https://github.com/33cn/chain33/commit/c704b6a3fcb501f546a19a204247cbbc6db69d3f))
* compact db after deleting chunk ([6371fcf](https://github.com/33cn/chain33/commit/6371fcf336241e5430c30a94c303c1dad84c2ac2))
* dht unit test ([1566a58](https://github.com/33cn/chain33/commit/1566a58369fe4c8f4307dc2fcd156840151ddb6d))
* do not push searched peers into peer channel ([1523267](https://github.com/33cn/chain33/commit/152326733cbaba07e0af7d894b2036481db1b58c))
* fetch chunk routine bug ([1a5b5be](https://github.com/33cn/chain33/commit/1a5b5bef855d1966e7944b146a4d2ad456651619))
* fix ci and add manually auto publish release ([28febf7](https://github.com/33cn/chain33/commit/28febf7face3b8842641c72751150a5bd550017a))
* ignore peers without addr when saving peers ([7a15e22](https://github.com/33cn/chain33/commit/7a15e22a5dcf62d426c304dabbdedd6d8ded0264))
* index bug ([fd6a114](https://github.com/33cn/chain33/commit/fd6a114b69aa169f542f1288d532aeb40cd2f4b1))
* libp2p stream leak ([53988d7](https://github.com/33cn/chain33/commit/53988d78a8335ff4ae95a588ea3a970f38acb80c))
* mustFetchChunk context ([c00ce7d](https://github.com/33cn/chain33/commit/c00ce7d738e38b0d7563975f46b9bca404ef558e))
* push to channel unblockedly ([4d884f1](https://github.com/33cn/chain33/commit/4d884f1bf525ffa9296f097763f775cf2a7378e5))
* query chunk records from peers in routing tableif there is no given peer ([5362c0a](https://github.com/33cn/chain33/commit/5362c0a273b4ffc001343f1ab80ba0779b188d07))
* query public ip ([a73dd61](https://github.com/33cn/chain33/commit/a73dd61ebd6ef96d7c67beb7862e10e8ad96b006))
* refresh peer info ([7e95977](https://github.com/33cn/chain33/commit/7e95977ac73d028d776b4556c42b00c559cf5ecb))
* retry to exec block when error occurs in chunk download mode ([330f8b2](https://github.com/33cn/chain33/commit/330f8b2a03a92782314bf18a412d883f039338ed))
* set dht to server mode ([8de2fb9](https://github.com/33cn/chain33/commit/8de2fb98df00900e3d9bc8bbd9b84d35c53cd070))
* unit test ([2269a15](https://github.com/33cn/chain33/commit/2269a1596766ff0bc95e862467a1b657a2bebf93))
* use peerlist instead of best peers ([198f580](https://github.com/33cn/chain33/commit/198f5800ff818b03e19d5d37360655e07f7eacbc))


### Features

* **deps:** bump github.com/decred/base58 from 1.0.2 to 1.0.3 ([cfbde5e](https://github.com/33cn/chain33/commit/cfbde5ef9e4acca23a7e82a47c777f87779969c2))
* **deps:** bump github.com/influxdata/influxdb from 1.7.9 to 1.9.5 ([162a75c](https://github.com/33cn/chain33/commit/162a75c2457d09a7fb1e99a0ae0bd8c29d7a83a0))
* **deps:** bump github.com/multiformats/go-multiaddr ([44b7c10](https://github.com/33cn/chain33/commit/44b7c10f9c6632b188e85ee0b646e06443547c4f))

# [6.4.0](https://github.com/33cn/chain33/compare/v6.3.0...v6.4.0) (2021-10-15)


### Bug Fixes

* 🐛version control: Add github action for auto publish release and tag version ([22642e1](https://github.com/33cn/chain33/commit/22642e187aecaa21d5904c5d82e459fc6a0f72c4))
* **chain:** add ticker stop method ([aac09d4](https://github.com/33cn/chain33/commit/aac09d45e0ee64f77e81cc36da569444da511ccd))
* chunk key when delete ([f559759](https://github.com/33cn/chain33/commit/f5597596f5f20e02c29eb699d3cefa53cd42b95b))
* chunkStatusCacheMutex unlock bug ([cd7bdc8](https://github.com/33cn/chain33/commit/cd7bdc8111538c4ac1926f54ce85f78071624fe5))
* close pubsub ([aca60b8](https://github.com/33cn/chain33/commit/aca60b86d6e5d8b613d10e15f20181e3b445c2eb))
* close stream without delay after reading ([678ff0a](https://github.com/33cn/chain33/commit/678ff0a78e32d5be98cd123717f1f396467dac4b))
* compact block body in localdb ([6c6a0aa](https://github.com/33cn/chain33/commit/6c6a0aab49ca885ffb60a25ac79c2667ef3f573e))
* compact db ([c704b6a](https://github.com/33cn/chain33/commit/c704b6a3fcb501f546a19a204247cbbc6db69d3f))
* compact db after deleting chunk ([6371fcf](https://github.com/33cn/chain33/commit/6371fcf336241e5430c30a94c303c1dad84c2ac2))
* dht unit test ([1566a58](https://github.com/33cn/chain33/commit/1566a58369fe4c8f4307dc2fcd156840151ddb6d))
* do not push searched peers into peer channel ([1523267](https://github.com/33cn/chain33/commit/152326733cbaba07e0af7d894b2036481db1b58c))
* fetch chunk routine bug ([1a5b5be](https://github.com/33cn/chain33/commit/1a5b5bef855d1966e7944b146a4d2ad456651619))
* fix ci and add manually auto publish release ([28febf7](https://github.com/33cn/chain33/commit/28febf7face3b8842641c72751150a5bd550017a))
* ignore peers without addr when saving peers ([7a15e22](https://github.com/33cn/chain33/commit/7a15e22a5dcf62d426c304dabbdedd6d8ded0264))
* index bug ([fd6a114](https://github.com/33cn/chain33/commit/fd6a114b69aa169f542f1288d532aeb40cd2f4b1))
* libp2p stream leak ([53988d7](https://github.com/33cn/chain33/commit/53988d78a8335ff4ae95a588ea3a970f38acb80c))
* mustFetchChunk context ([c00ce7d](https://github.com/33cn/chain33/commit/c00ce7d738e38b0d7563975f46b9bca404ef558e))
* push to channel unblockedly ([4d884f1](https://github.com/33cn/chain33/commit/4d884f1bf525ffa9296f097763f775cf2a7378e5))
* query chunk records from peers in routing tableif there is no given peer ([5362c0a](https://github.com/33cn/chain33/commit/5362c0a273b4ffc001343f1ab80ba0779b188d07))
* query public ip ([a73dd61](https://github.com/33cn/chain33/commit/a73dd61ebd6ef96d7c67beb7862e10e8ad96b006))
* refresh peer info ([7e95977](https://github.com/33cn/chain33/commit/7e95977ac73d028d776b4556c42b00c559cf5ecb))
* retry to exec block when error occurs in chunk download mode ([330f8b2](https://github.com/33cn/chain33/commit/330f8b2a03a92782314bf18a412d883f039338ed))
* return nil when no result for list result ([75bf83a](https://github.com/33cn/chain33/commit/75bf83a484677951f9ef6bf5aee56938340a0f2a))
* set dht to server mode ([8de2fb9](https://github.com/33cn/chain33/commit/8de2fb98df00900e3d9bc8bbd9b84d35c53cd070))
* unit test ([2269a15](https://github.com/33cn/chain33/commit/2269a1596766ff0bc95e862467a1b657a2bebf93))
* use peerlist instead of best peers ([198f580](https://github.com/33cn/chain33/commit/198f5800ff818b03e19d5d37360655e07f7eacbc))
* 在没有新区块时, 完成历史数据的推送 ([cf8ba79](https://github.com/33cn/chain33/commit/cf8ba79582617e796185056cc858de0b84835ccc))


### Features

* **deps:** bump github.com/decred/base58 from 1.0.2 to 1.0.3 ([cfbde5e](https://github.com/33cn/chain33/commit/cfbde5ef9e4acca23a7e82a47c777f87779969c2))
* **deps:** bump github.com/influxdata/influxdb from 1.7.9 to 1.9.5 ([162a75c](https://github.com/33cn/chain33/commit/162a75c2457d09a7fb1e99a0ae0bd8c29d7a83a0))
* **deps:** bump github.com/multiformats/go-multiaddr ([44b7c10](https://github.com/33cn/chain33/commit/44b7c10f9c6632b188e85ee0b646e06443547c4f))

# Changelog
All notable changes to this project will be documented in this file.

## [6.0.2]
### Changed
- changed cli version cmd return json format and added title app localdb version info
- change cli seed generate -l 0 from json format to only string

## [6.0.1]
### Changed
- Update configuration files from p2p/verMix to p2p/verMin from[@libangzhu](https://github.com/libangzhu).
- Update p2p version Logic(if you do not fill in the range of p2p version,then verMin=version,verMax=verMin+1) from[@libangzhu](https://github.com/libangzhu).

# [6.2]
### Changed
- Update dapp coins command line name, 'bty' not supported any more, 'coins' recommended
