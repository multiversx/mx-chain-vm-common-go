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

	invalidLenCases := [][]byte{
		{1},
		bytes.Repeat([]byte{1}, len(sender)-1),
		bytes.Repeat([]byte{1}, len(sender)+1),
	}
	for _, badDest := range invalidLenCases {
		parsedBad, errBad := parserOn.ParseESDTTransfers(
			sender,
			sender,
			core.BuiltInFunctionMultiESDTNFTTransfer,
			[][]byte{badDest, {1}, []byte("TOK-abcdef"), {0}, {5}},
		)
		require.Nil(t, parsedBad)
		require.Equal(t, ErrNotEnoughArguments, errBad)
	}

	// Cross-address (sndAddr != rcvAddr) under flag accepts intra-shard OutputTransfer when args[0] == rcvAddr
	// (including uint64-shaped smart contract addresses), while rejecting arbitrary non-matching 32-byte args[0].
	parsedIntra, errIntra := parserOn.ParseESDTTransfers(
		sender,
		uint64Dest,
		core.BuiltInFunctionMultiESDTNFTTransfer,
		[][]byte{uint64Dest, {1}, []byte("TOK-abcdef"), {0}, {5}, []byte("endpoint")},
	)
	require.NoError(t, errIntra)
	require.Equal(t, uint64Dest, parsedIntra.RcvAddr)
	require.Len(t, parsedIntra.ESDTTransfers, 1)
	require.Equal(t, uint64(5), parsedIntra.ESDTTransfers[0].ESDTValue.Uint64())

	other := bytes.Repeat([]byte{0x22}, 32)
	bigNonUint64 := bytes.Repeat([]byte{0x33}, 32)
	_, errCrossOn := parserOn.ParseESDTTransfers(
		sender,
		other,
		core.BuiltInFunctionMultiESDTNFTTransfer,
		[][]byte{bigNonUint64, {1}, []byte("TOK-abcdef"), {0}, {5}, []byte("endpoint")},
	)
	require.Equal(t, ErrTooManyTransfers, errCrossOn)

	// Flag OFF retains legacy fallback behavior
	parserOff, err := NewESDTTransferParserWithEnableEpochs(&mock.MarshalizerMock{}, &mock.EnableEpochsHandlerStub{
		IsFlagEnabledCalled: func(_ core.EnableEpochFlag) bool {
			return false
		},
	})
	require.NoError(t, err)
	parsedOff, errOff := parserOff.ParseESDTTransfers(
		sender,
		other,
		core.BuiltInFunctionMultiESDTNFTTransfer,
		[][]byte{bigNonUint64, {1}, []byte("TOK-abcdef"), {0}, {5}},
	)
	require.NoError(t, errOff)
	require.Equal(t, bigNonUint64, parsedOff.RcvAddr)

	// Constructor nil checks
	_, errNilMar := NewESDTTransferParserWithEnableEpochs(nil, &mock.EnableEpochsHandlerStub{})
	require.Equal(t, ErrNilMarshalizer, errNilMar)
	_, errNilEpochs := NewESDTTransferParserWithEnableEpochs(&mock.MarshalizerMock{}, nil)
	require.Equal(t, ErrNilEnableEpochsHandler, errNilEpochs)
}
