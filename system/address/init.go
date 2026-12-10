// Package address registers the address drivers.
package address

import (
	_ "github.com/33cn/chain33/system/address/btc" //init btc address driver
	_ "github.com/33cn/chain33/system/address/eth" //init eth address driver
)
