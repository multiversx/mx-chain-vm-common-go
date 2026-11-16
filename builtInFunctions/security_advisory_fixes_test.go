package builtInFunctions

import (
	"bytes"
	"math/big"
	"sync"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/data/esdt"
	"github.com/multiversx/mx-chain-core-go/data/vm"
	"github.com/multiversx/mx-chain-core-go/marshal"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
	"github.com/multiversx/mx-chain-vm-common-go/mock"
	"github.com/stretchr/testify/require"
)

func enableFlagsForAdvisoryTests(extra ...core.EnableEpochFlag) *mock.EnableEpochsHandlerStub {
	set := map[core.EnableEpochFlag]bool{
		SaveToSystemAccountFlag:            true,
		SendAlwaysFlag:                     true,
		AlwaysSaveTokenMetaDataFlag:        true,
		DynamicEsdtFlag:                    true,
		ESDTNFTImprovementV1Flag:           true,
		SetGuardianFlag:                    true,
		CheckFunctionArgumentFlag:          true,
		CheckTransferFlag:                  true,
		FixOldTokenLiquidityFlag:           true,
		FixCorrectSmallIntAndGasLimitsFlag: true,
	}
	for _, f := range extra {
		set[f] = true
	}
	return &mock.EnableEpochsHandlerStub{
		IsFlagEnabledCalled: func(flag core.EnableEpochFlag) bool {
			return set[flag]
		},
	}
}

func TestAdvisory_VMC01_NilSenderAccountDoesNotPanic(t *testing.T) {
	t.Parallel()

	epochs := enableFlagsForAdvisoryTests()
	caller := bytes.Repeat([]byte{0x11}, 32)
	dest := bytes.Repeat([]byte{0x22}, 32)

	nftTransfer, err := NewESDTNFTTransferFunc(
		10,
		&mock.MarshalizerMock{},
		&mock.GlobalSettingsHandlerStub{},
		&mock.AccountsStub{},
		&mock.ShardCoordinatorStub{},
		vmcommon.BaseOperationCost{},
		&mock.ESDTRoleHandlerStub{},
		createNewESDTDataStorageHandler(),
		epochs,
	)
	require.NoError(t, err)

	vmInputNFT := &vmcommon.ContractCallInput{
		VMInput: vmcommon.VMInput{
			CallerAddr:  caller,
			CallValue:   big.NewInt(0),
			GasProvided: 100,
			Arguments:   [][]byte{[]byte("TOK-abcdef"), {1}, {1}, dest},
		},
		RecipientAddr: caller,
	}
	out, err := nftTransfer.ProcessBuiltinFunction(nil, nil, vmInputNFT)
	require.Nil(t, out)
	require.Equal(t, ErrNilUserAccount, err)

	multiTransfer, err := NewESDTNFTMultiTransferFunc(
		10,
		&mock.MarshalizerMock{},
		&mock.GlobalSettingsHandlerStub{},
		&mock.AccountsStub{},
		&mock.ShardCoordinatorStub{},
		vmcommon.BaseOperationCost{},
		epochs,
		&mock.ESDTRoleHandlerStub{},
		createNewESDTDataStorageHandler(),
	)
	require.NoError(t, err)

	vmInputMulti := &vmcommon.ContractCallInput{
		VMInput: vmcommon.VMInput{
			CallerAddr:  caller,
			CallValue:   big.NewInt(0),
			GasProvided: 100,
			Arguments:   [][]byte{dest, {1}, []byte("TOK-abcdef"), {1}, {1}},
		},
		RecipientAddr: caller,
	}
	out, err = multiTransfer.ProcessBuiltinFunction(nil, nil, vmInputMulti)
	require.Nil(t, out)
	require.Equal(t, ErrNilUserAccount, err)
}

func TestAdvisory_VMC02_VMC07_SetGuardianRaceAndEmptyServiceUID(t *testing.T) {
	t.Parallel()

	sender := bytes.Repeat([]byte{0x01}, 32)
	guardian := bytes.Repeat([]byte{0x02}, 32)

	t.Run("concurrent CheckIsExecutable and SetNewGasConfig is race-free", func(t *testing.T) {
		t.Parallel()

		args := createSetGuardianFuncMockArgs()
		sg, err := NewSetGuardianFunc(args)
		require.NoError(t, err)

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := uint64(1); i <= 200; i++ {
				sg.SetNewGasConfig(&vmcommon.GasCost{BuiltInCost: vmcommon.BuiltInCost{SetGuardian: i}})
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				_ = sg.CheckIsExecutable(sender, big.NewInt(0), sender, 1000, [][]byte{guardian, []byte("uid")})
			}
		}()
		wg.Wait()
	})

	t.Run("empty serviceUID gated by FixRawHooksCopyGasLimitsFlag", func(t *testing.T) {
		t.Parallel()

		argsOff := createSetGuardianFuncMockArgs()
		argsOff.EnableEpochsHandler = enableFlagsForAdvisoryTests()
		sgOff, _ := NewSetGuardianFunc(argsOff)
		require.NoError(t, sgOff.CheckIsExecutable(sender, big.NewInt(0), sender, argsOff.FuncGasCost, [][]byte{guardian, {}}))

		argsOn := createSetGuardianFuncMockArgs()
		argsOn.EnableEpochsHandler = enableFlagsForAdvisoryTests(FixRawHooksCopyGasLimitsFlag)
		sgOn, _ := NewSetGuardianFunc(argsOn)
		err := sgOn.CheckIsExecutable(sender, big.NewInt(0), sender, argsOn.FuncGasCost, [][]byte{guardian, {}})
		require.ErrorIs(t, err, ErrInvalidServiceUID)
	})
}

func TestAdvisory_VMC03_ESDTDeleteMetadataBoundsAndGas(t *testing.T) {
	t.Parallel()

	sysAcc := mock.NewUserAccount(vmcommon.SystemAccountAddress)
	args := createMockArgsForNewESDTDelete()
	args.FuncGasCost = 100
	args.Accounts = &mock.AccountsStub{
		LoadAccountCalled: func(_ []byte) (vmcommon.AccountHandler, error) {
			return sysAcc, nil
		},
	}
	args.EnableEpochsHandler = enableFlagsForAdvisoryTests(FixRawHooksCopyGasLimitsFlag)

	delFunc, err := NewESDTDeleteMetadataFunc(args)
	require.NoError(t, err)

	delFunc.SetNewGasConfig(&vmcommon.GasCost{BuiltInCost: vmcommon.BuiltInCost{ESDTNFTBurn: 250}})

	// Exceeding maxNoncesToDeletePerCall fails in O(1) before touching trie
	vmInputHuge := &vmcommon.ContractCallInput{
		VMInput: vmcommon.VMInput{
			CallerAddr:  delFunc.allowedAddress,
			CallValue:   big.NewInt(0),
			GasProvided: 1_000_000_000,
			Arguments: [][]byte{
				[]byte("TOKEN-abcdef"),
				{1},
				{1},
				big.NewInt(maxNoncesToDeletePerCall + 2).Bytes(),
			},
		},
		RecipientAddr: delFunc.allowedAddress,
	}
	out, err := delFunc.ProcessBuiltinFunction(nil, nil, vmInputHuge)
	require.Nil(t, out)
	require.Equal(t, ErrInvalidArguments, err)

	// Valid 3-nonce delete requires 3 * 250 = 750 gas
	vmInputValid := &vmcommon.ContractCallInput{
		VMInput: vmcommon.VMInput{
			CallerAddr:  delFunc.allowedAddress,
			CallValue:   big.NewInt(0),
			GasProvided: 500,
			Arguments:   [][]byte{[]byte("TOKEN-abcdef"), {1}, {1}, {3}},
		},
		RecipientAddr: delFunc.allowedAddress,
	}
	out, err = delFunc.ProcessBuiltinFunction(nil, nil, vmInputValid)
	require.Nil(t, out)
	require.Equal(t, ErrNotEnoughGas, err)

	vmInputValid.GasProvided = 1000
	out, err = delFunc.ProcessBuiltinFunction(nil, nil, vmInputValid)
	require.NoError(t, err)
	require.Equal(t, uint64(250), out.GasRemaining)
}

func TestAdvisory_VMC04_NoCreatorlessFabricationOrShortMarshaledNFT(t *testing.T) {
	t.Parallel()

	caller := bytes.Repeat([]byte{0x11}, 32)
	acnt := mock.NewUserAccount(caller)
	globalSettings := &mock.GlobalSettingsHandlerStub{
		GetTokenTypeCalled: func(_ []byte) (uint32, error) {
			return uint32(core.DynamicSFT), nil
		},
	}
	storageMissing := &mock.ESDTNFTStorageHandlerStub{
		GetMetaDataFromSystemAccountCalled: func(_ []byte, _ uint64) (*esdt.ESDigitalToken, error) {
			return nil, nil
		},
	}

	setURIs, err := NewESDTSetNewURIsFunc(
		10,
		vmcommon.BaseOperationCost{StorePerByte: 1},
		&mock.AccountsStub{},
		globalSettings,
		storageMissing,
		&mock.ESDTRoleHandlerStub{},
		enableFlagsForAdvisoryTests(FixRawHooksCopyGasLimitsFlag),
		&mock.MarshalizerMock{},
	)
	require.NoError(t, err)

	vmInput := &vmcommon.ContractCallInput{
		VMInput: vmcommon.VMInput{
			CallerAddr:  caller,
			CallValue:   big.NewInt(0),
			GasProvided: 1000,
			Arguments:   [][]byte{[]byte("TOK-abcdef"), {1}, []byte("u")},
		},
		RecipientAddr: caller,
	}
	out, err := setURIs.ProcessBuiltinFunction(acnt, nil, vmInput)
	require.Nil(t, out)
	require.Equal(t, ErrNFTDoesNotHaveMetadata, err)

	modRoyalties, err := NewESDTModifyRoyaltiesFunc(
		10,
		&mock.AccountsStub{},
		globalSettings,
		storageMissing,
		&mock.ESDTRoleHandlerStub{},
		enableFlagsForAdvisoryTests(FixRawHooksCopyGasLimitsFlag),
		&mock.MarshalizerMock{},
	)
	require.NoError(t, err)

	vmInputRoy := &vmcommon.ContractCallInput{
		VMInput: vmcommon.VMInput{
			CallerAddr:  caller,
			CallValue:   big.NewInt(0),
			GasProvided: 1000,
			Arguments:   [][]byte{[]byte("TOK-abcdef"), {1}, {10}},
		},
		RecipientAddr: caller,
	}
	out, err = modRoyalties.ProcessBuiltinFunction(acnt, nil, vmInputRoy)
	require.Nil(t, out)
	require.Equal(t, ErrNFTDoesNotHaveMetadata, err)

	// Sender-leg MultiESDTNFTTransfer rejects <= 32B marshalled NFT payload (actual 17B creator-less gogoproto wire)
	storageShort := &mock.ESDTNFTStorageHandlerStub{
		GetESDTNFTTokenOnSenderCalled: func(_ vmcommon.UserAccountHandler, _ []byte, _ uint64) (*esdt.ESDigitalToken, error) {
			return &esdt.ESDigitalToken{
				Type:          uint32(core.DynamicSFT),
				Value:         big.NewInt(1),
				TokenMetaData: &esdt.MetaData{Nonce: 1, URIs: [][]byte{[]byte("u")}},
			}, nil
		},
	}
	multiShort, err := NewESDTNFTMultiTransferFunc(
		10,
		&marshal.GogoProtoMarshalizer{},
		&mock.GlobalSettingsHandlerStub{},
		&mock.AccountsStub{},
		&mock.ShardCoordinatorStub{
			ComputeIdCalled: func(address []byte) uint32 {
				if bytes.Equal(address, caller) {
					return 0
				}
				return 1
			},
			SelfIdCalled: func() uint32 { return 0 },
		},
		vmcommon.BaseOperationCost{DataCopyPerByte: 1},
		enableFlagsForAdvisoryTests(FixRawHooksCopyGasLimitsFlag),
		&mock.ESDTRoleHandlerStub{},
		storageShort,
	)
	require.NoError(t, err)
	_ = multiShort.SetPayableChecker(&mock.PayableHandlerStub{})

	dest := bytes.Repeat([]byte{0x22}, 32)
	vmInputShort := &vmcommon.ContractCallInput{
		VMInput: vmcommon.VMInput{
			CallerAddr:  caller,
			CallValue:   big.NewInt(0),
			GasProvided: 1000,
			Arguments:   [][]byte{dest, {1}, []byte("TOK-abcdef"), {1}, {1}},
		},
		RecipientAddr: caller,
	}
	out, err = multiShort.ProcessBuiltinFunction(acnt, nil, vmInputShort)
	require.Nil(t, out)
	require.Equal(t, ErrInvalidMetadata, err)
}

func TestAdvisory_VMC05_PayableRejectsCodelessUint64DestOnMultiTransfer(t *testing.T) {
	t.Parallel()

	caller := bytes.Repeat([]byte{0x11}, 32)
	codelessDest := make([]byte, 32)
	codelessDest[31] = 1

	payableHandler := &mock.PayableHandlerStub{
		IsPayableCalled: func(_ []byte) (bool, error) {
			return false, nil
		},
	}
	checker, err := NewPayableCheckFunc(payableHandler, enableFlagsForAdvisoryTests(FixRawHooksCopyGasLimitsFlag))
	require.NoError(t, err)

	vmInput := &vmcommon.ContractCallInput{
		Function: core.BuiltInFunctionMultiESDTNFTTransfer,
		VMInput: vmcommon.VMInput{
			CallerAddr: caller,
			CallType:   vm.DirectCall,
			Arguments:  [][]byte{codelessDest, {1}, []byte("TOK-abcdef"), {0}, {1}, []byte("dummyFunc")},
		},
		RecipientAddr: caller,
	}
	require.False(t, checker.DetermineIsSCCallAfter(vmInput, codelessDest, 5))
	require.Equal(t, ErrAccountNotPayable, checker.CheckPayable(vmInput, codelessDest, 5))
}

func TestAdvisory_VMC06_AddURIEmptyURIMeteringAndExistingHeaderGas(t *testing.T) {
	t.Parallel()

	caller := bytes.Repeat([]byte{0x11}, 32)
	acnt := mock.NewUserAccount(caller)
	storage := &mock.ESDTNFTStorageHandlerStub{
		GetESDTNFTTokenOnSenderCalled: func(_ vmcommon.UserAccountHandler, _ []byte, _ uint64) (*esdt.ESDigitalToken, error) {
			return &esdt.ESDigitalToken{
				Type:  uint32(core.NonFungibleV2),
				Value: big.NewInt(1),
				TokenMetaData: &esdt.MetaData{
					Nonce: 1,
					URIs:  [][]byte{[]byte("existing1"), []byte("existing2")},
				},
			}, nil
		},
		SaveESDTNFTTokenCalled: func(_ []byte, _ vmcommon.UserAccountHandler, _ []byte, _ uint64, _ *esdt.ESDigitalToken, _ vmcommon.NftSaveArgs) ([]byte, error) {
			return nil, nil
		},
	}

	addURI, err := NewESDTNFTAddUriFunc(
		10,
		vmcommon.BaseOperationCost{StorePerByte: 100, DataCopyPerByte: 5},
		storage,
		&mock.GlobalSettingsHandlerStub{},
		&mock.ESDTRoleHandlerStub{},
		enableFlagsForAdvisoryTests(FixRawHooksCopyGasLimitsFlag),
		&mock.MarshalizerMock{},
	)
	require.NoError(t, err)

	// 2 empty URIs => 2 * 2 * 100 = 400 store gas; 2 existing URIs => 2 * 24 * 5 = 240 copy gas; funcGasCost = 10 => total 650
	vmInput := &vmcommon.ContractCallInput{
		VMInput: vmcommon.VMInput{
			CallerAddr:  caller,
			CallValue:   big.NewInt(0),
			GasProvided: 649,
			Arguments:   [][]byte{[]byte("TOK-abcdef"), {1}, {}, {}},
		},
		RecipientAddr: caller,
	}
	out, err := addURI.ProcessBuiltinFunction(acnt, nil, vmInput)
	require.Nil(t, out)
	require.Equal(t, ErrNotEnoughGas, err)

	vmInput.GasProvided = 700
	out, err = addURI.ProcessBuiltinFunction(acnt, nil, vmInput)
	require.NoError(t, err)
	require.Equal(t, uint64(50), out.GasRemaining)
}

func TestAdvisory_VMC07_FreezeWipeRejectsSystemAccount(t *testing.T) {
	t.Parallel()

	fw, err := NewESDTFreezeWipeFunc(
		createNewESDTDataStorageHandler(),
		enableFlagsForAdvisoryTests(FixRawHooksCopyGasLimitsFlag),
		&mock.MarshalizerMock{},
		true,
		false,
	)
	require.NoError(t, err)

	sysAcc := mock.NewUserAccount(vmcommon.SystemAccountAddress)
	vmInput := &vmcommon.ContractCallInput{
		VMInput: vmcommon.VMInput{
			CallerAddr: core.ESDTSCAddress,
			CallValue:  big.NewInt(0),
			Arguments:  [][]byte{[]byte("TOK-abcdef")},
		},
		RecipientAddr: vmcommon.SystemAccountAddress,
	}
	out, err := fw.ProcessBuiltinFunction(nil, sysAcc, vmInput)
	require.Nil(t, out)
	require.Equal(t, ErrInvalidRcvAddr, err)
}

func TestAdvisory_VMC08_MetadataReservedAndZeroBurnAddQuantity(t *testing.T) {
	t.Parallel()

	caller := bytes.Repeat([]byte{0x11}, 32)
	acnt := mock.NewUserAccount(caller)

	t.Run("ESDTNFTBurn rejects zero quantity and keeps DynamicSFT metadata on zero liquidity", func(t *testing.T) {
		t.Parallel()

		var capturedKeepOnSave, capturedKeepOnLiq bool
		storage := &mock.ESDTNFTStorageHandlerStub{
			GetESDTNFTTokenOnSenderCalled: func(_ vmcommon.UserAccountHandler, _ []byte, _ uint64) (*esdt.ESDigitalToken, error) {
				return &esdt.ESDigitalToken{
					Type:          uint32(core.DynamicSFT),
					Value:         big.NewInt(5),
					TokenMetaData: &esdt.MetaData{Nonce: 1},
				}, nil
			},
			SaveESDTNFTTokenCalled: func(_ []byte, _ vmcommon.UserAccountHandler, _ []byte, _ uint64, _ *esdt.ESDigitalToken, props vmcommon.NftSaveArgs) ([]byte, error) {
				capturedKeepOnSave = props.KeepMetaDataOnZeroLiquidity
				return nil, nil
			},
			AddToLiquiditySystemAccCalled: func(_ []byte, _ uint32, _ uint64, _ *big.Int, keep bool) error {
				capturedKeepOnLiq = keep
				return nil
			},
		}
		burnFunc, err := NewESDTNFTBurnFuncWithEnableEpochs(
			10,
			storage,
			&mock.GlobalSettingsHandlerStub{IsBurnForAllCalled: func(_ []byte) bool { return true }},
			&mock.ESDTRoleHandlerStub{},
			enableFlagsForAdvisoryTests(FixRawHooksCopyGasLimitsFlag),
		)
		require.NoError(t, err)

		vmInputZero := &vmcommon.ContractCallInput{
			VMInput: vmcommon.VMInput{
				CallerAddr:  caller,
				CallValue:   big.NewInt(0),
				GasProvided: 100,
				Arguments:   [][]byte{[]byte("TOK-abcdef"), {1}, {}},
			},
			RecipientAddr: caller,
		}
		out, err := burnFunc.ProcessBuiltinFunction(acnt, nil, vmInputZero)
		require.Nil(t, out)
		require.Equal(t, ErrInvalidNFTQuantity, err)

		vmInputValid := &vmcommon.ContractCallInput{
			VMInput: vmcommon.VMInput{
				CallerAddr:  caller,
				CallValue:   big.NewInt(0),
				GasProvided: 100,
				Arguments:   [][]byte{[]byte("TOK-abcdef"), {1}, {5}},
			},
			RecipientAddr: caller,
		}
		out, err = burnFunc.ProcessBuiltinFunction(acnt, nil, vmInputValid)
		require.NoError(t, err)
		require.NotNil(t, out)
		require.True(t, capturedKeepOnSave)
		require.True(t, capturedKeepOnLiq)
	})

	t.Run("ESDTNFTAddQuantity rejects zero quantity", func(t *testing.T) {
		t.Parallel()

		storage := &mock.ESDTNFTStorageHandlerStub{
			GetESDTNFTTokenOnSenderCalled: func(_ vmcommon.UserAccountHandler, _ []byte, _ uint64) (*esdt.ESDigitalToken, error) {
				return &esdt.ESDigitalToken{
					Type:          uint32(core.SemiFungible),
					Value:         big.NewInt(5),
					TokenMetaData: &esdt.MetaData{Nonce: 1},
				}, nil
			},
		}
		addQty, err := NewESDTNFTAddQuantityFunc(
			10,
			storage,
			&mock.GlobalSettingsHandlerStub{},
			&mock.ESDTRoleHandlerStub{},
			enableFlagsForAdvisoryTests(FixRawHooksCopyGasLimitsFlag),
		)
		require.NoError(t, err)

		vmInputZero := &vmcommon.ContractCallInput{
			VMInput: vmcommon.VMInput{
				CallerAddr:  caller,
				CallValue:   big.NewInt(0),
				GasProvided: 100,
				Arguments:   [][]byte{[]byte("TOK-abcdef"), {1}, {}},
			},
			RecipientAddr: caller,
		}
		out, err := addQty.ProcessBuiltinFunction(acnt, nil, vmInputZero)
		require.Nil(t, out)
		require.Equal(t, ErrInvalidNFTQuantity, err)
	})

	t.Run("esdtDataStorage preserves Reserved on system account rewrite and loads dynamic Reserved for legacy holder", func(t *testing.T) {
		t.Parallel()

		sysAcc := mock.NewUserAccount(vmcommon.SystemAccountAddress)
		accounts := &mock.AccountsStub{
			LoadAccountCalled: func(addr []byte) (vmcommon.AccountHandler, error) {
				if bytes.Equal(addr, vmcommon.SystemAccountAddress) {
					return sysAcc, nil
				}
				return acnt, nil
			},
		}
		ds := createNewESDTDataStorageHandlerWithArgs(
			&mock.GlobalSettingsHandlerStub{},
			accounts,
			enableFlagsForAdvisoryTests(FixRawHooksCopyGasLimitsFlag),
		)

		tokenKey := append([]byte(baseESDTKeyPrefix), []byte("TOK-abcdef")...)
		nftKey := computeESDTNFTTokenKey(tokenKey, 1)

		// 1) Classic v1 NonFungible rewrite preserves Reserved = []byte{1}
		existingSys := &esdt.ESDigitalToken{
			Type:          uint32(core.NonFungible),
			Value:         big.NewInt(1),
			TokenMetaData: &esdt.MetaData{Nonce: 1, Name: []byte("old")},
			Reserved:      []byte{1},
		}
		rawSys, _ := ds.marshaller.Marshal(existingSys)
		_ = sysAcc.AccountDataHandler().SaveKeyValue(nftKey, rawSys)

		updated := &esdt.ESDigitalToken{
			Type:          uint32(core.NonFungible),
			Value:         big.NewInt(1),
			TokenMetaData: &esdt.MetaData{Nonce: 1, Name: []byte("new")},
		}
		_, err := ds.SaveESDTNFTToken(caller, acnt, tokenKey, 1, updated, vmcommon.NftSaveArgs{MustUpdateAllFields: true})
		require.NoError(t, err)

		savedRaw, _, _ := sysAcc.AccountDataHandler().RetrieveValue(nftKey)
		savedSys := &esdt.ESDigitalToken{}
		require.NoError(t, ds.marshaller.Unmarshal(savedSys, savedRaw))
		require.Equal(t, []byte{1}, savedSys.Reserved)

		// 2) Legacy SemiFungible holder entry loads DynamicSFT Reserved version from system account
		dynVer := []byte{0x08, 0x0a}
		dynSys := &esdt.ESDigitalToken{
			Type:          uint32(core.DynamicSFT),
			Value:         big.NewInt(10),
			TokenMetaData: &esdt.MetaData{Nonce: 2, Name: []byte("v2")},
			Reserved:      dynVer,
		}
		rawDynSys, _ := ds.marshaller.Marshal(dynSys)
		nftKey2 := computeESDTNFTTokenKey(tokenKey, 2)
		_ = sysAcc.AccountDataHandler().SaveKeyValue(nftKey2, rawDynSys)

		legacyHolder := &esdt.ESDigitalToken{
			Type:  uint32(core.SemiFungible),
			Value: big.NewInt(3),
		}
		rawHolder, _ := ds.marshaller.Marshal(legacyHolder)
		_ = acnt.AccountDataHandler().SaveKeyValue(nftKey2, rawHolder)

		loaded, _, err := ds.GetESDTNFTTokenOnDestination(acnt, tokenKey, 2)
		require.NoError(t, err)
		require.Equal(t, dynVer, loaded.Reserved)
	})
}
