package executor_test

import (
	"testing"

	dbm "github.com/33cn/chain33/common/db"
	"github.com/33cn/chain33/executor"
	"github.com/33cn/chain33/types"
	"github.com/33cn/chain33/util/testnode"
	"github.com/stretchr/testify/assert"
)

func TestLocalDBGet(t *testing.T) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), false)
	defer db.(*executor.LocalDB).Close()
	testDBGet(t, db)
}

func TestLocalDBGetReadOnly(t *testing.T) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), true)
	defer db.(*executor.LocalDB).Close()
	testDBGet(t, db)
}

func TestLocalDBEnable(t *testing.T) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), false)
	ldb := db.(*executor.LocalDB)
	defer ldb.Close()
	_, err := ldb.Get([]byte("hello"))
	assert.Equal(t, err, types.ErrNotFound)
	ldb.DisableRead()
	_, err = ldb.Get([]byte("hello"))
	assert.Equal(t, err, types.ErrDisableRead)
	_, err = ldb.List(nil, nil, 0, 0)
	assert.Equal(t, err, types.ErrDisableRead)
	ldb.EnableRead()
	_, err = ldb.Get([]byte("hello"))
	assert.Equal(t, err, types.ErrNotFound)
	_, err = ldb.List(nil, nil, 0, 0)
	assert.Equal(t, err, nil)
	ldb.DisableWrite()
	err = ldb.Set([]byte("hello"), nil)
	assert.Equal(t, err, types.ErrDisableWrite)
	ldb.EnableWrite()
	err = ldb.Set([]byte("hello"), nil)
	assert.Equal(t, err, nil)
}

func BenchmarkLocalDBGet(b *testing.B) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), false)
	defer db.(*executor.LocalDB).Close()

	err := db.Set([]byte("k1"), []byte("v1"))
	assert.Nil(b, err)
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		v, err := db.Get([]byte("k1"))
		assert.Nil(b, err)
		assert.Equal(b, v, []byte("v1"))
	}
}

func TestLocalDBTxGet(t *testing.T) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), false)
	testTxGet(t, db)
}

func testDBGet(t *testing.T, db dbm.KV) {
	err := db.Set([]byte("k1"), []byte("v1"))
	assert.Nil(t, err)
	v, err := db.Get([]byte("k1"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v1"))

	err = db.Set([]byte("k1"), []byte("v11"))
	assert.Nil(t, err)
	v, err = db.Get([]byte("k1"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v11"))
}

func testTxGet(t *testing.T, db dbm.KV) {
	//新版本
	db.Begin()
	err := db.Set([]byte("k1"), []byte("v1"))
	assert.Nil(t, err)
	v, err := db.Get([]byte("k1"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v1"))

	db.Commit()
	v, err = db.Get([]byte("k1"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v1"))

	//在非transaction中set，直接set成功，不能rollback
	err = db.Set([]byte("k1"), []byte("v11"))
	assert.Nil(t, err)

	db.Begin()
	v, err = db.Get([]byte("k1"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v11"))

	err = db.Set([]byte("k1"), []byte("v12"))
	assert.Nil(t, err)
	v, err = db.Get([]byte("k1"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v12"))

	db.Rollback()
	v, err = db.Get([]byte("k1"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v11"))
}

func TestLocalDBDel(t *testing.T) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), false)
	//设置key
	db.Begin()
	err := db.Set([]byte("k1"), []byte("v1"))
	assert.Nil(t, err)
	db.Commit()

	//modify key
	db.Begin()
	err = db.Set([]byte("k1"), []byte("v11"))
	assert.Nil(t, err)
	err = db.Set([]byte("k2"), []byte("v2"))
	assert.Nil(t, err)

	//读取列表
	values, err := db.List([]byte("k"), nil, 0, 0)
	assert.Nil(t, err)
	assert.Equal(t, len(values), 2)
	assert.Equal(t, string(values[0]), "v2")
	assert.Equal(t, string(values[1]), "v11")
	db.Commit()

	//test key
	db.Begin()
	v, err := db.Get([]byte("k1"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v11"))
	db.Commit()

	//删除key
	db.Begin()
	err = db.Set([]byte("k1"), nil)
	assert.Nil(t, err)
	//在transaction 内部读取
	v, err = db.Get([]byte("k1"))
	assert.Equal(t, err, types.ErrNotFound)
	assert.Equal(t, v, []byte(nil))

	values, err = db.List([]byte("k"), nil, 0, 0)
	assert.Nil(t, err)
	assert.Equal(t, len(values), 1)
	assert.Equal(t, string(values[0]), "v2")
	//测试列表
	db.Commit()

	//在transaction 外部读取key
	db.Begin()
	v, err = db.Get([]byte("k1"))
	assert.Equal(t, err, types.ErrNotFound)
	assert.Equal(t, v, []byte(nil))
	values, err = db.List([]byte("k"), nil, 0, 0)
	assert.Nil(t, err)
	assert.Equal(t, len(values), 1)
	assert.Equal(t, string(values[0]), "v2")
	db.Commit()
}

func TestLocalDB(t *testing.T) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), false)
	defer db.(*executor.LocalDB).Close()
	err := db.Set([]byte("k1"), []byte("v1"))
	assert.Nil(t, err)
	v, err := db.Get([]byte("k1"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v1"))

	err = db.Set([]byte("k1"), []byte("v11"))
	assert.Nil(t, err)
	v, err = db.Get([]byte("k1"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v11"))

	//beigin and rollback not imp
	db.Begin()
	err = db.Set([]byte("k2"), []byte("v2"))
	assert.Nil(t, err)
	db.Rollback()
	_, err = db.Get([]byte("k2"))
	assert.Equal(t, err, types.ErrNotFound)
	err = db.Set([]byte("k2"), []byte("v2"))
	assert.Nil(t, err)
	//get
	v, err = db.Get([]byte("k2"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v2"))
	//list
	values, err := db.List([]byte("k"), nil, 0, 0)
	assert.Nil(t, err)
	assert.Equal(t, len(values), 2)
	assert.Equal(t, string(values[0]), "v2")
	assert.Equal(t, string(values[1]), "v11")
	err = db.Commit()
	assert.Nil(t, err)
	//get
	v, err = db.Get([]byte("k2"))
	assert.Nil(t, err)
	assert.Equal(t, v, []byte("v2"))
	//list
	values, err = db.List([]byte("k"), nil, 0, 0)
	assert.Nil(t, err)
	assert.Equal(t, len(values), 2)
	assert.Equal(t, string(values[0]), "v2")
	assert.Equal(t, string(values[1]), "v11")
}

func TestLocalDBRollbackClearsKVs(t *testing.T) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), false)
	defer db.(*executor.LocalDB).Close()

	assert.Nil(t, db.Set([]byte("pending"), []byte("preserve")))
	db.Begin()
	assert.Nil(t, db.Set([]byte("rolled-back"), []byte("discard")))
	db.Rollback()

	db.Begin()
	assert.Nil(t, db.Set([]byte("committed"), []byte("keep")))
	assert.Nil(t, db.Commit())
	value, err := db.Get([]byte("rolled-back"))
	if err != types.ErrNotFound {
		t.Fatalf("expected %v, got %v", types.ErrNotFound, err)
	}
	assert.Nil(t, value)
	value, err = db.Get([]byte("committed"))
	assert.Nil(t, err)
	assert.Equal(t, []byte("keep"), value)
	values, err := db.List([]byte("pending"), nil, 0, 0)
	assert.Nil(t, err)
	assert.Equal(t, 1, len(values))
	assert.Equal(t, []byte("preserve"), values[0])
}

func TestLocalDBListThenBeginKeepsPreTxWrites(t *testing.T) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), false)
	defer db.(*executor.LocalDB).Close()

	if err := db.Set([]byte("out"), []byte("v1")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.List([]byte("out"), nil, 0, 0); err != nil {
		t.Fatal(err)
	}
	db.Begin()
	if err := db.Set([]byte("in"), []byte("v2")); err != nil {
		t.Fatal(err)
	}
	if err := db.Commit(); err != nil {
		t.Fatal(err)
	}

	values, err := db.List([]byte("out"), nil, 0, 0)
	if err != nil {
		t.Fatalf("out-of-tx write was lost: %v", err)
	}
	assert.Equal(t, [][]byte{[]byte("v1")}, values)
}

func TestLocalDBListThenBeginRollbackKeepsPreTxWrites(t *testing.T) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), false)
	defer db.(*executor.LocalDB).Close()

	if err := db.Set([]byte("out"), []byte("v1")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.List([]byte("out"), nil, 0, 0); err != nil {
		t.Fatal(err)
	}
	db.Begin()
	if err := db.Set([]byte("in"), []byte("v2")); err != nil {
		t.Fatal(err)
	}
	db.Rollback()
	db.Rollback()

	values, err := db.List([]byte("out"), nil, 0, 0)
	if err != nil {
		t.Fatalf("out-of-tx write was lost: %v", err)
	}
	assert.Equal(t, [][]byte{[]byte("v1")}, values)
	if _, err := db.List([]byte("in"), nil, 0, 0); err != types.ErrNotFound {
		t.Fatalf("expected transaction write to be rolled back, got %v", err)
	}
}

func TestLocalDBBeginTwicePanics(t *testing.T) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), false)
	defer db.(*executor.LocalDB).Close()

	db.Begin()
	defer func() {
		if got := recover(); got != "localdb: Begin called inside transaction" {
			t.Fatalf("expected nested Begin panic, got %v", got)
		}
	}()
	db.Begin()
}

func TestLocalDBResetCacheRollsBackSavedWrites(t *testing.T) {
	mock33 := testnode.New("", nil)
	defer mock33.Close()
	db := executor.NewLocalDB(mock33.GetClient(), mock33.GetAPI(), false)
	defer db.(*executor.LocalDB).Close()
	localDB := db.(*executor.LocalDB)

	db.Begin()
	if err := db.Set([]byte("discard"), []byte("v1")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.List([]byte("discard"), nil, 0, 0); err != nil {
		t.Fatal(err)
	}
	localDB.ResetCache()
	localDB.ResetCache()

	if _, err := db.Get([]byte("discard")); err != types.ErrNotFound {
		t.Fatalf("expected saved write to be rolled back, got %v", err)
	}
	if _, err := db.List([]byte("discard"), nil, 0, 0); err != types.ErrNotFound {
		t.Fatalf("expected saved write to be absent from list, got %v", err)
	}
}
