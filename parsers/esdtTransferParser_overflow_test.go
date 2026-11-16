package parsers

import (
	"bytes"
	"math/big"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-common-go/mock"
	"github.com/stretchr/testify/require"
)

func TestEsdtTransferParser_ParseMultiNFTTransferRejectsOverflowCount(t *testing.T) {
	t.Parallel()

	esdtParser, _ := NewESDTTransferParser(&mock.MarshalizerMock{})
	overflowCount := []byte{1, 0, 0, 0, 0, 0, 0, 0, 0}
	receiver := bytes.Repeat([]byte{2}, 32)

	testCases := []struct {
		name string
		args [][]byte
	}{
		{
			name: "count first",
			args: [][]byte{overflowCount, []byte("tokenID"), []byte{1}, []byte{1}},
		},
		{
			name: "receiver first",
			args: [][]byte{receiver, overflowCount, []byte("tokenID"), []byte{1}, []byte{1}},
		},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			parsedData, err := esdtParser.ParseESDTTransfers(
				nil,
				receiver,
				core.BuiltInFunctionMultiESDTNFTTransfer,
				testCase.args,
			)

			require.Nil(t, parsedData)
			require.Equal(t, ErrTooManyTransfers, err)
		})
	}
}

func TestEsdtTransferParser_ParseMultiNFTTransferRejectsCountAboveLimitBeforeArgumentLengthValidation(t *testing.T) {
	t.Parallel()

	esdtParser, _ := NewESDTTransferParser(&mock.MarshalizerMock{})
	aboveLimitCount := big.NewInt(MaxNumberOfTransferInMultiTransfer + 1).Bytes()
	receiver := bytes.Repeat([]byte{2}, 32)

	testCases := []struct {
		name string
		args [][]byte
	}{
		{
			name: "count first",
			args: [][]byte{aboveLimitCount, []byte("tokenID"), []byte{1}, []byte{1}},
		},
		{
			name: "receiver first",
			args: [][]byte{receiver, aboveLimitCount, []byte("tokenID"), []byte{1}, []byte{1}},
		},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			parsedData, err := esdtParser.ParseESDTTransfers(
				nil,
				receiver,
				core.BuiltInFunctionMultiESDTNFTTransfer,
				testCase.args,
			)

			require.Nil(t, parsedData)
			require.Equal(t, ErrTooManyTransfers, err)
		})
	}
}

func TestEsdtTransferParser_ParseMultiNFTTransferRejectsZeroCount(t *testing.T) {
	t.Parallel()

	esdtParser, _ := NewESDTTransferParser(&mock.MarshalizerMock{})
	receiver := bytes.Repeat([]byte{2}, 32)

	testCases := []struct {
		name string
		args [][]byte
	}{
		{
			name: "count first",
			args: [][]byte{nil, []byte("tokenID"), []byte{1}, []byte{1}},
		},
		{
			name: "receiver first",
			args: [][]byte{receiver, nil, []byte("tokenID"), []byte{1}, []byte{1}},
		},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			parsedData, err := esdtParser.ParseESDTTransfers(
				nil,
				receiver,
				core.BuiltInFunctionMultiESDTNFTTransfer,
				testCase.args,
			)

			require.Nil(t, parsedData)
			require.Equal(t, ErrNotEnoughArguments, err)
		})
	}
}

func TestEsdtTransferParser_ParseMultiNFTTransferSenderLegWithUint64DestAddress(t *testing.T) {
	t.Parallel()

	sender := bytes.Repeat([]byte{0x11}, 32)
	uint64Dest := make([]byte, 32)
	uint64Dest[31] = 1

	parserOn, err := NewESDTTransferParserWithEnableEpochs(&mock.MarshalizerMock{}, &mock.EnableEpochsHandlerStub{
		IsFlagEnabledCalled: func(flag core.EnableEpochFlag) bool {
			return flag == vmcommon.FixRawHooksCopyGasLimitsFlag
		},
	})
	require.NoError(t, err)

	parsedData, err := parserOn.ParseESDTTransfers(
		sender,
		sender,
		core.BuiltInFunctionMultiESDTNFTTransfer,
		[][]byte{uint64Dest, {1}, []byte("TOK-abcdef"), {0}, {5}, []byte("endpoint")},
	)
	require.NoError(t, err)
	require.Equal(t, uint64Dest, parsedData.RcvAddr)
	require.Len(t, parsedData.ESDTTransfers, 1)
	require.Equal(t, uint64(5), parsedData.ESDTTransfers[0].ESDTValue.Uint64())
	require.Equal(t, "endpoint", parsedData.CallFunction)
}
