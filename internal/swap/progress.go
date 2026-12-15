package swap

import (
	"context"
	"errors"
	"math/big"

	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/core/types"
)

type Progress struct{ Stage, Hash, Fee string }

func (e *Executor) wait(ctx context.Context, tx *types.Transaction, kind string) (*types.Receipt, error) {
	if e.report != nil {
		e.report(Progress{Stage: kind + " sent. Waiting for confirmation", Hash: tx.Hash().Hex()})
	}
	receipt, err := bind.WaitMined(ctx, e.client, tx)
	if err != nil || !e.reviewed {
		return receipt, err
	}
	return receipt, e.checkReceipt(receipt, kind)
}
func (e *Executor) checkReceipt(receipt *types.Receipt, kind string) error {
	if receipt.Status != types.ReceiptStatusSuccessful {
		return errors.New("transaction reverted")
	}
	if e.report != nil {
		p := Progress{Stage: kind + " confirmed", Hash: receipt.TxHash.Hex()}
		if receipt.EffectiveGasPrice != nil {
			cost := new(big.Int).Mul(new(big.Int).SetUint64(receipt.GasUsed), receipt.EffectiveGasPrice)
			p.Fee = balance.FormatUnits(cost, e.chain.NativeDecimals) + " " + e.chain.NativeSymbol
		}
		e.report(p)
	}
	return nil
}
