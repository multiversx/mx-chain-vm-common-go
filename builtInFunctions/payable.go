package builtInFunctions

import (
	"bytes"
	"math/big"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/core/check"
	"github.com/multiversx/mx-chain-core-go/data/vm"
	vmcommon "github.com/multiversx/mx-chain-vm-common-go"
)

type payableCheck struct {
	payableHandler      vmcommon.PayableHandler
	enableEpochsHandler vmcommon.EnableEpochsHandler
}

// NewPayableCheckFunc returns a new component which checks if destination is payableCheck when needed
func NewPayableCheckFunc(
	payable vmcommon.PayableHandler,
	enableEpochsHandler vmcommon.EnableEpochsHandler,
) (*payableCheck, error) {
	if check.IfNil(payable) {
		return nil, ErrNilPayableHandler
	}
	if check.IfNil(enableEpochsHandler) {
		return nil, ErrNilEnableEpochsHandler
	}

	return &payableCheck{
		payableHandler:      payable,
		enableEpochsHandler: enableEpochsHandler,
	}, nil
}

func (p *payableCheck) mustVerifyPayable(vmInput *vmcommon.ContractCallInput, minLenArguments int) bool {
	typeToVerify := vm.AsynchronousCall
	if p.enableEpochsHandler.IsFlagEnabled(FixAsyncCallbackCheckFlag) {
		typeToVerify = vm.AsynchronousCallBack
		if vmInput.ReturnCallAfterError {
			return false
		}
	}
	if vmInput.CallType == typeToVerify || vmInput.CallType == vm.ESDTTransferAndExecute {
		return false
	}
	if bytes.Equal(vmInput.CallerAddr, core.ESDTSCAddress) {
		return false
	}
	if len(vmInput.Arguments) > minLenArguments {
		if p.enableEpochsHandler.IsFlagEnabled(CheckFunctionArgumentFlag) {
			if len(vmInput.Arguments[minLenArguments]) > 0 {
				return false
			}
		} else {
			return false
		}
	}

	return true
}

func (p *payableCheck) isUint64MultiTransferSenderDest(vmInput *vmcommon.ContractCallInput, dstAddress []byte) bool {
	if !p.enableEpochsHandler.IsFlagEnabled(FixRawHooksCopyGasLimitsFlag) {
		return false
	}
	if vmInput.Function != core.BuiltInFunctionMultiESDTNFTTransfer || !bytes.Equal(vmInput.CallerAddr, vmInput.RecipientAddr) {
		return false
	}
	return big.NewInt(0).SetBytes(dstAddress).IsUint64()
}

// CheckPayable returns error if the destination account a non-payable smart contract and there is no sc call after transfer
func (p *payableCheck) CheckPayable(vmInput *vmcommon.ContractCallInput, dstAddress []byte, minLenArguments int) error {
	if !p.mustVerifyPayable(vmInput, minLenArguments) && !p.isUint64MultiTransferSenderDest(vmInput, dstAddress) {
		return nil
	}

	isPayable, errIsPayable := p.payableHandler.IsPayable(vmInput.CallerAddr, dstAddress)
	if errIsPayable != nil {
		return errIsPayable
	}
	if !isPayable {
		return ErrAccountNotPayable
	}

	return nil
}

// DetermineIsSCCallAfter returns true if there is a smart contract call after execution
func (p *payableCheck) DetermineIsSCCallAfter(vmInput *vmcommon.ContractCallInput, destAddress []byte, minLenArguments int) bool {
	if len(vmInput.Arguments) <= minLenArguments {
		return false
	}
	if vmInput.ReturnCallAfterError && vmInput.CallType != vm.AsynchronousCallBack {
		return false
	}
	if !vmcommon.IsSmartContractAddress(destAddress) || p.isUint64MultiTransferSenderDest(vmInput, destAddress) {
		return false
	}
	if p.enableEpochsHandler.IsFlagEnabled(CheckFunctionArgumentFlag) {
		if len(vmInput.Arguments[minLenArguments]) == 0 {
			return false
		}
	}

	return true
}

// IsInterfaceNil returns true if underlying object is nil
func (p *payableCheck) IsInterfaceNil() bool {
	return p == nil
}
