package saft

import (
	"github.com/invopop/gobl.pt.saft/addon"
	"github.com/invopop/gobl/bill"
	"github.com/invopop/gobl/currency"
	"github.com/invopop/gobl/num"
	"github.com/invopop/gobl/regimes/pt"
	"github.com/invopop/gobl/tax"
)

// taxBaseWorkingDecimals keeps enough precision while dividing so that the
// tax base only gets rounded once, to the 2 decimals SAF-T expects.
const taxBaseWorkingDecimals = 4

// vatOnlyPayables maps the index of each VAT-only line to the VAT amount set
// with the pt-saft-tax-payable extension. GOBL keeps those lines at 0 VAT, so
// the SAF-T output adds these amounts on top of the GOBL totals.
type vatOnlyPayables map[int]num.Amount

func newVATOnlyPayables(ginv *bill.Invoice) vatOnlyPayables {
	payables := make(vatOnlyPayables)
	if ginv == nil {
		return payables
	}

	for _, gline := range ginv.Lines {
		if gline == nil {
			continue
		}

		vat := gline.Taxes.Get(tax.CategoryVAT)
		if vat == nil {
			continue
		}

		if payable, ok := addon.TaxPayable(vat.Ext); ok {
			payables[gline.Index] = payable
		}
	}

	return payables
}

func (vp vatOnlyPayables) convert(rate *currency.ExchangeRate) vatOnlyPayables {
	if rate == nil {
		return vp
	}

	converted := make(vatOnlyPayables, len(vp))
	for i, payable := range vp {
		converted[i] = rate.Convert(payable)
	}

	return converted
}

func (vp vatOnlyPayables) total() num.Amount {
	total := num.AmountZero
	for _, payable := range vp {
		total = addAmounts(total, payable)
	}

	return total
}

func taxBase(gline *bill.Line, payables vatOnlyPayables) string {
	payable, ok := payables[gline.Index]
	if !ok {
		return ""
	}

	vat := gline.Taxes.Get(tax.CategoryVAT)
	if vat == nil || vat.Percent == nil {
		return ""
	}

	quantity := gline.Quantity
	divisor := vat.Percent.Base().Upscale(quantity.Exp()).Multiply(quantity)
	if divisor.IsZero() {
		return ""
	}

	return payable.Upscale(taxBaseWorkingDecimals).Divide(divisor).Rescale(2).String()
}

func vatOnlyTaxTotal(gtt *tax.Total, ginv *bill.Invoice, payables vatOnlyPayables) *tax.Total {
	if gtt == nil || ginv == nil || len(payables) == 0 {
		return gtt
	}

	tt := *gtt
	tt.Categories = make([]*tax.CategoryTotal, len(gtt.Categories))
	for i, ct := range gtt.Categories {
		if ct == nil || ct.Code != tax.CategoryVAT {
			tt.Categories[i] = ct
			continue
		}

		tt.Categories[i] = vatOnlyCategoryTotal(ct, ginv.Lines, payables)
		tt.Sum = addAmounts(tt.Sum, tt.Categories[i].Amount.Subtract(ct.Amount))
	}

	return &tt
}

func vatOnlyCategoryTotal(ct *tax.CategoryTotal, glines []*bill.Line, payables vatOnlyPayables) *tax.CategoryTotal {
	cat := *ct
	cat.Rates = make([]*tax.RateTotal, len(ct.Rates))
	for i, rt := range ct.Rates {
		rate := *rt
		cat.Rates[i] = &rate
	}

	for _, gline := range glines {
		if gline == nil {
			continue
		}

		payable, ok := payables[gline.Index]
		if !ok {
			continue
		}

		rt := matchingRateTotal(cat.Rates, gline.Taxes.Get(tax.CategoryVAT))
		if rt == nil {
			continue
		}

		rt.Amount = addAmounts(rt.Amount, payable)
		cat.Amount = addAmounts(cat.Amount, payable)
	}

	return &cat
}

func matchingRateTotal(rates []*tax.RateTotal, vat *tax.Combo) *tax.RateTotal {
	if vat == nil {
		return nil
	}

	for _, rt := range rates {
		sameRegion := rt.Ext.Get(pt.ExtKeyRegion) == vat.Ext.Get(pt.ExtKeyRegion)
		sameTaxRate := rt.Ext.Get(addon.ExtKeyTaxRate) == vat.Ext.Get(addon.ExtKeyTaxRate)
		if sameRegion && sameTaxRate {
			return rt
		}
	}

	return nil
}

func addAmounts(a, b num.Amount) num.Amount {
	return a.MatchPrecision(b).Add(b)
}
