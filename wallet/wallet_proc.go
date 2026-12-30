// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package wallet

import (
	"encoding/hex"
	"fmt"
	"io/ioutil"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/pkg/errors"

	"github.com/33cn/chain33/account"
	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	dbm "github.com/33cn/chain33/common/db"
	cty "github.com/33cn/chain33/system/dapp/coins/types"
	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/wallet/bipwallet"
	wcom "github.com/33cn/chain33/wallet/common"
)

// ProcSignRawTx 用钱包对交易进行签名
// input:
//
//	type ReqSignRawTx struct {
//		Addr    string
//		Privkey string
//		TxHex   string
//		Expire  string
//	}
//
// output:
// string
// 签名交易
func (wallet *Wallet) ProcSignRawTx(unsigned *types.ReqSignRawTx) (string, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()
	index := unsigned.Index

	//Privacy交易功能，需要在隐私plugin里面检查，而不是所有交易签名都检查，在隐私启动scan时候会导致其他交易签名失败，同时这里在scaning时候，
	//需要返回一个错误，而不是nil
	//if ok, err := wallet.IsRescanUtxosFlagScaning(); ok || err != nil {
	//	return "", err types.ErrNotSupport
	//}

	var key crypto.PrivKey
	addressID := unsigned.GetAddressID()
	// A bound address format wins over the wallet-wide sign type: a pq-v2 address only
	// ever signs with leanSPHINCS, so -p 5 alone selects the algorithm.
	signType := signTypeForAddress(wallet.SignType, addressID)
	if unsigned.GetAddr() != "" {
		ok, err := wallet.checkWalletStatus()
		if !ok {
			return "", err
		}
		key, err = wallet.getPrivKeyByAddr(unsigned.GetAddr())
		if err != nil {
			return "", err
		}
		addressID, err = address.GetAddressType(unsigned.Addr)
		if err != nil {
			return "", types.ErrInvalidAddress
		}
		signType = signTypeForAddress(wallet.SignType, addressID)
	} else if unsigned.GetPrivkey() != "" {
		keyByte, err := common.FromHex(unsigned.GetPrivkey())
		if err != nil {
			return "", err
		}
		if len(keyByte) == 0 {
			return "", types.ErrPrivateKeyLen
		}
		cr, err := crypto.Load(types.GetSignName("", signType), wallet.lastHeader.GetHeight())
		if err != nil {
			return "", err
		}
		key, err = cr.PrivKeyFromBytes(keyByte)
		if err != nil {
			return "", err
		}
	} else {
		return "", types.ErrNoPrivKeyOrAddr
	}
	// signID integrate crypto ID with address ID
	signID := types.EncodeSignID(int32(signType), addressID)

	txByteData, err := common.FromHex(unsigned.GetTxHex())
	if err != nil {
		return "", err
	}
	var tx types.Transaction
	err = types.Decode(txByteData, &tx)
	if err != nil {
		return "", err
	}

	if unsigned.NewToAddr != "" {
		tx.To = unsigned.NewToAddr
	}

	//To to set fee based on bigger of two fees, on is from sign request and the other is calculated based on tx size
	if unsigned.Fee != 0 {
		tx.Fee = unsigned.Fee
	}

	expire, err := types.ParseExpire(unsigned.GetExpire())
	if err != nil {
		return "", err
	}
	types.AssertConfig(wallet.client)
	cfg := wallet.client.GetConfig()
	tx.SetExpire(cfg, time.Duration(expire))

	group, err := tx.GetTxGroup()
	if err != nil {
		return "", err
	}
	var signedMember *types.Transaction
	if group == nil {
		proper, err := wallet.api.GetProperFee(nil)
		if err != nil {
			return "", err
		}
		// 手续费在签名前确定且被签名覆盖, 必须按驱动实际产出的签名长度估算;
		// 固定 300 字节的预留只够 ECDSA 签名, 签名后会被 mempool 判为手续费不足。
		fee, err := getRealFeeForSignID(&tx, signID, proper.ProperFee)
		if err != nil {
			return "", err
		}
		if fee > tx.Fee {
			tx.Fee = fee
		}
	} else {
		//交易组至少 2 笔：0 笔在 RebuiltGroup 中越界，1 笔在 Encode(group.Tx()) 处 panic。
		if n := len(group.GetTxs()); n < 2 {
			walletlog.Error("ProcSignRawTx", "err", types.ErrTxGroupCountLessThanTwo,
				"groupCount", tx.GroupCount, "decoded", n, "index", index)
			return "", types.ErrTxGroupCountLessThanTwo
		}
		if int(index) > len(group.GetTxs()) {
			return "", types.ErrIndex
		}
		// 仅整组签名时可调整组费和过期时间。单签组头也不能改变其他成员已签的 Header。
		if index <= 0 {
			proper, err := wallet.api.GetProperFee(nil)
			if err != nil {
				return "", err
			}
			//设置过期需要重构
			group.SetExpire(cfg, 0, time.Duration(expire))
			group.RebuiltGroup()
			// 整组使用本次 signID 估费，组费写回第一笔后再重建 Header。
			for _, member := range group.Txs {
				member.Signature = &types.Signature{Ty: signID}
			}
			total, err := group.GetRealFee(proper.ProperFee)
			if err != nil {
				return "", err
			}
			group.Txs[0].Fee = max(group.Txs[0].Fee, total)
			group.RebuiltGroup()
		} else {
			// A single member signature cannot change the group header or fee: both are
			// already covered by signatures of other members. Sign a copy so the fee is
			// checked against the signature that will be returned instead of a
			// conservative size hint, and use the admission rate rather than the
			// mempool's recommended rate.
			memberIndex := int(index) - 1
			trialGroup := &types.Transactions{Txs: make([]*types.Transaction, len(group.Txs))}
			copy(trialGroup.Txs, group.Txs)
			member := group.Txs[memberIndex].Clone()
			trialGroup.Txs[memberIndex] = member
			if err := signTxGroupMemberRaw(trialGroup, memberIndex, signID, key); err != nil {
				return "", err
			}
			total, err := trialGroup.GetRealFee(cfg.GetMinTxFeeRate())
			if err != nil {
				return "", err
			}
			if group.Txs[0].Fee < total {
				walletlog.Error("ProcSignRawTx", "err", types.ErrTxFeeTooLow,
					"fee", group.Txs[0].Fee, "required", total, "index", index)
				return "", types.ErrTxFeeTooLow
			}
			// The trial signature is the one returned for this single-member
			// signing path, so count it now that it has been accepted.
			if err := wallet.recordPQSignature(member); err != nil {
				return "", err
			}
			signedMember = member
		}
	}
	if policy, ok := wcom.PolicyContainer[string(cfg.GetParaExec(tx.Execer))]; ok {
		// 尝试让策略自己去完成签名
		needSysSign, signtx, err := policy.SignTransaction(key, unsigned)
		if !needSysSign {
			return signtx, err
		}
	}
	if group == nil {
		if err := wallet.signTx(&tx, signID, key); err != nil {
			return "", err
		}
		txHex := types.Encode(&tx)
		signedTx := hex.EncodeToString(txHex)
		return signedTx, nil
	}
	if index <= 0 {
		for i := range group.Txs {
			if err := wallet.signTxGroupMember(group, i, signID, key); err != nil {
				return "", err
			}
		}
		grouptx := group.Tx()
		txHex := types.Encode(grouptx)
		signedTx := hex.EncodeToString(txHex)
		return signedTx, nil
	}
	index--
	if signedMember != nil {
		group.Txs[int(index)] = signedMember
	} else if err := wallet.signTxGroupMember(group, int(index), signID, key); err != nil {
		return "", err
	}
	grouptx := group.Tx()
	txHex := types.Encode(grouptx)
	signedTx := hex.EncodeToString(txHex)
	return signedTx, nil
}

// ProcGetAccount 通过地址标签获取账户地址
func (wallet *Wallet) ProcGetAccount(req *types.ReqGetAccount) (*types.WalletAccount, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()
	accStore, err := wallet.walletStore.GetAccountByLabel(req.GetLabel())
	if err != nil {
		return nil, err
	}

	accs, err := wallet.accountdb.LoadAccounts(wallet.api, []string{accStore.GetAddr()})
	if err != nil {
		return nil, err
	}
	return &types.WalletAccount{Label: accStore.GetLabel(), Acc: accs[0]}, nil

}

// ProcGetAccountList 获取钱包账号列表
// output:
//
//	type WalletAccounts struct {
//		Wallets []*WalletAccount
//
//	type WalletAccount struct {
//		Acc   *Account
//		Label string
//
// 获取钱包的地址列表
func (wallet *Wallet) ProcGetAccountList(req *types.ReqAccountList) (*types.WalletAccounts, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	//通过Account前缀查找获取钱包中的所有账户信息
	WalletAccStores, err := wallet.walletStore.GetAccountByPrefix("Account")
	if err != nil || len(WalletAccStores) == 0 {
		walletlog.Info("ProcGetAccountList", "GetAccountByPrefix:err", err)
		return nil, err
	}
	if req.WithoutBalance {
		return makeAccountWithoutBalance(WalletAccStores)
	}

	addrs := make([]string, len(WalletAccStores))
	for index, AccStore := range WalletAccStores {
		if len(AccStore.Addr) != 0 {
			addrs[index] = AccStore.Addr
		}
	}
	//获取所有地址对应的账户详细信息从account模块
	accounts, err := wallet.accountdb.LoadAccounts(wallet.api, addrs)
	if err != nil || len(accounts) == 0 {
		walletlog.Error("ProcGetAccountList", "LoadAccounts:err", err)
		return nil, err
	}

	//异常打印信息
	if len(WalletAccStores) != len(accounts) {
		walletlog.Error("ProcGetAccountList err!", "AccStores)", len(WalletAccStores), "accounts", len(accounts))
	}

	var WalletAccounts types.WalletAccounts
	WalletAccounts.Wallets = make([]*types.WalletAccount, len(WalletAccStores))

	for index, Account := range accounts {
		var WalletAccount types.WalletAccount
		//此账户还没有参与交易所在account模块没有记录
		if len(Account.Addr) == 0 {
			Account.Addr = addrs[index]
		}
		WalletAccount.Acc = Account
		WalletAccount.Label = WalletAccStores[index].GetLabel()
		WalletAccounts.Wallets[index] = &WalletAccount
	}
	return &WalletAccounts, nil
}

func makeAccountWithoutBalance(accountStores []*types.WalletAccountStore) (*types.WalletAccounts, error) {
	var WalletAccounts types.WalletAccounts
	WalletAccounts.Wallets = make([]*types.WalletAccount, len(accountStores))

	for index, account := range accountStores {
		var WalletAccount types.WalletAccount
		//此账户还没有参与交易所在account模块没有记录
		if len(account.Addr) == 0 {
			continue
		}
		WalletAccount.Acc = &types.Account{Addr: account.Addr}
		WalletAccount.Label = account.GetLabel()
		WalletAccounts.Wallets[index] = &WalletAccount
	}
	return &WalletAccounts, nil
}

// ProcCreateNewAccount 处理创建新账号
// input:
//
//	type ReqNewAccount struct {
//		Label string
//
// output:
//
//	type WalletAccount struct {
//		Acc   *Account
//		Label string
//
//	type Account struct {
//		Currency int32
//		Balance  int64
//		Frozen   int64
//		Addr     string
//
// 创建一个新的账户
func (wallet *Wallet) ProcCreateNewAccount(Label *types.ReqNewAccount) (*types.WalletAccount, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	ok, err := wallet.checkWalletStatus()
	if !ok {
		return nil, err
	}

	if Label == nil || len(Label.GetLabel()) == 0 {
		walletlog.Error("ProcCreateNewAccount Label is nil")
		return nil, types.ErrInvalidParam
	}

	//首先校验label是否已被使用
	WalletAccStores, err := wallet.walletStore.GetAccountByLabel(Label.GetLabel())
	if WalletAccStores != nil && err == nil {
		walletlog.Error("ProcCreateNewAccount Label is exist in wallet!")
		return nil, types.ErrLabelHasUsed
	}

	var Account types.Account
	var walletAccount types.WalletAccount
	var WalletAccStore types.WalletAccountStore
	var addr string
	var privkeybyte []byte

	cointype := wallet.GetCoinType()
	signType := signTypeForAddress(wallet.SignType, Label.GetAddressID())
	//通过seed获取私钥, 首先通过钱包密码解锁seed然后通过seed生成私钥
	seed, err := wallet.getSeed(wallet.Password)
	if err != nil {
		walletlog.Error("ProcCreateNewAccount", "getSeed err", err)
		return nil, err
	}

	for {
		privkeyhex, err := GetPrivkeyBySeed(wallet.walletStore.GetDB(), seed, 0, signType, wallet.CoinType)
		if err != nil {
			walletlog.Error("ProcCreateNewAccount", "GetPrivkeyBySeed err", err)
			return nil, err
		}
		privkeybyte, err = common.FromHex(privkeyhex)
		if err != nil || len(privkeybyte) == 0 {
			walletlog.Error("ProcCreateNewAccount", "FromHex err", err)
			return nil, err
		}

		pub, err := bipwallet.PrivkeyToPub(cointype, uint32(signType), privkeybyte)
		if err != nil {
			seedlog.Error("ProcCreateNewAccount PrivkeyToPub", "err", err)
			return nil, types.ErrPrivkeyToPub
		}
		addr = address.PubKeyToAddr(Label.GetAddressID(), pub)
		//通过新生成的账户地址查询钱包数据库，如果查询返回的账户信息是空，
		//说明新生成的账户没有被使用，否则继续使用下一个index生成私钥对
		account, err := wallet.walletStore.GetAccountByAddr(addr)
		if account == nil || err != nil {
			break
		}
	}

	Account.Addr = addr
	Account.Currency = 0
	Account.Balance = 0
	Account.Frozen = 0

	walletAccount.Acc = &Account
	walletAccount.Label = Label.GetLabel()

	//使用钱包的password对私钥加密 aes cbc
	Encrypted := wcom.CBCEncrypterPrivkey([]byte(wallet.Password), privkeybyte)
	WalletAccStore.Privkey = common.ToHex(Encrypted)
	WalletAccStore.Label = Label.GetLabel()
	WalletAccStore.Addr = addr

	//存储账户信息到wallet数据库中
	err = wallet.walletStore.SetWalletAccount(false, Account.Addr, &WalletAccStore)
	if err != nil {
		return nil, err
	}
	if Label.GetAddressID() == types.PQAddressID {
		if err := wallet.initializeSeedPQSignUsage(addr); err != nil {
			return nil, err
		}
	}

	//获取地址对应的账户信息从account模块
	addrs := make([]string, 1)
	addrs[0] = addr
	accounts, err := wallet.accountdb.LoadAccounts(wallet.api, addrs)
	if err != nil {
		walletlog.Error("ProcCreateNewAccount", "LoadAccounts err", err)
		return nil, err
	}
	// 本账户是首次创建
	if len(accounts[0].Addr) == 0 {
		accounts[0].Addr = addr
	}
	walletAccount.Acc = accounts[0]

	//从blockchain模块同步Account.Addr对应的所有交易详细信息
	for _, policy := range wcom.PolicyContainer {
		policy.OnCreateNewAccount(walletAccount.Acc)
	}

	return &walletAccount, nil
}

// ProcNewRandAccount 随机创建新账号
func (wallet *Wallet) ProcNewRandAccount(req *types.GenSeedLang) (*types.AccountInfo, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	seed, err := wallet.genSeed(req.Lang, req.Bitsize)
	if err != nil {
		return nil, errors.Wrapf(err, "genSeed")
	}

	privkeyhex, err := GetPrivkeyBySeed(wallet.walletStore.GetDB(), seed.Seed, 0, wallet.SignType, wallet.CoinType)
	if err != nil {
		walletlog.Error("ProcCreateNewAccount", "GetPrivkeyBySeed err", err)
		return nil, errors.Wrapf(err, "GetPrivkeyBySeed")
	}

	privkeybyte, err := common.FromHex(privkeyhex)
	if err != nil || len(privkeybyte) == 0 {
		walletlog.Error("ProcCreateNewAccount", "FromHex err", err)
		return nil, errors.Wrapf(err, "transfer privkey")
	}

	pub, err := bipwallet.PrivkeyToPub(wallet.CoinType, uint32(wallet.SignType), privkeybyte)
	if err != nil {
		seedlog.Error("ProcCreateNewAccount PrivkeyToPub", "err", err)
		return nil, types.ErrPrivkeyToPub
	}

	addr, err := bipwallet.PubToAddress(pub)
	if err != nil {
		seedlog.Error("ProcCreateNewAccount PubToAddress", "err", err)
		return nil, types.ErrPrivkeyToPub
	}

	return &types.AccountInfo{
		Addr:       addr,
		PrivateKey: privkeyhex,
		PubKey:     hex.EncodeToString(pub),
		Seed:       seed.GetSeed(),
	}, nil

}

// ProcWalletTxList 处理获取钱包交易列表
// input:
//
//	type ReqWalletTransactionList struct {
//		FromTx []byte
//		Count  int32
//
// output:
//
//	type WalletTxDetails struct {
//		TxDetails []*WalletTxDetail
//
//	type WalletTxDetail struct {
//		Tx      *Transaction
//		Receipt *ReceiptData
//		Height  int64
//		Index   int64
//
// 获取所有钱包的交易记录
func (wallet *Wallet) ProcWalletTxList(TxList *types.ReqWalletTransactionList) (*types.WalletTxDetails, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	if TxList == nil {
		walletlog.Error("ProcWalletTxList TxList is nil!")
		return nil, types.ErrInvalidParam
	}
	if TxList.GetDirection() != 0 && TxList.GetDirection() != 1 {
		walletlog.Error("ProcWalletTxList Direction err!")
		return nil, types.ErrInvalidParam
	}
	//默认取10笔交易数据
	if TxList.Count == 0 {
		TxList.Count = 10
	}
	if int64(TxList.Count) > types.MaxBlockCountPerTime {
		return nil, types.ErrMaxCountPerTime
	}

	WalletTxDetails, err := wallet.walletStore.GetTxDetailByIter(TxList)
	if err != nil {
		walletlog.Error("ProcWalletTxList", "GetTxDetailByIter err", err)
		return nil, err
	}
	return WalletTxDetails, nil
}

// ProcImportPrivKey 处理导入私钥
// input:
//
//	type ReqWalletImportPrivKey struct {
//		Privkey string
//		Label   string
//
// output:
//
//	type WalletAccount struct {
//		Acc   *Account
//		Label string
//
// 导入私钥，并且同时会导入交易
func (wallet *Wallet) ProcImportPrivKey(PrivKey *types.ReqWalletImportPrivkey) (*types.WalletAccount, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()
	walletaccount, err := wallet.procImportPrivKey(PrivKey)
	return walletaccount, err
}

func (wallet *Wallet) procImportPrivKey(PrivKey *types.ReqWalletImportPrivkey) (*types.WalletAccount, error) {
	return wallet.procImportPrivKeyWithUsage(PrivKey, nil)
}

func (wallet *Wallet) procImportPrivKeyWithUsage(PrivKey *types.ReqWalletImportPrivkey, pqUsage *pqSignUsageImport) (*types.WalletAccount, error) {
	ok, err := wallet.checkWalletStatus()
	if !ok {
		return nil, err
	}

	if PrivKey == nil || len(PrivKey.GetLabel()) == 0 || len(PrivKey.GetPrivkey()) == 0 {
		walletlog.Error("ProcImportPrivKey input parameter is nil!")
		return nil, types.ErrInvalidParam
	}

	//校验label是否已经被使用
	Account, err := wallet.walletStore.GetAccountByLabel(PrivKey.GetLabel())
	if Account != nil && err == nil {
		walletlog.Error("ProcImportPrivKey Label is exist in wallet!")
		return nil, types.ErrLabelHasUsed
	}

	cointype := wallet.GetCoinType()
	signType := signTypeForAddress(wallet.SignType, PrivKey.GetAddressID())

	privkeybyte, err := common.FromHex(PrivKey.Privkey)
	if err != nil || len(privkeybyte) == 0 {
		walletlog.Error("ProcImportPrivKey", "FromHex err", err)
		return nil, types.ErrFromHex
	}

	pub, err := bipwallet.PrivkeyToPub(cointype, uint32(signType), privkeybyte)
	if err != nil {
		seedlog.Error("ProcImportPrivKey PrivkeyToPub", "err", err)
		return nil, types.ErrPrivkeyToPub
	}

	addr := address.PubKeyToAddr(PrivKey.GetAddressID(), pub)

	//对私钥加密
	Encryptered := wcom.CBCEncrypterPrivkey([]byte(wallet.Password), privkeybyte)
	Encrypteredstr := common.ToHex(Encryptered)
	//校验PrivKey对应的addr是否已经存在钱包中
	Account, err = wallet.walletStore.GetAccountByAddr(addr)
	if Account != nil && err == nil {
		// CBC 加密带随机 IV，密文每次不同，需解密后比对原始私钥
		existPriv, _ := common.FromHex(Account.Privkey)
		if existDec := wcom.CBCDecrypterPrivkey([]byte(wallet.Password), existPriv); len(existDec) == len(privkeybyte) && string(existDec) == string(privkeybyte) {
			if PrivKey.GetAddressID() == types.PQAddressID {
				if err := wallet.applyPQSignUsageImport(addr, pqUsage, true); err != nil {
					return nil, err
				}
			}
			walletlog.Error("ProcImportPrivKey Privkey is exist in wallet!")
			return nil, types.ErrPrivkeyExist
		}
		walletlog.Error("ProcImportPrivKey!", "Account.Privkey", Account.Privkey, "input Privkey", PrivKey.Privkey)
		return nil, types.ErrPrivkey
	}

	var walletaccount types.WalletAccount
	var WalletAccStore types.WalletAccountStore
	WalletAccStore.Privkey = Encrypteredstr //存储加密后的私钥
	WalletAccStore.Label = PrivKey.GetLabel()
	WalletAccStore.Addr = addr
	//存储Addr:label+privkey+addr到数据库
	err = wallet.walletStore.SetWalletAccount(false, addr, &WalletAccStore)
	if err != nil {
		walletlog.Error("ProcImportPrivKey", "SetWalletAccount err", err)
		return nil, err
	}
	if PrivKey.GetAddressID() == types.PQAddressID {
		if err := wallet.applyPQSignUsageImport(addr, pqUsage, false); err != nil {
			return nil, err
		}
	}

	//获取地址对应的账户信息从account模块
	addrs := make([]string, 1)
	addrs[0] = addr
	accounts, err := wallet.accountdb.LoadAccounts(wallet.api, addrs)
	if err != nil {
		walletlog.Error("ProcImportPrivKey", "LoadAccounts err", err)
		return nil, err
	}
	// 本账户是首次创建
	if len(accounts[0].Addr) == 0 {
		accounts[0].Addr = addr
	}
	walletaccount.Acc = accounts[0]
	walletaccount.Label = PrivKey.Label

	for _, policy := range wcom.PolicyContainer {
		policy.OnImportPrivateKey(accounts[0])
	}
	return &walletaccount, nil
}

// ProcSendToAddress 响应发送到地址
// input:
//
//	type ReqWalletSendToAddress struct {
//		From   string
//		To     string
//		Amount int64
//		Note   string
//
// output:
//
//	type ReplyHash struct {
//		Hashe []byte
//
// 发送一笔交易给对方地址，返回交易hash
func (wallet *Wallet) ProcSendToAddress(SendToAddress *types.ReqWalletSendToAddress) (*types.ReplyHash, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	if SendToAddress == nil {
		walletlog.Error("ProcSendToAddress input para is nil")
		return nil, types.ErrInvalidParam
	}
	if len(SendToAddress.From) == 0 || len(SendToAddress.To) == 0 {
		walletlog.Error("ProcSendToAddress input para From or To is nil!")
		return nil, types.ErrInvalidParam
	}

	ok, err := wallet.isTransfer(SendToAddress.GetTo())
	if !ok {
		return nil, err
	}

	//获取from账户的余额从account模块，校验余额是否充足
	addrs := make([]string, 1)
	addrs[0] = SendToAddress.GetFrom()
	var accounts []*types.Account
	var tokenAccounts []*types.Account
	accounts, err = wallet.accountdb.LoadAccounts(wallet.api, addrs)
	if err != nil || len(accounts) == 0 {
		walletlog.Error("ProcSendToAddress", "LoadAccounts err", err)
		return nil, err
	}
	Balance := accounts[0].Balance
	amount := SendToAddress.GetAmount()
	//amount必须大于等于0
	if amount < 0 {
		return nil, types.ErrAmount
	}
	if !SendToAddress.IsToken {
		if Balance-amount < wallet.FeeAmount {
			return nil, types.ErrInsufficientBalance
		}
	} else {
		//如果是token转账，一方面需要保证coin的余额满足fee，另一方面则需要保证token的余额满足转账操作
		if Balance < wallet.FeeAmount {
			return nil, types.ErrInsufficientBalance
		}
		if nil == wallet.accTokenMap[SendToAddress.TokenSymbol] {
			tokenAccDB, err := account.NewAccountDB(wallet.api.GetConfig(), "token", SendToAddress.TokenSymbol, nil)
			if err != nil {
				return nil, err
			}
			wallet.accTokenMap[SendToAddress.TokenSymbol] = tokenAccDB
		}
		tokenAccDB := wallet.accTokenMap[SendToAddress.TokenSymbol]
		tokenAccounts, err = tokenAccDB.LoadAccounts(wallet.api, addrs)
		if err != nil || len(tokenAccounts) == 0 {
			walletlog.Error("ProcSendToAddress", "Load Token Accounts err", err)
			return nil, err
		}
		tokenBalance := tokenAccounts[0].Balance
		if tokenBalance < amount {
			return nil, types.ErrInsufficientTokenBal
		}
	}
	addrto := SendToAddress.GetTo()
	note := SendToAddress.GetNote()
	priv, err := wallet.getPrivKeyByAddr(addrs[0])
	if err != nil {
		return nil, err
	}
	addressID, err := address.GetAddressType(addrs[0])
	if err != nil {
		walletlog.Error("ProcSendToAddress", "GetAddressType err", err, "from", addrs[0])
		return nil, types.ErrInvalidAddress
	}
	return wallet.sendToAddress(priv, addressID, addrto, amount, note, SendToAddress.IsToken, SendToAddress.TokenSymbol)
}

// ProcWalletSetFee 处理设置手续费
//
//	type ReqWalletSetFee struct {
//		Amount int64
//
// 设置钱包默认的手续费
func (wallet *Wallet) ProcWalletSetFee(WalletSetFee *types.ReqWalletSetFee) error {
	if WalletSetFee.Amount < wallet.minFee {
		walletlog.Error("ProcWalletSetFee err!", "Amount", WalletSetFee.Amount, "MinFee", wallet.minFee)
		return types.ErrInvalidParam
	}
	err := wallet.walletStore.SetFeeAmount(WalletSetFee.Amount)
	if err == nil {
		walletlog.Debug("ProcWalletSetFee success!")
		wallet.mtx.Lock()
		wallet.FeeAmount = WalletSetFee.Amount
		wallet.mtx.Unlock()
	}
	return err
}

// ProcWalletSetLabel 处理设置账号标签
// input:
//
//	type ReqWalletSetLabel struct {
//		Addr  string
//		Label string
//
// output:
//
//	type WalletAccount struct {
//		Acc   *Account
//		Label string
//
// 设置某个账户的标签
func (wallet *Wallet) ProcWalletSetLabel(SetLabel *types.ReqWalletSetLabel) (*types.WalletAccount, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	if SetLabel == nil || len(SetLabel.Addr) == 0 || len(SetLabel.Label) == 0 {
		walletlog.Error("ProcWalletSetLabel input parameter is nil!")
		return nil, types.ErrInvalidParam
	}
	//校验label是否已经被使用
	Account, err := wallet.walletStore.GetAccountByLabel(SetLabel.GetLabel())
	if Account != nil && err == nil {
		walletlog.Error("ProcWalletSetLabel Label is exist in wallet!")
		return nil, types.ErrLabelHasUsed
	}
	//获取地址对应的账户信息从钱包中,然后修改label
	Account, err = wallet.walletStore.GetAccountByAddr(SetLabel.Addr)
	if err == nil && Account != nil {
		oldLabel := Account.Label
		Account.Label = SetLabel.GetLabel()
		err := wallet.walletStore.SetWalletAccount(true, SetLabel.Addr, Account)
		if err == nil {
			//新的label设置成功之后需要删除旧的label在db的数据
			wallet.walletStore.DelAccountByLabel(oldLabel)

			//获取地址对应的账户详细信息从account模块
			addrs := make([]string, 1)
			addrs[0] = SetLabel.Addr
			accounts, err := wallet.accountdb.LoadAccounts(wallet.api, addrs)
			if err != nil || len(accounts) == 0 {
				walletlog.Error("ProcWalletSetLabel", "LoadAccounts err", err)
				return nil, err
			}
			var walletAccount types.WalletAccount
			walletAccount.Acc = accounts[0]
			walletAccount.Label = SetLabel.GetLabel()
			return &walletAccount, err
		}
	}
	return nil, err
}

// newMergeBalanceTx builds the transfer transaction that merges one account into
// addrto. The signature and the transfer amount are both signed, and the amount
// depends on the fee, so they are iterated together until the balance covers the
// final fee. A nil transaction means the balance cannot cover it.
func newMergeBalanceTx(cfg *types.Chain33Config, addrto, note string, balance, feeAmount int64, signID int32, properFee, nonce int64) (*types.Transaction, error) {
	exec := []byte(cfg.GetCoinExec())
	toAddr := addrto
	if cfg.IsPara() {
		exec = []byte(cfg.GetTitle() + cfg.GetCoinExec())
		toAddr = address.ExecAddress(string(exec))
	}
	tx := &types.Transaction{Execer: exec, Fee: feeAmount, To: toAddr, Nonce: nonce, ChainID: cfg.GetChainID()}
	tx.SetExpire(cfg, time.Second*120)
	fee := feeAmount
	for {
		if balance <= fee {
			return nil, nil
		}
		v := &cty.CoinsAction_Transfer{
			Transfer: &types.AssetsTransfer{Amount: balance - fee, Note: []byte(note)},
		}
		if cfg.IsPara() {
			v.Transfer.To = addrto
		}
		transfer := &cty.CoinsAction{Value: v, Ty: cty.CoinsActionTransfer}
		tx.Payload = types.Encode(transfer)
		tx.Fee = fee
		required, err := getRealFeeForSignID(tx, signID, properFee)
		if err != nil {
			return nil, err
		}
		if required <= fee {
			return tx, nil
		}
		fee = required
	}
}

// ProcMergeBalance 处理
// input:
//
//	type ReqWalletMergeBalance struct {
//		To string
//
// output:
//
//	type ReplyHashes struct {
//		Hashes [][]byte
//
// 合并所有的balance 到一个地址
func (wallet *Wallet) ProcMergeBalance(MergeBalance *types.ReqWalletMergeBalance) (*types.ReplyHashes, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	ok, err := wallet.checkWalletStatus()
	if !ok {
		return nil, err
	}

	if len(MergeBalance.GetTo()) == 0 {
		walletlog.Error("ProcMergeBalance input para is nil!")
		return nil, types.ErrInvalidParam
	}

	//获取钱包上的所有账户信息
	WalletAccStores, err := wallet.walletStore.GetAccountByPrefix("Account")
	if err != nil || len(WalletAccStores) == 0 {
		walletlog.Error("ProcMergeBalance", "GetAccountByPrefix err", err)
		return nil, err
	}

	addrs := make([]string, len(WalletAccStores))
	for index, AccStore := range WalletAccStores {
		if len(AccStore.Addr) != 0 {
			addrs[index] = AccStore.Addr
		}
	}
	//获取所有地址对应的账户信息从account模块
	accounts, err := wallet.accountdb.LoadAccounts(wallet.api, addrs)
	if err != nil || len(accounts) == 0 {
		walletlog.Error("ProcMergeBalance", "LoadAccounts err", err)
		return nil, err
	}

	//异常信息记录
	if len(WalletAccStores) != len(accounts) {
		walletlog.Error("ProcMergeBalance", "AccStores", len(WalletAccStores), "accounts", len(accounts))
	}
	addrto := MergeBalance.GetTo()
	note := "MergeBalance"

	var ReplyHashes types.ReplyHashes

	types.AssertConfig(wallet.client)
	cfg := wallet.client.GetConfig()
	proper, err := wallet.api.GetProperFee(nil)
	if err != nil {
		walletlog.Error("ProcMergeBalance", "GetProperFee err", err)
		return nil, err
	}
	for index, Account := range accounts {
		Privkey := WalletAccStores[index].Privkey
		addressID, err := address.GetAddressType(Account.Addr)
		if err != nil {
			walletlog.Error("ProcMergeBalance", "GetAddressType err", err, "index", index)
			continue
		}
		signType := signTypeForAddress(wallet.SignType, addressID)
		cr, err := crypto.Load(types.GetSignName("", signType), wallet.lastHeader.GetHeight())
		if err != nil {
			walletlog.Error("ProcMergeBalance", "Load crypto err", err, "index", index)
			continue
		}
		//解密存储的私钥
		prikeybyte, err := common.FromHex(Privkey)
		if err != nil || len(prikeybyte) == 0 {
			walletlog.Error("ProcMergeBalance", "FromHex err", err, "index", index)
			continue
		}

		privkey := wcom.CBCDecrypterPrivkey([]byte(wallet.Password), prikeybyte)
		priv, err := cr.PrivKeyFromBytes(privkey)
		if err != nil {
			walletlog.Error("ProcMergeBalance", "PrivKeyFromBytes err", err, "index", index)
			continue
		}
		//过滤掉to地址
		if Account.Addr == addrto {
			continue
		}
		signID := types.EncodeSignID(int32(signType), addressID)
		tx, err := newMergeBalanceTx(cfg, addrto, note, Account.GetBalance(), wallet.FeeAmount, signID, proper.ProperFee, crypto.CRandInt63())
		if err != nil {
			walletlog.Error("ProcMergeBalance", "newMergeBalanceTx err", err, "index", index)
			continue
		}
		if tx == nil {
			continue
		}
		if err := wallet.signTx(tx, signID, priv); err != nil {
			continue
		}
		//walletlog.Info("ProcMergeBalance", "tx.Nonce", tx.Nonce, "tx", tx, "index", index)

		//发送交易信息给mempool模块
		msg := wallet.client.NewMessage("mempool", types.EventTx, tx)
		err = wallet.client.Send(msg, true)
		if err != nil {
			walletlog.Error("ProcMergeBalance", "Send tx err", err, "index", index)
			continue
		}
		resp, err := wallet.client.Wait(msg)
		if err != nil {
			walletlog.Error("ProcMergeBalance", "Send tx err", err, "index", index)
			continue
		}
		//如果交易在mempool校验失败，不记录此交易
		reply := resp.GetData().(*types.Reply)
		if !reply.GetIsOk() {
			walletlog.Error("ProcMergeBalance", "Send tx err", string(reply.GetMsg()), "index", index)
			continue
		}
		ReplyHashes.Hashes = append(ReplyHashes.Hashes, tx.Hash())
	}
	return &ReplyHashes, nil
}

// ProcWalletSetPasswd 处理钱包的保存密码
// input:
//
//	type ReqWalletSetPasswd struct {
//		Oldpass string
//		Newpass string
//
// 设置或者修改密码
func (wallet *Wallet) ProcWalletSetPasswd(Passwd *types.ReqWalletSetPasswd) error {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	isok, err := wallet.checkWalletStatus()
	if !isok && err == types.ErrSaveSeedFirst {
		return err
	}
	// 新密码合法性校验
	if !isValidPassWord(Passwd.NewPass) {
		return types.ErrInvalidPassWord
	}
	//保存钱包的锁状态，需要暂时的解锁，函数退出时再恢复回去
	tempislock := atomic.LoadInt32(&wallet.isWalletLocked)
	//wallet.isWalletLocked = false
	atomic.CompareAndSwapInt32(&wallet.isWalletLocked, 1, 0)

	defer func() {
		//wallet.isWalletLocked = tempislock
		atomic.CompareAndSwapInt32(&wallet.isWalletLocked, 0, tempislock)
	}()

	// 钱包已经加密需要验证oldpass的正确性
	if len(wallet.Password) == 0 && wallet.EncryptFlag == 1 {
		isok := wallet.walletStore.VerifyPasswordHash(Passwd.OldPass)
		if !isok {
			walletlog.Error("ProcWalletSetPasswd Verify Oldpasswd fail!")
			return types.ErrVerifyOldpasswdFail
		}
	}

	if len(wallet.Password) != 0 && Passwd.OldPass != wallet.Password {
		walletlog.Error("ProcWalletSetPasswd Oldpass err!")
		return types.ErrVerifyOldpasswdFail
	}

	//使用新的密码生成passwdhash用于下次密码的验证
	newBatch := wallet.walletStore.NewBatch(true)
	err = wallet.walletStore.SetPasswordHash(Passwd.NewPass, newBatch)
	if err != nil {
		walletlog.Error("ProcWalletSetPasswd", "SetPasswordHash err", err)
		return err
	}
	//设置钱包加密标志位
	err = wallet.walletStore.SetEncryptionFlag(newBatch)
	if err != nil {
		walletlog.Error("ProcWalletSetPasswd", "SetEncryptionFlag err", err)
		return err
	}
	//使用old密码解密seed然后用新的钱包密码重新加密seed
	seed, err := wallet.getSeed(Passwd.OldPass)
	if err != nil {
		walletlog.Error("ProcWalletSetPasswd", "getSeed err", err)
		return err
	}
	ok, err := SaveSeedInBatch(wallet.walletStore.GetDB(), seed, Passwd.NewPass, newBatch)
	if !ok {
		walletlog.Error("ProcWalletSetPasswd", "SaveSeed err", err)
		return err
	}

	//对所有存储的私钥重新使用新的密码加密,通过Account前缀查找获取钱包中的所有账户信息
	WalletAccStores, err := wallet.walletStore.GetAccountByPrefix("Account")
	if err != nil || len(WalletAccStores) == 0 {
		walletlog.Error("ProcWalletSetPasswd", "GetAccountByPrefix:err", err)
	}

	for _, AccStore := range WalletAccStores {
		//使用old Password解密存储的私钥
		storekey, err := common.FromHex(AccStore.GetPrivkey())
		if err != nil || len(storekey) == 0 {
			walletlog.Info("ProcWalletSetPasswd", "addr", AccStore.Addr, "FromHex err", err)
			continue
		}
		Decrypter := wcom.CBCDecrypterPrivkey([]byte(Passwd.OldPass), storekey)

		//使用新的密码重新加密私钥
		Encrypter := wcom.CBCEncrypterPrivkey([]byte(Passwd.NewPass), Decrypter)
		AccStore.Privkey = common.ToHex(Encrypter)
		err = wallet.walletStore.SetWalletAccountInBatch(true, AccStore.Addr, AccStore, newBatch)
		if err != nil {
			walletlog.Info("ProcWalletSetPasswd", "addr", AccStore.Addr, "SetWalletAccount err", err)
		}
	}

	err = newBatch.Write()
	if err != nil {
		walletlog.Error("ProcWalletSetPasswd newBatch.Write", "err", err)
		return err
	}
	wallet.Password = Passwd.NewPass
	wallet.EncryptFlag = 1
	return nil
}

// ProcWalletLock 锁定钱包
func (wallet *Wallet) ProcWalletLock() error {
	//判断钱包是否已保存seed
	has, err := wallet.walletStore.HasSeed()
	if !has || err != nil {
		return types.ErrSaveSeedFirst
	}

	atomic.CompareAndSwapInt32(&wallet.isWalletLocked, 0, 1)
	for _, policy := range wcom.PolicyContainer {
		policy.OnWalletLocked()
	}
	return nil
}

// ProcWalletUnLock 处理钱包解锁
// input:
//
//	type WalletUnLock struct {
//		Passwd  string
//		Timeout int64
//
// 解锁钱包Timeout时间，超时后继续锁住
func (wallet *Wallet) ProcWalletUnLock(WalletUnLock *types.WalletUnLock) error {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	//判断钱包是否已保存seed
	has, err := wallet.walletStore.HasSeed()
	if !has || err != nil {
		return types.ErrSaveSeedFirst
	}
	// 钱包已经加密需要验证passwd的正确性
	if len(wallet.Password) == 0 && wallet.EncryptFlag == 1 {
		isok := wallet.walletStore.VerifyPasswordHash(WalletUnLock.Passwd)
		if !isok {
			walletlog.Error("ProcWalletUnLock Verify Oldpasswd fail!")
			return types.ErrVerifyOldpasswdFail
		}
	}
	//内存中已经记录password时的校验
	if len(wallet.Password) != 0 && WalletUnLock.Passwd != wallet.Password {
		return types.ErrInputPassword
	}
	//本钱包没有设置密码加密过,只需要解锁不需要记录解锁密码
	wallet.Password = WalletUnLock.Passwd
	//只解锁挖矿转账
	if !WalletUnLock.WalletOrTicket {
		//wallet.isTicketLocked = false
		atomic.CompareAndSwapInt32(&wallet.isWalletLocked, 1, 0)
		if WalletUnLock.Timeout != 0 {
			wallet.resetTimeout(WalletUnLock.Timeout)
		}
	}
	for _, policy := range wcom.PolicyContainer {
		policy.OnWalletUnlocked(WalletUnLock)
	}
	return nil

}

// 解锁超时处理，需要区分整个钱包的解锁或者只挖矿的解锁
func (wallet *Wallet) resetTimeout(Timeout int64) {
	if wallet.timeout == nil {
		wallet.timeout = time.AfterFunc(time.Second*time.Duration(Timeout), func() {
			//wallet.isWalletLocked = true
			atomic.CompareAndSwapInt32(&wallet.isWalletLocked, 0, 1)
		})
	} else {
		wallet.timeout.Reset(time.Second * time.Duration(Timeout))
	}
}

// ProcWalletAddBlock wallet模块收到blockchain广播的addblock消息，需要解析钱包相关的tx并存储到db中
func (wallet *Wallet) ProcWalletAddBlock(block *types.BlockDetail) {
	if block == nil {
		walletlog.Error("ProcWalletAddBlock input para is nil!")
		return
	}
	//walletlog.Error("ProcWalletAddBlock", "height", block.GetBlock().GetHeight())
	types.AssertConfig(wallet.client)
	cfg := wallet.client.GetConfig()
	txlen := len(block.Block.GetTxs())
	newbatch := wallet.walletStore.GetBlockBatch(true)
	defer wallet.walletStore.FreeBlockBatch()
	for index := 0; index < txlen; index++ {
		tx := block.Block.Txs[index]
		execer := string(cfg.GetParaExec(tx.Execer))
		// 执行钱包业务逻辑策略
		if policy, ok := wcom.PolicyContainer[execer]; ok {
			wtxdetail := policy.OnAddBlockTx(block, tx, int32(index), newbatch)
			if wtxdetail == nil {
				continue
			}
			if len(wtxdetail.Fromaddr) > 0 {
				txdetailbyte := types.Encode(wtxdetail)
				blockheight := block.Block.Height*maxTxNumPerBlock + int64(index)
				heightstr := fmt.Sprintf("%018d", blockheight)
				key := wcom.CalcTxKey(heightstr)
				newbatch.Set(key, txdetailbyte)
			}

		} else { // 默认的执行器类型处理
			// TODO: 钱包基础功能模块，将会重新建立一个处理策略，将钱包变成一个容器
			param := &buildStoreWalletTxDetailParam{
				tokenname:  "",
				block:      block,
				tx:         tx,
				index:      index,
				newbatch:   newbatch,
				isprivacy:  false,
				addDelType: AddTx,
				//utxos:      nil,
			}
			//from addr
			fromAddr := tx.From()
			param.senderRecver = fromAddr
			if len(fromAddr) != 0 && wallet.AddrInWallet(fromAddr) {
				param.sendRecvFlag = sendTx
				wallet.buildAndStoreWalletTxDetail(param)
				walletlog.Debug("ProcWalletAddBlock", "fromAddr", fromAddr)
				continue
			}
			//toaddr获取交易中真实的接收地址，主要是针对para
			toaddr := tx.GetRealToAddr()
			if len(toaddr) != 0 && wallet.AddrInWallet(toaddr) {
				param.sendRecvFlag = recvTx
				wallet.buildAndStoreWalletTxDetail(param)
				walletlog.Debug("ProcWalletAddBlock", "toaddr", toaddr)
				continue
			}
		}
	}
	err := newbatch.Write()
	if err != nil {
		walletlog.Error("ProcWalletAddBlock newbatch.Write", "err", err)
		atomic.CompareAndSwapInt32(&wallet.fatalFailureFlag, 0, 1)
	}

	for _, policy := range wcom.PolicyContainer {
		policy.OnAddBlockFinish(block)
	}
}

type buildStoreWalletTxDetailParam struct {
	tokenname    string
	block        *types.BlockDetail
	tx           *types.Transaction
	index        int
	newbatch     dbm.Batch
	senderRecver string
	isprivacy    bool
	addDelType   int32
	sendRecvFlag int32
	//utxos        []*types.UTXO
}

func (wallet *Wallet) buildAndStoreWalletTxDetail(param *buildStoreWalletTxDetailParam) {
	blockheight := param.block.Block.Height*maxTxNumPerBlock + int64(param.index)
	heightstr := fmt.Sprintf("%018d", blockheight)
	walletlog.Debug("buildAndStoreWalletTxDetail", "heightstr", heightstr, "addDelType", param.addDelType)
	if AddTx == param.addDelType {
		var txdetail types.WalletTxDetail
		var Err error
		key := wcom.CalcTxKey(heightstr)
		txdetail.Tx = param.tx
		txdetail.Height = param.block.Block.Height
		txdetail.Index = int64(param.index)
		txdetail.Receipt = param.block.Receipts[param.index]
		txdetail.Blocktime = param.block.Block.BlockTime
		txdetail.Txhash = param.tx.Hash()
		txdetail.ActionName = txdetail.Tx.ActionName()
		txdetail.Amount, Err = param.tx.Amount()
		if Err != nil {
			walletlog.Debug("buildAndStoreWalletTxDetail Amount err", "Height", param.block.Block.Height, "index", param.index)
		}
		txdetail.Fromaddr = param.senderRecver
		//txdetail.Spendrecv = param.utxos

		txdetailbyte := types.Encode(&txdetail)
		param.newbatch.Set(key, txdetailbyte)
	} else {
		param.newbatch.Delete(wcom.CalcTxKey(heightstr))
	}
}

// ProcWalletDelBlock wallet模块收到blockchain广播的delblock消息，需要解析钱包相关的tx并存db中删除
func (wallet *Wallet) ProcWalletDelBlock(block *types.BlockDetail) {
	if block == nil {
		walletlog.Error("ProcWalletDelBlock input para is nil!")
		return
	}
	//walletlog.Error("ProcWalletDelBlock", "height", block.GetBlock().GetHeight())
	types.AssertConfig(wallet.client)
	cfg := wallet.client.GetConfig()
	txlen := len(block.Block.GetTxs())
	newbatch := wallet.walletStore.GetBlockBatch(true)
	defer wallet.walletStore.FreeBlockBatch()
	for index := txlen - 1; index >= 0; index-- {
		blockheight := block.Block.Height*maxTxNumPerBlock + int64(index)
		heightstr := fmt.Sprintf("%018d", blockheight)
		tx := block.Block.Txs[index]

		execer := string(cfg.GetParaExec(tx.Execer))
		// 执行钱包业务逻辑策略
		if policy, ok := wcom.PolicyContainer[execer]; ok {
			wtxdetail := policy.OnDeleteBlockTx(block, tx, int32(index), newbatch)
			if wtxdetail == nil {
				continue
			}
			if len(wtxdetail.Fromaddr) > 0 {
				newbatch.Delete(wcom.CalcTxKey(heightstr))
			}

		} else { // 默认的合约处理流程
			// TODO:将钱包基础功能移动到专属钱包基础业务的模块中，将钱包模块变成容器
			//获取from地址
			fromAddr := tx.From()
			if len(fromAddr) != 0 && wallet.AddrInWallet(fromAddr) {
				newbatch.Delete(wcom.CalcTxKey(heightstr))
				continue
			}
			//toaddr
			toaddr := tx.GetRealToAddr()
			if len(toaddr) != 0 && wallet.AddrInWallet(toaddr) {
				newbatch.Delete(wcom.CalcTxKey(heightstr))
			}
		}
	}
	err := newbatch.Write()
	if err != nil {
		walletlog.Error("ProcWalletDelBlock newbatch.Write", "err", err)
	}
	for _, policy := range wcom.PolicyContainer {
		policy.OnDeleteBlockFinish(block)
	}
}

// GetTxDetailByHashs 根据交易哈希获取对应的交易详情
func (wallet *Wallet) GetTxDetailByHashs(ReqHashes *types.ReqHashes) {
	//通过txhashs获取对应的txdetail
	msg := wallet.client.NewMessage("blockchain", types.EventGetTransactionByHash, ReqHashes)
	err := wallet.client.Send(msg, true)
	if err != nil {
		walletlog.Error("GetTxDetailByHashs Send EventGetTransactionByHash", "err", err)
		return
	}
	resp, err := wallet.client.Wait(msg)
	if err != nil {
		walletlog.Error("GetTxDetailByHashs EventGetTransactionByHash", "err", err)
		return
	}
	TxDetails := resp.GetData().(*types.TransactionDetails)
	if TxDetails == nil {
		walletlog.Info("GetTxDetailByHashs TransactionDetails is nil")
		return
	}

	//批量存储地址对应的所有交易的详细信息到wallet db中
	newbatch := wallet.walletStore.NewBatch(true)
	for _, txdetal := range TxDetails.Txs {
		height := txdetal.GetHeight()
		txindex := txdetal.GetIndex()

		blockheight := height*maxTxNumPerBlock + txindex
		heightstr := fmt.Sprintf("%018d", blockheight)
		var txdetail types.WalletTxDetail
		txdetail.Tx = txdetal.GetTx()
		txdetail.Height = txdetal.GetHeight()
		txdetail.Index = txdetal.GetIndex()
		txdetail.Receipt = txdetal.GetReceipt()
		txdetail.Blocktime = txdetal.GetBlocktime()
		txdetail.Amount = txdetal.GetAmount()
		txdetail.Fromaddr = txdetal.GetFromaddr()
		txdetail.ActionName = txdetal.GetTx().ActionName()

		txdetailbyte := types.Encode(&txdetail)
		newbatch.Set(wcom.CalcTxKey(heightstr), txdetailbyte)
	}
	err = newbatch.Write()
	if err != nil {
		walletlog.Error("GetTxDetailByHashs newbatch.Write", "err", err)
	}
}

// 生成一个随机的seed种子, 目前支持英文单词和简体中文
func (wallet *Wallet) genSeed(lang, bitsize int32) (*types.ReplySeed, error) {
	seed, err := CreateSeedWithBitsize("", lang, bitsize)
	if err != nil {
		walletlog.Error("genSeed", "CreateSeedWithBitsize err", err)
		return nil, err
	}
	wallet.rememberGeneratedSeed(seed)
	var ReplySeed types.ReplySeed
	ReplySeed.Seed = seed
	return &ReplySeed, nil
}

func normalizeSeedString(seed string) string {
	return strings.Join(strings.Fields(seed), " ")
}

func (wallet *Wallet) rememberGeneratedSeed(seed string) {
	if wallet.walletStore == nil {
		return
	}
	hash := common.Sha256([]byte(normalizeSeedString(seed)))
	if err := wallet.walletStore.Set([]byte(keyPQGeneratedSeedHash), hash); err != nil {
		walletlog.Error("rememberGeneratedSeed", "err", err)
	}
}

func (wallet *Wallet) takeGeneratedSeed(seed string) bool {
	if wallet.walletStore == nil {
		return false
	}
	hash := common.Sha256([]byte(normalizeSeedString(seed)))
	value, err := wallet.walletStore.Get([]byte(keyPQGeneratedSeedHash))
	return err == nil && string(value) == string(hash)
}

// GenSeed 获取随机种子
func (wallet *Wallet) GenSeed(lang int32) (*types.ReplySeed, error) {
	return wallet.genSeed(lang, 0)
}

// GetSeed 获取seed种子, 通过钱包密码
func (wallet *Wallet) GetSeed(password string) (string, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	return wallet.getSeed(password)
}

// 获取seed种子, 通过钱包密码
func (wallet *Wallet) getSeed(password string) (string, error) {
	ok, err := wallet.checkWalletStatus()
	if !ok {
		return "", err
	}

	seed, err := GetSeed(wallet.walletStore.GetDB(), password)
	if err != nil {
		walletlog.Error("getSeed", "GetSeed err", err)
		return "", err
	}
	return seed, nil
}

// SaveSeed 保存种子
func (wallet *Wallet) SaveSeed(password string, seed string) (bool, error) {
	return wallet.saveSeed(password, seed)
}

// 保存seed种子到数据库中, 并通过钱包密码加密, 钱包起来首先要设置seed
func (wallet *Wallet) saveSeed(password string, seed string) (bool, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	//首先需要判断钱包是否已经设置seed，如果已经设置提示不需要再设置，一个钱包只能保存一个seed
	exit, err := wallet.walletStore.HasSeed()
	if exit && err == nil {
		return false, types.ErrSeedExist
	}
	//入参数校验，seed必须是大于等于12个单词或者汉字
	if len(password) == 0 || len(seed) == 0 {
		return false, types.ErrInvalidParam
	}

	// 密码合法性校验
	if !isValidPassWord(password) {
		return false, types.ErrInvalidPassWord
	}

	seedarry := strings.Fields(seed)
	curseedlen := len(seedarry)
	if curseedlen < SaveSeedLong {
		walletlog.Error("saveSeed VeriySeedwordnum", "curseedlen", curseedlen, "SaveSeedLong", SaveSeedLong)
		return false, types.ErrSeedWordNum
	}

	var newseed string
	for index, seedstr := range seedarry {
		if index != curseedlen-1 {
			newseed += seedstr + " "
		} else {
			newseed += seedstr
		}
	}

	//校验seed是否能生成钱包结构类型，从而来校验seed的正确性
	have, err := VerifySeed(newseed, wallet.SignType, wallet.CoinType)
	if !have {
		walletlog.Error("saveSeed VerifySeed", "err", err)
		return false, types.ErrSeedWord
	}
	seedGeneratedLocally := wallet.takeGeneratedSeed(newseed)
	//批量处理seed和password的存储
	newBatch := wallet.walletStore.NewBatch(true)
	err = wallet.walletStore.SetPasswordHash(password, newBatch)
	if err != nil {
		walletlog.Error("saveSeed", "SetPasswordHash err", err)
		return false, err
	}
	//设置钱包加密标志位
	err = wallet.walletStore.SetEncryptionFlag(newBatch)
	if err != nil {
		walletlog.Error("saveSeed", "SetEncryptionFlag err", err)
		return false, err
	}

	ok, err := SaveSeedInBatch(wallet.walletStore.GetDB(), newseed, password, newBatch)
	if !ok {
		walletlog.Error("saveSeed", "SaveSeed err", err)
		return false, err
	}
	if seedGeneratedLocally {
		newBatch.Set([]byte(keyPQSeedUsageKnown), []byte("1"))
	} else {
		newBatch.Set([]byte(keyPQSeedUsageKnown), []byte("0"))
	}

	err = newBatch.Write()
	if err != nil {
		walletlog.Error("saveSeed newBatch.Write", "err", err)
		return false, err
	}
	wallet.Password = password
	wallet.EncryptFlag = 1
	return true, nil
}

// ProcDumpPrivkey 获取地址对应的私钥
func (wallet *Wallet) ProcDumpPrivkey(addr string) (string, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	ok, err := wallet.checkWalletStatus()
	if !ok {
		return "", err
	}
	if len(addr) == 0 {
		walletlog.Error("ProcDumpPrivkey input para is nil!")
		return "", types.ErrInvalidParam
	}

	priv, err := wallet.getPrivKeyFromStore(addr)
	if err != nil {
		walletlog.Error("ProcDumpPrivkey", "getPrivKeyFromStore err", err)
		return "", err
	}
	return common.ToHex(priv), nil
}

// 收到其他模块上报的系统有致命性故障，需要通知前端
func (wallet *Wallet) setFatalFailure(reportErrEvent *types.ReportErrEvent) {

	walletlog.Error("setFatalFailure", "reportErrEvent", reportErrEvent.String())
	if reportErrEvent.Error == "ErrDataBaseDamage" {
		atomic.StoreInt32(&wallet.fatalFailureFlag, 1)
	}
}

func (wallet *Wallet) getFatalFailure() int32 {
	return atomic.LoadInt32(&wallet.fatalFailureFlag)
}

// 密码合法性校验,密码长度在8-30位之间。必须是数字+字母的组合
func isValidPassWord(password string) bool {
	pwLen := len(password)
	if pwLen < 8 || pwLen > 30 {
		return false
	}

	var char bool
	var digit bool
	for _, s := range password {
		if unicode.IsLetter(s) {
			char = true
		} else if unicode.IsDigit(s) {
			digit = true
		} else {
			return false
		}
	}
	return char && digit
}

// CreateNewAccountByIndex 指定index创建公私钥对，主要用于空投地址。目前暂定一千万
func (wallet *Wallet) createNewAccountByIndex(index uint32) (string, error) {
	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	ok, err := wallet.checkWalletStatus()
	if !ok {
		return "", err
	}

	if !isValidIndex(index) {
		walletlog.Error("createNewAccountByIndex index err", "index", index)
		return "", types.ErrInvalidParam
	}

	//空投地址是否已经存在，存在就直接返回存储的值即可
	airDropAddr, err := wallet.walletStore.GetAirDropIndex()
	if airDropAddr != "" && err == nil {
		priv, err := wallet.getPrivKeyByAddr(airDropAddr)
		if err != nil {
			return "", err
		}
		return common.ToHex(priv.Bytes()), nil
	}

	var addr string
	var privkeybyte []byte
	var HexPubkey string
	var isUsed bool

	cointype := wallet.GetCoinType()

	//通过seed获取私钥, 首先通过钱包密码解锁seed然后通过seed生成私钥
	seed, err := wallet.getSeed(wallet.Password)
	if err != nil {
		walletlog.Error("createNewAccountByIndex", "getSeed err", err)
		return "", err
	}

	// 通过指定index生成公私钥对，并存入数据库中，如果账户已经存在就直接返回账户信息即可
	privkeyhex, err := GetPrivkeyBySeed(wallet.walletStore.GetDB(), seed, index, wallet.SignType, wallet.CoinType)
	if err != nil {
		walletlog.Error("createNewAccountByIndex", "GetPrivkeyBySeed err", err)
		return "", err
	}
	privkeybyte, err = common.FromHex(privkeyhex)
	if err != nil || len(privkeybyte) == 0 {
		walletlog.Error("createNewAccountByIndex", "FromHex err", err)
		return "", err
	}

	pub, err := bipwallet.PrivkeyToPub(cointype, uint32(wallet.SignType), privkeybyte)
	if err != nil {
		seedlog.Error("createNewAccountByIndex PrivkeyToPub", "err", err)
		return "", types.ErrPrivkeyToPub
	}

	HexPubkey = hex.EncodeToString(pub)

	addr, err = bipwallet.PubToAddress(pub)
	if err != nil {
		seedlog.Error("createNewAccountByIndex PubToAddress", "err", err)
		return "", types.ErrPrivkeyToPub
	}
	//通过新生成的账户地址查询钱包数据库，如果查询返回的账户信息不为空，
	//说明此账户已经被使用,不需要再次存储账户信息
	account, err := wallet.walletStore.GetAccountByAddr(addr)
	if account != nil && err == nil {
		isUsed = true
	}

	//第一次创建此账户
	if !isUsed {
		Account := types.Account{
			Addr:     addr,
			Currency: 0,
			Balance:  0,
			Frozen:   0,
		}
		//首先校验label是否已被使用
		Label := "airdropaddr"
		for {
			i := 0
			WalletAccStores, err := wallet.walletStore.GetAccountByLabel(Label)
			if WalletAccStores != nil && err == nil {
				walletlog.Debug("createNewAccountByIndex Label is exist in wallet!", "WalletAccStores", WalletAccStores)
				i++
				Label = Label + fmt.Sprintf("%d", i)
			} else {
				break
			}
		}

		walletAccount := types.WalletAccount{
			Acc:   &Account,
			Label: Label,
		}

		//使用钱包的password对私钥加密 aes cbc
		Encrypted := wcom.CBCEncrypterPrivkey([]byte(wallet.Password), privkeybyte)

		var WalletAccStore types.WalletAccountStore
		WalletAccStore.Privkey = common.ToHex(Encrypted)
		WalletAccStore.Label = Label
		WalletAccStore.Addr = addr

		//存储账户信息到wallet数据库中
		err = wallet.walletStore.SetWalletAccount(false, Account.Addr, &WalletAccStore)
		if err != nil {
			return "", err
		}

		//获取地址对应的账户信息从account模块
		addrs := make([]string, 1)
		addrs[0] = addr
		accounts, err := wallet.accountdb.LoadAccounts(wallet.api, addrs)
		if err != nil {
			walletlog.Error("createNewAccountByIndex", "LoadAccounts err", err)
			return "", err
		}
		// 本账户是首次创建
		if len(accounts[0].Addr) == 0 {
			accounts[0].Addr = addr
		}
		walletAccount.Acc = accounts[0]

		//从blockchain模块同步Account.Addr对应的所有交易详细信息
		for _, policy := range wcom.PolicyContainer {
			policy.OnCreateNewAccount(walletAccount.Acc)
		}
	}
	//存贮空投地址的信息
	airfrop := &wcom.AddrInfo{
		Index:  index,
		Addr:   addr,
		Pubkey: HexPubkey,
	}
	err = wallet.walletStore.SetAirDropIndex(airfrop)
	if err != nil {
		walletlog.Error("createNewAccountByIndex", "SetAirDropIndex err", err)
	}
	return privkeyhex, nil
}

// isValidIndex校验index的合法性
func isValidIndex(index uint32) bool {
	if types.AirDropMinIndex <= index && index <= types.AirDropMaxIndex {
		return true
	}
	return false
}

const (
	walletBackupRecordSeparator = "&ffzm.&**&"
	walletBackupFieldSeparator  = "& *.prickey.+.label.* &"
	walletBackupVersionPrefix   = "C33-WALLET-BACKUP-V"
	walletBackupFormatVersion   = 3
)

// parseWalletBackupContent strips the version header of a backup file and returns the
// encrypted records. A file without a header is the original two-field format and is
// parsed as version 1. The header protects old wallets from silently skipping records
// with the new address-id field: they try to decrypt the header and fail instead of
// returning success. New wallets report an explicit error for formats they do not know.
func parseWalletBackupContent(content string) (string, error) {
	if !strings.HasPrefix(content, walletBackupVersionPrefix) {
		return content, nil
	}
	rest := content[len(walletBackupVersionPrefix):]
	newline := strings.IndexByte(rest, '\n')
	if newline < 0 {
		return "", fmt.Errorf("invalid wallet backup version header: missing newline")
	}
	versionText := rest[:newline]
	version, err := strconv.Atoi(versionText)
	if err != nil || version < 1 {
		return "", fmt.Errorf("invalid wallet backup format version %q", versionText)
	}
	if version > walletBackupFormatVersion {
		return "", fmt.Errorf("wallet backup format version %d is newer than supported version %d; it requires a wallet supporting backup format version %d or newer",
			version, walletBackupFormatVersion, version)
	}
	return rest[newline+1:], nil
}

// ProcDumpPrivkeysFile 获取全部私钥保存到文件
func (wallet *Wallet) ProcDumpPrivkeysFile(fileName, passwd string) error {
	_, err := os.Stat(fileName)
	if err == nil {
		walletlog.Error("ProcDumpPrivkeysFile file already exists!", "fileName", fileName)
		return types.ErrFileExists
	}

	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	ok, err := wallet.checkWalletStatus()
	if !ok {
		return err
	}

	accounts, err := wallet.walletStore.GetAccountByPrefix("Account")
	if err != nil {
		walletlog.Info("ProcDumpPrivkeysFile GetWalletAccounts", "GetAccountByPrefix:err", err)
		return err
	}

	// Build the whole backup before creating the file, so an unreadable account or an
	// encryption error returns to the caller instead of leaving a silently incomplete
	// backup behind.
	entries := make([]string, 0, len(accounts))
	for _, acc := range accounts {
		priv, err := wallet.getPrivKeyByAddr(acc.Addr)
		if err != nil {
			walletlog.Error("ProcDumpPrivkeysFile getPrivKeyByAddr", "addr", acc.Addr, "err", err)
			return err
		}
		addressID, err := address.GetAddressType(acc.Addr)
		if err != nil {
			walletlog.Error("ProcDumpPrivkeysFile GetAddressType", "addr", acc.Addr, "err", err)
			return err
		}

		privkey := common.ToHex(priv.Bytes())
		pqUsage := "0"
		if addressID == types.PQAddressID {
			usage, err := wallet.GetPQSignUsage(acc.Addr)
			if err != nil {
				walletlog.Error("ProcDumpPrivkeysFile GetPQSignUsage", "addr", acc.Addr, "err", err)
				return err
			}
			if usage.Unknown {
				pqUsage = pqSignCountUnknown
			} else {
				pqUsage = strconv.FormatUint(usage.Count, 10)
			}
		}
		content := privkey + walletBackupFieldSeparator + acc.Label +
			walletBackupFieldSeparator + strconv.FormatInt(int64(addressID), 10) +
			walletBackupFieldSeparator + pqUsage

		Encrypter, err := AesgcmEncrypter([]byte(passwd), []byte(content))
		if err != nil {
			walletlog.Error("ProcDumpPrivkeysFile AesgcmEncrypter fileContent error!", "fileName", fileName, "err", err)
			return err
		}
		entries = append(entries, string(Encrypter))
	}
	fileContent := walletBackupVersionPrefix + strconv.Itoa(walletBackupFormatVersion) + "\n" +
		strings.Join(entries, walletBackupRecordSeparator)
	if err := os.WriteFile(fileName, []byte(fileContent), 0666); err != nil {
		walletlog.Error("ProcDumpPrivkeysFile write file error!", "fileName", fileName, "err", err)
		_ = os.Remove(fileName)
		return err
	}

	return nil
}

// ProcImportPrivkeysFile 处理导入私钥
// input:
//
//	type  struct {
//		fileName string
//	 passwd   string
//
// 导入私钥，并且同时会导入交易
func (wallet *Wallet) ProcImportPrivkeysFile(fileName, passwd string) error {
	if _, err := os.Stat(fileName); os.IsNotExist(err) {
		walletlog.Error("ProcImportPrivkeysFile file is not exist!", "fileName", fileName)
		return err
	}

	wallet.mtx.Lock()
	defer wallet.mtx.Unlock()

	ok, err := wallet.checkWalletStatus()
	if !ok {
		return err
	}

	f, err := os.Open(fileName)
	if err != nil {
		walletlog.Error("ProcImportPrivkeysFile Open file error", "fileName", fileName, "err", err)
		return err
	}
	defer f.Close()

	fileContent, err := ioutil.ReadAll(f)
	if err != nil {
		walletlog.Error("ProcImportPrivkeysFile read file error", "fileName", fileName, "err", err)
		return err
	}
	content, err := parseWalletBackupContent(string(fileContent))
	if err != nil {
		walletlog.Error("ProcImportPrivkeysFile unsupported backup format", "fileName", fileName, "err", err)
		return err
	}
	accounts := strings.Split(content, walletBackupRecordSeparator)
	for _, value := range accounts {
		Decrypter, err := AesgcmDecrypter([]byte(passwd), []byte(value))
		if err != nil {
			walletlog.Error("ProcImportPrivkeysFile AesgcmDecrypter fileContent error", "fileName", fileName, "err", err)
			return types.ErrVerifyOldpasswdFail
		}

		acc := strings.Split(string(Decrypter), walletBackupFieldSeparator)
		if len(acc) != 2 && len(acc) != 3 && len(acc) != 4 {
			walletlog.Error("ProcImportPrivkeysFile File format error.", "Decrypter", string(Decrypter), "len", len(acc))
			continue
		}
		privKey := acc[0]
		label := acc[1]
		var addressID int32
		if len(acc) >= 3 {
			id, err := strconv.ParseInt(acc[2], 10, 32)
			if err != nil || id < 0 || !address.IsValidAddressID(int32(id)) {
				walletlog.Error("ProcImportPrivkeysFile invalid address id", "addressID", acc[2], "err", err)
				return types.ErrInvalidAddress
			}
			if _, err := address.LoadDriver(int32(id), -1); err != nil {
				walletlog.Error("ProcImportPrivkeysFile unknown address driver", "addressID", id, "err", err)
				return types.ErrInvalidAddress
			}
			addressID = int32(id)
		}
		var pqUsage *pqSignUsageImport
		if len(acc) == 4 {
			if acc[3] == pqSignCountUnknown {
				pqUsage = &pqSignUsageImport{known: false}
			} else {
				count, err := strconv.ParseUint(acc[3], 10, 64)
				if err != nil {
					walletlog.Error("ProcImportPrivkeysFile invalid pq sign count", "count", acc[3], "err", err)
					return types.ErrInvalidParam
				}
				pqUsage = &pqSignUsageImport{known: true, count: count}
			}
		}

		//校验label是否已经被使用
		Account, err := wallet.walletStore.GetAccountByLabel(label)
		if Account != nil && err == nil {
			walletlog.Info("ProcImportPrivKey Label is exist in wallet, label = label + _2!")
			label = label + "_2"
		}

		PrivKey := &types.ReqWalletImportPrivkey{
			Privkey:   privKey,
			Label:     label,
			AddressID: addressID,
		}

		_, err = wallet.procImportPrivKeyWithUsage(PrivKey, pqUsage)
		if err != nil && err != types.ErrPrivkeyExist {
			walletlog.Info("ProcImportPrivKey procImportPrivKey error")
			return err
		}
	}

	return nil
}
