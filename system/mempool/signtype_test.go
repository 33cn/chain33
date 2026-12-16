package mempool

import (
	"testing"

	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/system/crypto/sm2"
	"github.com/33cn/chain33/types"
	"github.com/stretchr/testify/require"
)

// TestCheckTxRejectsInvalidSignAddress pins the ingress guard for Signature.Ty. The
// signature does not cover Ty, so a third party can rewrite the address id after signing;
// From() panics for unknown or non-account address drivers and for an empty public key.
func TestCheckTxRejectsInvalidSignAddress(t *testing.T) {
	q, mem := initEnv(0)
	defer q.Close()
	defer mem.Close()

	cases := []struct {
		name   string
		ty     int32
		pubkey []byte
		signed bool
	}{
		{"utxo address id", types.EncodeSignID(types.SECP256K1, 3), privKey.PubKey().Bytes(), false},
		{"unregistered address id", types.EncodeSignID(types.SECP256K1, 4), privKey.PubKey().Bytes(), false},
		{"max address id", types.EncodeSignID(types.SECP256K1, 7), privKey.PubKey().Bytes(), false},
		{"empty pubkey with eth address id", types.EncodeSignID(types.SECP256K1, 2), nil, false},
		{"signed with unregistered address id", types.EncodeSignID(types.SECP256K1, 4), nil, true},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := &types.Transaction{
				Execer:  []byte("coins"),
				Payload: types.Encode(transfer),
				Fee:     1e6,
				To:      toAddr,
				Nonce:   int64(i + 1),
				ChainID: mem.client.GetConfig().GetChainID(),
			}
			if tc.signed {
				tx.Sign(tc.ty, privKey)
			} else {
				tx.Signature = &types.Signature{Ty: tc.ty, Pubkey: tc.pubkey}
			}
			msg := mem.client.NewMessage("mempool", types.EventTx, tx)
			require.NoError(t, mem.client.Send(msg, true))
			resp, err := mem.client.Wait(msg)
			require.NoError(t, err)
			require.Equal(t, types.ErrSign.Error(), string(resp.GetData().(*types.Reply).GetMsg()))
			require.Zero(t, mem.Size())
		})
	}
}

func TestCheckTxRejectsPanickingCryptoDriver(t *testing.T) {
	q, mem := initEnv(0)
	defer q.Close()
	defer mem.Close()

	pub, err := common.FromHex("02c2c6f31fddc282621ca4d47c6b342206b147f154512bb63ba39c7729a33762a5")
	require.NoError(t, err)
	sig, err := common.FromHex("30450221008ec3919beef3f55a0adc67da5a192960977afcc055a225778384e38ce25a7a750220115df4d999d65999a5c166c2c9530e561c313f7abd0588f03925bd39f92a91e8")
	require.NoError(t, err)
	tx := &types.Transaction{
		Execer:  []byte("coins"),
		Payload: types.Encode(transfer),
		Fee:     1e6,
		To:      toAddr,
		ChainID: mem.client.GetConfig().GetChainID(),
		Signature: &types.Signature{
			Ty:        types.EncodeSignID(sm2.ID, 0),
			Pubkey:    pub,
			Signature: sig,
		},
	}
	msg := mem.client.NewMessage("mempool", types.EventTx, tx)
	require.NoError(t, mem.client.Send(msg, true))
	resp, err := mem.client.Wait(msg)
	require.NoError(t, err)
	require.Equal(t, types.ErrSign.Error(), string(resp.GetData().(*types.Reply).GetMsg()))
	require.Zero(t, mem.Size())
}

func TestPushTxRejectsInvalidSignAddress(t *testing.T) {
	q, mem := initEnv(0)
	defer q.Close()
	defer mem.Close()

	tx := &types.Transaction{
		Execer:  []byte("coins"),
		Payload: types.Encode(transfer),
		Fee:     1e6,
		To:      toAddr,
		ChainID: mem.client.GetConfig().GetChainID(),
	}
	tx.Sign(types.EncodeSignID(types.SECP256K1, 3), privKey)

	// PushTx is also reached by block rollback, bypassing the EventTx ingress checks.
	// It must keep the "in the pool means checked" invariant itself.
	err := mem.PushTx(tx)
	require.ErrorIs(t, err, types.ErrSign)
	require.Zero(t, mem.Size())
}

func TestPushTxRejectsInvalidSignAddressInGroupMember(t *testing.T) {
	q, mem := initEnv(0)
	defer q.Close()
	defer mem.Close()

	members := []*types.Transaction{
		{
			Execer:  []byte("coins"),
			Payload: types.Encode(transfer),
			Fee:     1e6,
			To:      toAddr,
			ChainID: mem.client.GetConfig().GetChainID(),
		},
		{
			Execer:  []byte("coins"),
			Payload: types.Encode(transfer),
			To:      toAddr,
			ChainID: mem.client.GetConfig().GetChainID(),
		},
	}
	group, err := types.CreateTxGroup(members, 1)
	require.NoError(t, err)
	group.Txs[0].Sign(types.EncodeSignID(types.SECP256K1, 0), privKey)
	// The head is valid; only the second member carries a forbidden address id.
	group.Txs[1].Signature = &types.Signature{
		Ty:     types.EncodeSignID(types.SECP256K1, 3),
		Pubkey: privKey.PubKey().Bytes(),
	}
	group.RebuiltGroup()

	err = mem.PushTx(group.Tx())
	require.ErrorIs(t, err, types.ErrSign)
	require.Zero(t, mem.Size())
}
