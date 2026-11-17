package datafield

import (
	"github.com/multiversx/mx-chain-core-go/marshal"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
)

// ArgsOperationDataFieldParser holds all the components required to create a new instance of data field parser
type ArgsOperationDataFieldParser struct {
	AddressLength                       int
	Marshalizer                         marshal.Marshalizer
	RelayedTransactionsV1V2DisableEpoch uint32
	EnableEpochsHandler                 vmcommon.EnableEpochsHandler
}
